package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"gorm.io/gorm"
)

const (
	// HubSpotMaxBatchSize is HubSpot CRM v3's maximum batch size per API request.
	HubSpotMaxBatchSize = 100

	// HubSpotMaxRetries is the maximum number of retry attempts on HTTP 429 responses.
	HubSpotMaxRetries = 5

	// HubSpotMaxRetryAfter caps Retry-After sleep durations so a hostile or misconfigured
	// header cannot stall a worker indefinitely.
	HubSpotMaxRetryAfter = 90 * time.Second

	// HubSpotSignatureMaxAge is the 5-minute replay window for X-HubSpot-Request-Timestamp.
	HubSpotSignatureMaxAge = 5 * time.Minute

	// RoutingKeyTableRowsMutated is the RabbitMQ routing key on texau.events for row mutation events.
	RoutingKeyTableRowsMutated = "table.rows.mutated"

	// ExchangeTexauEventsName is the RabbitMQ topic exchange for TexAu domain events.
	ExchangeTexauEventsName = "texau.events"

	CRMSyncProviderHubSpot = "hubspot"

	CRMSyncObjectContacts  = "contacts"
	CRMSyncObjectCompanies = "companies"
	CRMSyncObjectDeals     = "deals"

	CRMSyncDirectionOutbound      = "outbound"
	CRMSyncDirectionInbound       = "inbound"
	CRMSyncDirectionBidirectional = "bidirectional"

	CRMSyncConflictLastWriteWins = "last_write_wins"
	CRMSyncConflictCRMWins       = "crm_wins"
	CRMSyncConflictTexAuWins     = "texau_wins"

	CRMSyncStatusActive = "active"
	CRMSyncStatusPaused = "paused"
	CRMSyncStatusError  = "error"

	CRMSyncOriginOutbound = "outbound"
	CRMSyncOriginInbound  = "inbound"
)

var (
	ErrCRMSyncConfigNotFound    = errors.New("crm sync config not found")
	ErrCRMSyncConfigConflict    = errors.New("crm sync config already exists for table")
	ErrCRMSyncInvalidInput      = errors.New("invalid crm sync configuration")
	ErrCRMSyncRunInProgress     = errors.New("crm sync run already in progress")
	ErrHubSpotSignatureInvalid  = errors.New("invalid hubspot signature")
	ErrHubSpotTimestampExpired  = errors.New("hubspot request timestamp outside 5-minute replay window")
	ErrHubSpotSecretUnavailable = errors.New("hubspot client secret is not configured")
)

// CRMSyncConfig represents a row in public.crm_sync_configs.
type CRMSyncConfig struct {
	ID             string            `json:"id"`
	WorkspaceID    string            `json:"workspace_id"`
	TableID        string            `json:"table_id"`
	ConnectionID   string            `json:"connection_id"`
	Provider       string            `json:"provider"`
	PortalID       string            `json:"portal_id"`
	ObjectType     string            `json:"object_type"`
	FieldMappings  map[string]string `json:"field_mappings"`
	Direction      string            `json:"direction"`
	ConflictPolicy string            `json:"conflict_policy"`
	Cursor         string            `json:"cursor,omitempty"`
	LastSyncedAt   *time.Time        `json:"last_synced_at,omitempty"`
	Status         string            `json:"status"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// CRMSyncRecordMap represents a row in public.crm_sync_record_map.
type CRMSyncRecordMap struct {
	ID               string            `json:"id"`
	SyncConfigID     string            `json:"sync_config_id"`
	TableRowID       string            `json:"table_row_id"`
	ExternalRecordID string            `json:"external_record_id"`
	LastSyncedHash   string            `json:"last_synced_hash"`
	LastSyncedFields map[string]string `json:"last_synced_fields,omitempty"`
	LastSyncOrigin   string            `json:"last_sync_origin"`
	LastSyncedAt     time.Time         `json:"last_synced_at"`
}

// TableRowsMutatedEvent is published to texau.events with routing key "table.rows.mutated".
type TableRowsMutatedEvent struct {
	WorkspaceID string    `json:"workspace_id"`
	TableID     string    `json:"table_id"`
	RowIDs      []string  `json:"row_ids"`
	Source      string    `json:"source"`
	MutatedAt   time.Time `json:"mutated_at"`
}

// CRMSyncRecord is an outbound table row payload mapped to CRM property names.
type CRMSyncRecord struct {
	TableRowID       string                 `json:"table_row_id"`
	ExternalRecordID string                 `json:"external_record_id,omitempty"`
	Properties       map[string]interface{} `json:"properties"`
}

// CRMSyncRecordError captures a per-record push error without aborting other records.
type CRMSyncRecordError struct {
	TableRowID       string `json:"table_row_id"`
	ExternalRecordID string `json:"external_record_id,omitempty"`
	Error            string `json:"error"`
}

// HubSpotBatchPushResult is returned by PushBatchToHubSpot.
type HubSpotBatchPushResult struct {
	Synced []CRMSyncRecordMap   `json:"synced"`
	Failed []CRMSyncRecordError `json:"failed,omitempty"`
}

// HubSpotObject represents a single CRM v3 object returned by HubSpot.
type HubSpotObject struct {
	ID         string                 `json:"id"`
	Properties map[string]interface{} `json:"properties"`
	UpdatedAt  string                 `json:"updatedAt,omitempty"`
	// ObjectWriteTraceID echoes the objectWriteTraceId sent on batch writes so results can be
	// matched to inputs without relying on response order.
	ObjectWriteTraceID string `json:"objectWriteTraceId,omitempty"`
}

// HubSpotPollResult is returned by PollHubSpotChanges.
type HubSpotPollResult struct {
	Changes       []HubSpotObject `json:"changes"`
	SkippedEchoes int             `json:"skipped_echoes"`
	NextCursor    string          `json:"next_cursor"`
}

// HubSpotWebhookEvent represents an element in HubSpot's webhook event batch JSON array.
type HubSpotWebhookEvent struct {
	EventID          int64  `json:"eventId"`
	SubscriptionID   int64  `json:"subscriptionId"`
	PortalID         int64  `json:"portalId"`
	AppID            int64  `json:"appId"`
	OccurredAt       int64  `json:"occurredAt"`
	SubscriptionType string `json:"subscriptionType"`
	ObjectID         int64  `json:"objectId"`
	PropertyName     string `json:"propertyName"`
	PropertyValue    string `json:"propertyValue"`
}

// HubSpotWebhookProcessResult summarizes a processed HubSpot webhook batch.
type HubSpotWebhookProcessResult struct {
	Processed        int `json:"processed"`
	SkippedEchoes    int `json:"skipped_echoes"`
	Unlinked         int `json:"unlinked"`
	UnmatchedPortals int `json:"unmatched_portals"`
	ConflictsSkipped int `json:"conflicts_skipped"`
}

// CRMSyncRunResult summarizes a manual or scheduled sync trigger.
type CRMSyncRunResult struct {
	SyncConfigID  string `json:"sync_config_id"`
	Direction     string `json:"direction"`
	PushedCount   int    `json:"pushed_count"`
	PulledCount   int    `json:"pulled_count"`
	SkippedEchoes int    `json:"skipped_echoes"`
	// ConflictsSkipped counts inbound HubSpot changes dropped because the table row changed
	// too and the conflict policy kept the TexAu value (it is pushed by the outbound step).
	ConflictsSkipped int       `json:"conflicts_skipped"`
	Errors           []string  `json:"errors,omitempty"`
	Status           string    `json:"status"`
	RanAt            time.Time `json:"ran_at"`
}

// CRMSyncCredentialResolver resolves a HubSpot OAuth access token for a workspace connection.
type CRMSyncCredentialResolver interface {
	ResolveAccessToken(ctx context.Context, workspaceID, connectionID string) (string, error)
}

// CRMSyncTableRow represents a table row with its mapped columnID -> cell value pairs.
type CRMSyncTableRow struct {
	RowID  string
	Values map[string]interface{}
	// UpdatedAt is the latest updatedAt across the loaded cells (zero if unknown).
	UpdatedAt time.Time
}

// CRMSyncTableAdapter reads and writes table rows and cell values for CRM two-way sync.
type CRMSyncTableAdapter interface {
	LoadTableRows(ctx context.Context, tableID string, columnIDs []string) ([]CRMSyncTableRow, error)
	LoadTableRowsByID(ctx context.Context, tableID string, rowIDs []string, columnIDs []string) ([]CRMSyncTableRow, error)
	UpsertRowCells(ctx context.Context, tableID string, rowID string, columnValues map[string]interface{}) (string, error)
}

// CRMSyncEventPublisher publishes JSON domain events to a RabbitMQ topic exchange.
type CRMSyncEventPublisher interface {
	PublishToExchange(ctx context.Context, exchange, routingKey string, body []byte) error
}

const crmSyncTokenRefreshSkew = 2 * time.Minute

type oauthTokenRefresher interface {
	RefreshIntegrationToken(ctx context.Context, workspaceID, connectionID string) (*responses.IntegrationConnectionResponse, error)
}

type serviceCRMSyncCredentialResolver struct {
	repo                 data.RepositoryManager
	secretsManagerClient secretsmanager.Client
	refresher            oauthTokenRefresher
	nowFn                func() time.Time
	refreshLocks         sync.Map // map[string]*sync.Mutex keyed by workspaceID + ":" + connectionID
}

func (r *serviceCRMSyncCredentialResolver) now() time.Time {
	if r != nil && r.nowFn != nil {
		return r.nowFn().UTC()
	}
	return time.Now().UTC()
}

func (r *serviceCRMSyncCredentialResolver) lockConnection(workspaceID, connectionID string) func() {
	key := workspaceID + ":" + connectionID
	muIface, _ := r.refreshLocks.LoadOrStore(key, &sync.Mutex{})
	mu := muIface.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func crmCredentialsExpiry(apiKey *models.WorkspaceApiKey, creds *clients.CrmCredentials) (time.Time, bool) {
	if apiKey != nil && apiKey.AuthConfig != nil {
		switch v := apiKey.AuthConfig["expires_at"].(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
					return t.UTC(), true
				}
			}
		case time.Time:
			if !v.IsZero() {
				return v.UTC(), true
			}
		}
	}
	if creds != nil && creds.ExpiresIn > 0 {
		if s := strings.TrimSpace(creds.IssuedAt); s != "" {
			if issuedAt, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return issuedAt.UTC().Add(time.Duration(creds.ExpiresIn) * time.Second), true
			}
		}
	}
	return time.Time{}, false
}

func (r *serviceCRMSyncCredentialResolver) needsRefresh(apiKey *models.WorkspaceApiKey, creds *clients.CrmCredentials) bool {
	if creds == nil || strings.TrimSpace(creds.RefreshToken) == "" {
		return false
	}
	expiresAt, ok := crmCredentialsExpiry(apiKey, creds)
	if !ok {
		return false
	}
	return !r.now().Before(expiresAt.Add(-crmSyncTokenRefreshSkew))
}

func (r *serviceCRMSyncCredentialResolver) ResolveAccessToken(ctx context.Context, workspaceID, connectionID string) (string, error) {
	if r == nil || r.repo == nil || r.secretsManagerClient == nil {
		return "", errors.New("crm sync credential resolver is not configured")
	}
	apiKey, err := r.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve crm connection %q: %w", connectionID, err)
	}
	if apiKey == nil {
		return "", fmt.Errorf("failed to resolve crm connection %q: not found", connectionID)
	}
	creds, err := clients.GetCrmCredentials(ctx, r.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID)
	if err != nil {
		return "", fmt.Errorf("failed to fetch crm credentials: %w", err)
	}
	if r.refresher != nil && r.needsRefresh(apiKey, creds) {
		unlock := r.lockConnection(workspaceID, connectionID)
		defer unlock()

		if latestKey, kErr := r.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connectionID, workspaceID); kErr == nil && latestKey != nil {
			apiKey = latestKey
		}
		if latestCreds, cErr := clients.GetCrmCredentials(ctx, r.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID); cErr == nil && latestCreds != nil {
			creds = latestCreds
		}
		if r.needsRefresh(apiKey, creds) {
			if _, err := r.refresher.RefreshIntegrationToken(ctx, workspaceID, connectionID); err != nil {
				return "", fmt.Errorf("failed to refresh expired hubspot token: %w", err)
			}
			creds, err = clients.GetCrmCredentials(ctx, r.secretsManagerClient, apiKey.OrganizationID, workspaceID, apiKey.PackageID)
			if err != nil {
				return "", fmt.Errorf("failed to fetch refreshed crm credentials: %w", err)
			}
		}
	}
	token := strings.TrimSpace(creds.AccessToken)
	if token == "" {
		return "", errors.New("hubspot connection has empty access_token")
	}
	return token, nil
}

// CRMSyncRepository defines persistence for CRM sync configs and record mappings.
type CRMSyncRepository interface {
	GetSyncConfig(ctx context.Context, workspaceID, tableID string) (*CRMSyncConfig, error)
	CreateSyncConfig(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error)
	UpdateSyncConfig(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error)
	DeleteSyncConfig(ctx context.Context, workspaceID, tableID string) error
	ListSyncConfigsByPortalID(ctx context.Context, provider, portalID string) ([]*CRMSyncConfig, error)
	ListActiveSyncConfigs(ctx context.Context, provider string) ([]*CRMSyncConfig, error)
	GetRecordMapByRowID(ctx context.Context, syncConfigID, tableRowID string) (*CRMSyncRecordMap, error)
	GetRecordMapByExternalID(ctx context.Context, syncConfigID, externalRecordID string) (*CRMSyncRecordMap, error)
	UpsertRecordMap(ctx context.Context, rec *CRMSyncRecordMap) error
	UnlinkRecordMap(ctx context.Context, syncConfigID, externalRecordID string) error
}

// InMemoryCRMSyncRepository is a thread-safe in-memory CRMSyncRepository for tests and default wiring.
type InMemoryCRMSyncRepository struct {
	mu      sync.RWMutex
	configs map[string]*CRMSyncConfig    // key: workspaceID + ":" + tableID
	maps    map[string]*CRMSyncRecordMap // key: syncConfigID + ":" + externalRecordID
}

// NewInMemoryCRMSyncRepository constructs an empty in-memory CRM sync repository.
func NewInMemoryCRMSyncRepository() *InMemoryCRMSyncRepository {
	return &InMemoryCRMSyncRepository{
		configs: make(map[string]*CRMSyncConfig),
		maps:    make(map[string]*CRMSyncRecordMap),
	}
}

func (r *InMemoryCRMSyncRepository) configKey(workspaceID, tableID string) string {
	return workspaceID + ":" + tableID
}

func (r *InMemoryCRMSyncRepository) mapKey(syncConfigID, externalRecordID string) string {
	return syncConfigID + ":" + externalRecordID
}

func cloneCRMSyncConfig(cfg *CRMSyncConfig) *CRMSyncConfig {
	if cfg == nil {
		return nil
	}
	cp := *cfg
	if cfg.FieldMappings != nil {
		cp.FieldMappings = make(map[string]string, len(cfg.FieldMappings))
		for k, v := range cfg.FieldMappings {
			cp.FieldMappings[k] = v
		}
	}
	if cfg.LastSyncedAt != nil {
		t := *cfg.LastSyncedAt
		cp.LastSyncedAt = &t
	}
	return &cp
}

func cloneCRMSyncRecordMap(rec *CRMSyncRecordMap) *CRMSyncRecordMap {
	if rec == nil {
		return nil
	}
	cp := *rec
	if rec.LastSyncedFields != nil {
		cp.LastSyncedFields = make(map[string]string, len(rec.LastSyncedFields))
		for k, v := range rec.LastSyncedFields {
			cp.LastSyncedFields[k] = v
		}
	}
	return &cp
}

func (r *InMemoryCRMSyncRepository) GetSyncConfig(_ context.Context, workspaceID, tableID string) (*CRMSyncConfig, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cfg, ok := r.configs[r.configKey(workspaceID, tableID)]
	if !ok {
		return nil, ErrCRMSyncConfigNotFound
	}
	return cloneCRMSyncConfig(cfg), nil
}

func (r *InMemoryCRMSyncRepository) CreateSyncConfig(_ context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.configKey(cfg.WorkspaceID, cfg.TableID)
	if _, exists := r.configs[key]; exists {
		return nil, ErrCRMSyncConfigConflict
	}
	cp := cloneCRMSyncConfig(cfg)
	if cp.ID == "" {
		cp.ID = uuid.Must(uuid.NewV7()).String()
	}
	now := time.Now().UTC()
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = now
	}
	cp.UpdatedAt = now
	r.configs[key] = cp
	return cloneCRMSyncConfig(cp), nil
}

func (r *InMemoryCRMSyncRepository) UpdateSyncConfig(_ context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.configKey(cfg.WorkspaceID, cfg.TableID)
	existing, exists := r.configs[key]
	if !exists {
		return nil, ErrCRMSyncConfigNotFound
	}
	cp := cloneCRMSyncConfig(cfg)
	cp.ID = existing.ID
	cp.CreatedAt = existing.CreatedAt
	cp.UpdatedAt = time.Now().UTC()
	// Same rule as the Postgres repository: a new object type or portal invalidates cursor and maps.
	if existing.ObjectType != cp.ObjectType || existing.PortalID != cp.PortalID {
		cp.Cursor = ""
		for mapKey, rec := range r.maps {
			if rec.SyncConfigID == existing.ID {
				delete(r.maps, mapKey)
			}
		}
	}
	r.configs[key] = cp
	return cloneCRMSyncConfig(cp), nil
}

// UpdateSyncProgress writes only cursor and last_synced_at.
func (r *InMemoryCRMSyncRepository) UpdateSyncProgress(_ context.Context, configID, cursor string, lastSyncedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cfg := range r.configs {
		if cfg.ID == configID {
			if cursor != "" {
				cfg.Cursor = cursor
			}
			t := lastSyncedAt
			cfg.LastSyncedAt = &t
			return nil
		}
	}
	return ErrCRMSyncConfigNotFound
}

func (r *InMemoryCRMSyncRepository) DeleteSyncConfig(_ context.Context, workspaceID, tableID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := r.configKey(workspaceID, tableID)
	existing, exists := r.configs[key]
	if !exists {
		return ErrCRMSyncConfigNotFound
	}
	delete(r.configs, key)
	// Cascade delete record maps for this config.
	for mk, rec := range r.maps {
		if rec.SyncConfigID == existing.ID {
			delete(r.maps, mk)
		}
	}
	return nil
}

func (r *InMemoryCRMSyncRepository) ListSyncConfigsByPortalID(_ context.Context, provider, portalID string) ([]*CRMSyncConfig, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*CRMSyncConfig
	for _, cfg := range r.configs {
		if strings.EqualFold(cfg.Provider, provider) && cfg.PortalID == portalID && cfg.Status == CRMSyncStatusActive {
			out = append(out, cloneCRMSyncConfig(cfg))
		}
	}
	return out, nil
}

func (r *InMemoryCRMSyncRepository) ListActiveSyncConfigs(_ context.Context, provider string) ([]*CRMSyncConfig, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*CRMSyncConfig
	for _, cfg := range r.configs {
		if cfg.Status != CRMSyncStatusActive {
			continue
		}
		if strings.TrimSpace(provider) != "" && !strings.EqualFold(cfg.Provider, provider) {
			continue
		}
		out = append(out, cloneCRMSyncConfig(cfg))
	}
	return out, nil
}

func (r *InMemoryCRMSyncRepository) GetRecordMapByRowID(_ context.Context, syncConfigID, tableRowID string) (*CRMSyncRecordMap, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, rec := range r.maps {
		if rec.SyncConfigID == syncConfigID && rec.TableRowID == tableRowID {
			return cloneCRMSyncRecordMap(rec), nil
		}
	}
	return nil, nil
}

func (r *InMemoryCRMSyncRepository) GetRecordMapByExternalID(_ context.Context, syncConfigID, externalRecordID string) (*CRMSyncRecordMap, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.maps[r.mapKey(syncConfigID, externalRecordID)]
	if !ok {
		return nil, nil
	}
	return cloneCRMSyncRecordMap(rec), nil
}

func (r *InMemoryCRMSyncRepository) UpsertRecordMap(_ context.Context, rec *CRMSyncRecordMap) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := cloneCRMSyncRecordMap(rec)
	if cp.ID == "" {
		cp.ID = uuid.Must(uuid.NewV7()).String()
	}
	if cp.LastSyncedAt.IsZero() {
		cp.LastSyncedAt = time.Now().UTC()
	}
	if cp.TableRowID != "" {
		for k, existing := range r.maps {
			if existing.SyncConfigID == cp.SyncConfigID && existing.TableRowID == cp.TableRowID && existing.ExternalRecordID != cp.ExternalRecordID {
				delete(r.maps, k)
			}
		}
	}
	r.maps[r.mapKey(cp.SyncConfigID, cp.ExternalRecordID)] = cp
	return nil
}

func (r *InMemoryCRMSyncRepository) UnlinkRecordMap(_ context.Context, syncConfigID, externalRecordID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.maps, r.mapKey(syncConfigID, externalRecordID))
	return nil
}

// ComputeSyncFieldHash canonicalizes mapped-field key/value pairs (sorted keys, trimmed
// stringified values) and returns the lowercase hex SHA-256 digest.
// AG2 invariant: callers MUST pass HubSpot's normalized response properties, never raw outbound payloads.
func ComputeSyncFieldHash(mappedValues map[string]interface{}) string {
	if len(mappedValues) == 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:])
	}

	keys := make([]string, 0, len(mappedValues))
	for k := range mappedValues {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	h := sha256.New()
	for _, k := range keys {
		canonicalVal := normalizeSyncValueForHash(k, mappedValues[k])
		keyJSON, _ := json.Marshal(k)
		valJSON, _ := json.Marshal(canonicalVal)
		h.Write(keyJSON)
		h.Write([]byte("="))
		h.Write(valJSON)
		h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// normalizeSyncValueForHash canonicalizes a value so cosmetic differences (email case, "10.0" vs "10")
// do not make an unchanged row look dirty and get re-pushed. Numbers with leading zeros or a
// leading "+" (phone numbers, zip codes) are left as strings.
func normalizeSyncValueForHash(key string, v interface{}) string {
	str := canonicalizeSyncValue(v)
	if strings.EqualFold(key, "email") {
		return strings.ToLower(str)
	}
	if str == "" || str[0] == '+' || (len(str) > 1 && str[0] == '0' && str[1] != '.') {
		return str
	}
	if f, err := strconv.ParseFloat(str, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return str
}

func canonicalizeSyncValue(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case json.Number:
		return strings.TrimSpace(val.String())
	case float64:
		return strings.TrimSpace(strconv.FormatFloat(val, 'f', -1, 64))
	case float32:
		return strings.TrimSpace(strconv.FormatFloat(float64(val), 'f', -1, 32))
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case bool:
		return strconv.FormatBool(val)
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return strings.TrimSpace(fmt.Sprintf("%v", val))
		}
		return strings.TrimSpace(string(b))
	}
}

// IsEchoUpdate reports whether incomingMappedValues hash to lastSyncedHash, indicating an echo
// of a write that TexAu itself pushed to the CRM.
func IsEchoUpdate(lastSyncedHash string, incomingMappedValues map[string]interface{}) bool {
	trimmed := strings.TrimSpace(lastSyncedHash)
	if trimmed == "" {
		return false
	}
	incomingHash := ComputeSyncFieldHash(incomingMappedValues)
	return subtle.ConstantTimeCompare([]byte(trimmed), []byte(incomingHash)) == 1
}

// VerifyHubSpotSignatureV3 verifies HubSpot's X-HubSpot-Signature-v3 header using constant-time
// HMAC-SHA256 comparison and enforces the 5-minute (300,000 ms) timestamp replay window.
//
// Signature format: base64(HMAC-SHA256(clientSecret, method + uri + body + timestamp))
func VerifyHubSpotSignatureV3(
	clientSecret string,
	method string,
	uri string,
	body []byte,
	timestampHeader string,
	signatureHeader string,
	now time.Time,
) error {
	if strings.TrimSpace(clientSecret) == "" {
		return ErrHubSpotSecretUnavailable
	}
	tsStr := strings.TrimSpace(timestampHeader)
	sigStr := strings.TrimSpace(signatureHeader)
	if tsStr == "" || sigStr == "" {
		return ErrHubSpotSignatureInvalid
	}

	tsMillis, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return ErrHubSpotTimestampExpired
	}

	if now.IsZero() {
		now = time.Now()
	}
	diffMillis := now.UnixMilli() - tsMillis
	if diffMillis < 0 {
		diffMillis = -diffMillis
	}
	if diffMillis > HubSpotSignatureMaxAge.Milliseconds() {
		return ErrHubSpotTimestampExpired
	}

	source := strings.ToUpper(strings.TrimSpace(method)) + uri + string(body) + tsStr
	mac := hmac.New(sha256.New, []byte(clientSecret))
	mac.Write([]byte(source))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(sigStr)) {
		return ErrHubSpotSignatureInvalid
	}
	return nil
}

// crmSyncAdvisoryLocker is implemented by repositories that can serialize a sync config across
// replicas (Postgres advisory lock). The in-memory repository relies on the in-process mutex only.
type crmSyncAdvisoryLocker interface {
	TryLockSyncConfig(ctx context.Context, configID string) (release func(), acquired bool, err error)
}

// crmSyncProgressUpdater persists only run progress (cursor, last_synced_at) so a run never
// overwrites user edits (mappings, direction, status) made while it was in flight.
type crmSyncProgressUpdater interface {
	UpdateSyncProgress(ctx context.Context, configID, cursor string, lastSyncedAt time.Time) error
}

// CRMSyncService orchestrates HubSpot two-way sync: config CRUD, outbound batch push,
// inbound polling, webhook verification/processing, and echo-loop prevention.
type CRMSyncService struct {
	repo           CRMSyncRepository
	credResolver   CRMSyncCredentialResolver
	tableAdapter   CRMSyncTableAdapter
	eventPublisher CRMSyncEventPublisher
	rowBudget      CRMSyncRowBudgetFunc
	tableNotifier  CRMSyncTableNotifyFunc
	baseURL        string
	httpClient     *http.Client
	sleepFn        func(ctx context.Context, d time.Duration) error
	nowFn          func() time.Time
	syncLocks      sync.Map // map[string]*sync.Mutex keyed by sync_config_id
}

func (s *CRMSyncService) lockSyncConfig(configID string) func() {
	muIface, _ := s.syncLocks.LoadOrStore(configID, &sync.Mutex{})
	mu := muIface.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// NewCRMSyncServiceWithDB creates a CRMSyncService backed by PostgresCRMSyncRepository
// and PostgresCRMSyncTableAdapter when db != nil, falling back to InMemoryCRMSyncRepository when db == nil.
func NewCRMSyncServiceWithDB(db *gorm.DB, baseURL string, httpClient *http.Client) *CRMSyncService {
	var repo CRMSyncRepository
	if db != nil {
		repo = NewPostgresCRMSyncRepository(db)
	}
	svc := NewCRMSyncService(repo, baseURL, httpClient)
	if db != nil {
		svc.SetTableAdapter(NewPostgresCRMSyncTableAdapter(db))
	}
	return svc
}

// SetCredentialResolver configures how HubSpot OAuth access tokens are resolved for RunSync.
func (s *CRMSyncService) SetCredentialResolver(r CRMSyncCredentialResolver) {
	s.credResolver = r
}

// SetTableAdapter configures the table row/cell reader & writer used by RunSync and webhook ingestion.
func (s *CRMSyncService) SetTableAdapter(a CRMSyncTableAdapter) {
	s.tableAdapter = a
}

// SetEventPublisher configures the RabbitMQ publisher used for table.rows.mutated events.
func (s *CRMSyncService) SetEventPublisher(p CRMSyncEventPublisher) {
	s.eventPublisher = p
}

// CRMSyncRowBudgetFunc reports how many more rows the table may hold under the workspace plan
// (remaining, never negative) and the plan limit itself.
type CRMSyncRowBudgetFunc func(ctx context.Context, workspaceID, tableID string) (remaining int, limit int, err error)

// CRMSyncTableNotifyFunc tells clients that have the table open that rows changed.
type CRMSyncTableNotifyFunc func(ctx context.Context, tableID string, rowIDs []string)

// SetRowBudget configures the plan row limit check applied before inbound sync creates rows.
// Without it, inbound sync creates rows without a limit.
func (s *CRMSyncService) SetRowBudget(f CRMSyncRowBudgetFunc) {
	s.rowBudget = f
}

// SetTableNotifier configures the live-update hook called after inbound sync writes rows.
func (s *CRMSyncService) SetTableNotifier(f CRMSyncTableNotifyFunc) {
	s.tableNotifier = f
}

// NewCRMSyncService creates a CRMSyncService. Any nil dependency falls back to a safe default.
func NewCRMSyncService(repo CRMSyncRepository, baseURL string, httpClient *http.Client) *CRMSyncService {
	if repo == nil {
		repo = NewInMemoryCRMSyncRepository()
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = HubSpotAPIBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &CRMSyncService{
		repo:       repo,
		baseURL:    base,
		httpClient: httpClient,
		sleepFn:    defaultContextSleep,
		nowFn:      time.Now,
	}
}

func defaultContextSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ValidateSyncConfig checks required fields and allowed enum values.
func ValidateSyncConfig(cfg *CRMSyncConfig) error {
	if cfg == nil {
		return fmt.Errorf("%w: config is nil", ErrCRMSyncInvalidInput)
	}
	if strings.TrimSpace(cfg.WorkspaceID) == "" || strings.TrimSpace(cfg.TableID) == "" {
		return fmt.Errorf("%w: workspace_id and table_id are required", ErrCRMSyncInvalidInput)
	}
	if strings.TrimSpace(cfg.ConnectionID) == "" {
		return fmt.Errorf("%w: connection_id is required", ErrCRMSyncInvalidInput)
	}
	if strings.TrimSpace(cfg.PortalID) == "" {
		return fmt.Errorf("%w: portal_id is required", ErrCRMSyncInvalidInput)
	}
	if strings.TrimSpace(cfg.Provider) == "" {
		cfg.Provider = CRMSyncProviderHubSpot
	}
	switch cfg.Provider {
	case CRMSyncProviderHubSpot:
	default:
		return fmt.Errorf("%w: provider must be hubspot", ErrCRMSyncInvalidInput)
	}
	switch cfg.ObjectType {
	case CRMSyncObjectContacts, CRMSyncObjectCompanies, CRMSyncObjectDeals:
	default:
		return fmt.Errorf("%w: object_type must be contacts, companies, or deals", ErrCRMSyncInvalidInput)
	}
	if cfg.Direction == "" {
		cfg.Direction = CRMSyncDirectionBidirectional
	}
	switch cfg.Direction {
	case CRMSyncDirectionOutbound, CRMSyncDirectionInbound, CRMSyncDirectionBidirectional:
	default:
		return fmt.Errorf("%w: direction must be outbound, inbound, or bidirectional", ErrCRMSyncInvalidInput)
	}
	if cfg.ConflictPolicy == "" {
		cfg.ConflictPolicy = CRMSyncConflictLastWriteWins
	}
	switch cfg.ConflictPolicy {
	case CRMSyncConflictLastWriteWins, CRMSyncConflictCRMWins, CRMSyncConflictTexAuWins:
	default:
		return fmt.Errorf("%w: conflict_policy must be last_write_wins, crm_wins, or texau_wins", ErrCRMSyncInvalidInput)
	}
	if cfg.Status == "" {
		cfg.Status = CRMSyncStatusActive
	}
	switch cfg.Status {
	case CRMSyncStatusActive, CRMSyncStatusPaused, CRMSyncStatusError:
	default:
		return fmt.Errorf("%w: status must be active, paused, or error", ErrCRMSyncInvalidInput)
	}
	if len(cfg.FieldMappings) == 0 || len(mappedCRMPropertyNames(cfg.FieldMappings)) == 0 {
		return fmt.Errorf("%w: field_mappings must contain at least one mapped field", ErrCRMSyncInvalidInput)
	}
	return nil
}

func (s *CRMSyncService) GetSyncConfig(ctx context.Context, workspaceID, tableID string) (*CRMSyncConfig, error) {
	return s.repo.GetSyncConfig(ctx, workspaceID, tableID)
}

func (s *CRMSyncService) CreateSyncConfig(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	if err := ValidateSyncConfig(cfg); err != nil {
		return nil, err
	}
	return s.repo.CreateSyncConfig(ctx, cfg)
}

func (s *CRMSyncService) UpdateSyncConfig(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	if err := ValidateSyncConfig(cfg); err != nil {
		return nil, err
	}
	return s.repo.UpdateSyncConfig(ctx, cfg)
}

func (s *CRMSyncService) DeleteSyncConfig(ctx context.Context, workspaceID, tableID string) error {
	return s.repo.DeleteSyncConfig(ctx, workspaceID, tableID)
}

// RunSync triggers a live sync run for the table's sync configuration:
//   - Acquires a per-sync_config_id mutex to serialize concurrent manual runs and periodic polls.
//   - Rejects non-active (e.g. paused/error) sync configurations.
//   - Resolves the HubSpot OAuth access token via credResolver.
//   - For inbound / bidirectional: runs FIRST — polls HubSpot changes since cfg.Cursor, upserts
//     non-echo rows into tableAdapter, updates record maps, advances cfg.Cursor, and publishes
//     table.rows.mutated.
//   - For outbound / bidirectional: runs SECOND — loads mapped rows from tableAdapter, computes
//     each row's canonical mapped-field hash, skips unchanged rows matching existing
//     LastSyncedHash, and pushes only new/changed rows to HubSpot.
func (s *CRMSyncService) RunSync(ctx context.Context, workspaceID, tableID string) (*CRMSyncRunResult, error) {
	initialCfg, err := s.repo.GetSyncConfig(ctx, workspaceID, tableID)
	if err != nil {
		return nil, err
	}

	unlock := s.lockSyncConfig(initialCfg.ID)
	defer unlock()

	// Cross-replica guard: the in-process mutex above only serializes runs inside this process.
	if locker, ok := s.repo.(crmSyncAdvisoryLocker); ok {
		release, acquired, lockErr := locker.TryLockSyncConfig(ctx, initialCfg.ID)
		if lockErr != nil {
			return nil, fmt.Errorf("failed to acquire sync lock: %w", lockErr)
		}
		if !acquired {
			return nil, fmt.Errorf("%w: sync config %s is already running", ErrCRMSyncRunInProgress, initialCfg.ID)
		}
		defer release()
	}

	// Re-fetch config after acquiring the per-config lock so we observe the latest cursor/status.
	cfg, err := s.repo.GetSyncConfig(ctx, workspaceID, tableID)
	if err != nil {
		return nil, err
	}
	if cfg.Status != CRMSyncStatusActive {
		return nil, fmt.Errorf("%w: sync config %s is not active (status=%s)", ErrCRMSyncInvalidInput, cfg.ID, cfg.Status)
	}
	if s.credResolver == nil {
		return nil, errors.New("crm sync credential resolver is not configured")
	}

	accessToken, err := s.credResolver.ResolveAccessToken(ctx, cfg.WorkspaceID, cfg.ConnectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve hubspot access token: %w", err)
	}

	now := s.nowFn().UTC()
	result := &CRMSyncRunResult{
		SyncConfigID: cfg.ID,
		Direction:    cfg.Direction,
		Status:       cfg.Status,
		RanAt:        now,
	}

	mappedCRMFields := mappedCRMPropertyNames(cfg.FieldMappings)

	// 1. Inbound sync FIRST: poll HubSpot changes since cfg.Cursor, upsert non-echo rows, advance cursor.
	// Running inbound before outbound ensures newer HubSpot edits are pulled before outbound runs.
	if cfg.Direction == CRMSyncDirectionInbound || cfg.Direction == CRMSyncDirectionBidirectional {
		pollRes, pollErr := s.PollHubSpotChanges(ctx, cfg, accessToken, cfg.Cursor)
		if pollErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("inbound poll failed: %v", pollErr))
		}
		// A partial result (error after some pages) still carries a valid cursor for the pages read.
		if pollRes != nil {
			result.SkippedEchoes += pollRes.SkippedEchoes
			crmToCols := reverseFieldMappings(cfg.FieldMappings)
			var mutatedRowIDs []string
			inboundBatchFailed := false

			// Conflict detection needs the current table rows; crm_wins and inbound-only configs skip it.
			var localRows map[string]CRMSyncTableRow
			if crmSyncChecksConflicts(cfg) && s.tableAdapter != nil && len(pollRes.Changes) > 0 {
				rows, loadErr := s.tableAdapter.LoadTableRows(ctx, cfg.TableID, mappedTableColumnIDs(cfg.FieldMappings))
				if loadErr != nil {
					// Applying blind could overwrite unsynced TexAu edits, so skip inbound this run.
					result.Errors = append(result.Errors, fmt.Sprintf("inbound conflict check failed: %v", loadErr))
					pollRes.Changes = nil
					inboundBatchFailed = true
				}
				localRows = make(map[string]CRMSyncTableRow, len(rows))
				for _, r := range rows {
					localRows[r.RowID] = r
				}
			}

			adopter := newCRMSyncRowAdopter(s, cfg, crmToCols)
			rowsLeft, rowLimit, budgetLoaded := 0, 0, false
			skippedForLimit := 0

			for _, obj := range pollRes.Changes {
				colValues := make(map[string]interface{})
				for crmProp, colIDs := range crmToCols {
					if val, ok := obj.Properties[crmProp]; ok {
						for _, colID := range colIDs {
							colValues[colID] = val
						}
					}
				}
				if len(colValues) == 0 {
					continue
				}

				existing, mapErr := s.repo.GetRecordMapByExternalID(ctx, cfg.ID, obj.ID)
				if mapErr != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("record %s map lookup failed: %v", obj.ID, mapErr))
					inboundBatchFailed = true
					continue
				}
				rowID := ""
				if existing != nil {
					rowID = existing.TableRowID
					if row, ok := localRows[rowID]; ok {
						localHash := ComputeSyncFieldHash(extractMappedResponseProperties(rowCRMProperties(cfg.FieldMappings, row), mappedCRMFields, nil))
						remoteAt, _ := time.Parse(time.RFC3339, obj.UpdatedAt)
						if inboundLosesConflict(cfg.ConflictPolicy, localHash != existing.LastSyncedHash, row.UpdatedAt, remoteAt) {
							result.ConflictsSkipped++
							continue
						}
					}
				}

				hashProps := extractMappedResponseProperties(obj.Properties, mappedCRMFields, nil)
				linkOnly := false
				if existing == nil {
					// First time this HubSpot record is seen. If the table already holds an unlinked
					// row for the same email or domain, link that row instead of adding a duplicate.
					adopted, adoptErr := adopter.match(ctx, obj)
					if adoptErr != nil {
						result.Errors = append(result.Errors, fmt.Sprintf("record %s row match failed: %v", obj.ID, adoptErr))
						inboundBatchFailed = true
						continue
					}
					if adopted != nil {
						rowID = adopted.RowID
						if crmSyncChecksConflicts(cfg) {
							localHash := ComputeSyncFieldHash(extractMappedResponseProperties(rowCRMProperties(cfg.FieldMappings, *adopted), mappedCRMFields, nil))
							remoteAt, _ := time.Parse(time.RFC3339, obj.UpdatedAt)
							// The row keeps its values and stays linked; outbound pushes them next.
							linkOnly = inboundLosesConflict(cfg.ConflictPolicy, localHash != ComputeSyncFieldHash(hashProps), adopted.UpdatedAt, remoteAt)
						}
					}
				}

				if rowID == "" && s.tableAdapter != nil && s.rowBudget != nil {
					if !budgetLoaded {
						var budgetErr error
						rowsLeft, rowLimit, budgetErr = s.rowBudget(ctx, cfg.WorkspaceID, cfg.TableID)
						if budgetErr != nil {
							// Unknown limit: do not create rows this run, and keep the cursor to retry.
							result.Errors = append(result.Errors, fmt.Sprintf("row limit check failed: %v", budgetErr))
							pollRes.NextCursor = ""
							rowsLeft = 0
						}
						budgetLoaded = true
					}
					if rowsLeft <= 0 {
						skippedForLimit++
						continue
					}
					rowsLeft--
				}

				if linkOnly {
					result.ConflictsSkipped++
				} else if s.tableAdapter != nil {
					writtenRowID, upsertErr := s.tableAdapter.UpsertRowCells(ctx, cfg.TableID, rowID, colValues)
					if upsertErr != nil {
						result.Errors = append(result.Errors, fmt.Sprintf("record %s upsert failed: %v", obj.ID, upsertErr))
						inboundBatchFailed = true
						continue
					}
					rowID = writtenRowID
				}

				recMap := &CRMSyncRecordMap{
					SyncConfigID:     cfg.ID,
					TableRowID:       rowID,
					ExternalRecordID: obj.ID,
					LastSyncedHash:   ComputeSyncFieldHash(hashProps),
					LastSyncedFields: canonicalizeMappedFields(hashProps),
					LastSyncOrigin:   CRMSyncOriginInbound,
					LastSyncedAt:     now,
				}
				if existing != nil {
					recMap.ID = existing.ID
				}
				if err := s.repo.UpsertRecordMap(ctx, recMap); err != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("record %s map persist failed: %v", obj.ID, err))
					inboundBatchFailed = true
					continue
				}

				if linkOnly {
					continue
				}
				result.PulledCount++
				if rowID != "" {
					mutatedRowIDs = append(mutatedRowIDs, rowID)
				}
			}

			if skippedForLimit > 0 && rowLimit > 0 {
				result.Errors = append(result.Errors, fmt.Sprintf(
					"%d HubSpot records were not imported: the table is at your plan's limit of %d rows per table",
					skippedForLimit, rowLimit))
			}

			if !inboundBatchFailed && pollRes.NextCursor != "" && pollRes.NextCursor != "0" {
				cfg.Cursor = pollRes.NextCursor
			}

			if len(mutatedRowIDs) > 0 {
				if pubErr := s.PublishTableRowsMutated(ctx, cfg.WorkspaceID, cfg.TableID, mutatedRowIDs, "crm_sync_poll"); pubErr != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("publish table.rows.mutated failed: %v", pubErr))
				}
			}
		}
	}

	// 2. Outbound sync SECOND: load mapped rows from TableRow/CellData and push only new/changed rows.
	if cfg.Direction == CRMSyncDirectionOutbound || cfg.Direction == CRMSyncDirectionBidirectional {
		if s.tableAdapter != nil {
			colIDs := mappedTableColumnIDs(cfg.FieldMappings)
			rows, loadErr := s.tableAdapter.LoadTableRows(ctx, cfg.TableID, colIDs)
			if loadErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("outbound load failed: %v", loadErr))
			} else if len(rows) > 0 {
				outbound := make([]CRMSyncRecord, 0, len(rows))
				for _, row := range rows {
					props := rowCRMProperties(cfg.FieldMappings, row)
					if len(props) == 0 {
						continue
					}
					extID := ""
					existing, mapErr := s.repo.GetRecordMapByRowID(ctx, cfg.ID, row.RowID)
					if mapErr != nil {
						// A failed lookup is not "unmapped": pushing would create a duplicate HubSpot record.
						result.Errors = append(result.Errors, fmt.Sprintf("row %s map lookup failed: %v", row.RowID, mapErr))
						continue
					}
					if existing != nil {
						extID = existing.ExternalRecordID
						rowHash := ComputeSyncFieldHash(extractMappedResponseProperties(props, mappedCRMFields, nil))
						if existing.LastSyncedHash != "" && rowHash == existing.LastSyncedHash {
							// Row matches last synced state (including fresh inbound pulls) — skip push.
							continue
						}
					}
					outbound = append(outbound, CRMSyncRecord{
						TableRowID:       row.RowID,
						ExternalRecordID: extID,
						Properties:       props,
					})
				}

				if len(outbound) > 0 {
					pushRes, pushErr := s.PushBatchToHubSpot(ctx, cfg, accessToken, outbound)
					if pushErr != nil {
						result.Errors = append(result.Errors, fmt.Sprintf("outbound push failed: %v", pushErr))
					} else {
						result.PushedCount += len(pushRes.Synced)
						for _, f := range pushRes.Failed {
							result.Errors = append(result.Errors, fmt.Sprintf("row %s: %s", f.TableRowID, f.Error))
						}
					}
				}
			}
		}
	}

	cfg.LastSyncedAt = &now
	if err := s.saveSyncProgress(ctx, cfg); err != nil {
		return nil, err
	}
	result.Status = cfg.Status
	return result, nil
}

// saveSyncProgress writes only cursor and last_synced_at, never the user-editable config columns.
func (s *CRMSyncService) saveSyncProgress(ctx context.Context, cfg *CRMSyncConfig) error {
	if u, ok := s.repo.(crmSyncProgressUpdater); ok {
		return u.UpdateSyncProgress(ctx, cfg.ID, cfg.Cursor, *cfg.LastSyncedAt)
	}
	_, err := s.repo.UpdateSyncConfig(ctx, cfg)
	return err
}

// PublishTableRowsMutated publishes a TableRowsMutatedEvent to texau.events (routing key "table.rows.mutated")
// when an eventPublisher is configured. It is a safe no-op when eventPublisher is nil or rowIDs is empty.
func (s *CRMSyncService) PublishTableRowsMutated(ctx context.Context, workspaceID, tableID string, rowIDs []string, source string) error {
	if len(rowIDs) == 0 {
		return nil
	}
	// Nothing consumes table.rows.mutated for the grid, so tell open tables directly.
	if s.tableNotifier != nil {
		s.tableNotifier(ctx, tableID, rowIDs)
	}
	if s.eventPublisher == nil {
		return nil
	}
	ev := TableRowsMutatedEvent{
		WorkspaceID: workspaceID,
		TableID:     tableID,
		RowIDs:      rowIDs,
		Source:      source,
		MutatedAt:   s.nowFn().UTC(),
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("failed to marshal table.rows.mutated event: %w", err)
	}
	return s.eventPublisher.PublishToExchange(ctx, ExchangeTexauEventsName, RoutingKeyTableRowsMutated, body)
}

// RunPeriodicPollAll runs sync across all active HubSpot sync configurations (used by the 15-min OSS poller).
// Errors for individual configs are collected without aborting the remaining configs.
func (s *CRMSyncService) RunPeriodicPollAll(ctx context.Context) ([]*CRMSyncRunResult, []error) {
	configs, err := s.repo.ListActiveSyncConfigs(ctx, CRMSyncProviderHubSpot)
	if err != nil {
		return nil, []error{err}
	}
	var results []*CRMSyncRunResult
	var errs []error
	for _, cfg := range configs {
		res, runErr := s.RunSync(ctx, cfg.WorkspaceID, cfg.TableID)
		if runErr != nil {
			errs = append(errs, fmt.Errorf("sync config %s (table %s): %w", cfg.ID, cfg.TableID, runErr))
			continue
		}
		results = append(results, res)
	}
	return results, errs
}

// crmSyncIdentityProperty is the HubSpot property that identifies a record of objectType across
// systems, the same one outbound sync matches on. Other object types have none.
func crmSyncIdentityProperty(objectType string) string {
	switch objectType {
	case CRMSyncObjectContacts:
		return "email"
	case CRMSyncObjectCompanies:
		return "domain"
	}
	return ""
}

// crmSyncRowAdopter finds, for an inbound HubSpot record that has no record map yet, a table row
// that already holds the same identity value and is not linked to any HubSpot record. The table
// is read once, on the first record that needs it.
type crmSyncRowAdopter struct {
	svc          *CRMSyncService
	cfg          *CRMSyncConfig
	identityProp string
	identityCols []string
	loaded       bool
	byIdentity   map[string]CRMSyncTableRow
}

func newCRMSyncRowAdopter(svc *CRMSyncService, cfg *CRMSyncConfig, crmToCols map[string][]string) *crmSyncRowAdopter {
	prop := crmSyncIdentityProperty(cfg.ObjectType)
	return &crmSyncRowAdopter{svc: svc, cfg: cfg, identityProp: prop, identityCols: crmToCols[prop]}
}

func crmSyncIdentityKey(v interface{}) string {
	return strings.ToLower(canonicalizeSyncValue(v))
}

// match returns the unlinked row to link obj to, or nil when obj needs a new row.
func (a *crmSyncRowAdopter) match(ctx context.Context, obj HubSpotObject) (*CRMSyncTableRow, error) {
	if a.identityProp == "" || len(a.identityCols) == 0 || a.svc.tableAdapter == nil {
		return nil, nil
	}
	key := crmSyncIdentityKey(obj.Properties[a.identityProp])
	if key == "" {
		return nil, nil
	}
	if !a.loaded {
		rows, err := a.svc.tableAdapter.LoadTableRows(ctx, a.cfg.TableID, mappedTableColumnIDs(a.cfg.FieldMappings))
		if err != nil {
			return nil, err
		}
		a.byIdentity = make(map[string]CRMSyncTableRow, len(rows))
		for _, row := range rows {
			for _, colID := range a.identityCols {
				rowKey := crmSyncIdentityKey(row.Values[colID])
				if rowKey == "" {
					continue
				}
				if _, taken := a.byIdentity[rowKey]; !taken {
					a.byIdentity[rowKey] = row
				}
				break
			}
		}
		a.loaded = true
	}
	row, ok := a.byIdentity[key]
	if !ok {
		return nil, nil
	}
	linked, err := a.svc.repo.GetRecordMapByRowID(ctx, a.cfg.ID, row.RowID)
	if err != nil {
		return nil, err
	}
	// Each row is offered once: after this it is linked, either already or by the caller.
	delete(a.byIdentity, key)
	if linked != nil {
		return nil, nil
	}
	return &row, nil
}

func mappedTableColumnIDs(fieldMappings map[string]string) []string {
	out := make([]string, 0, len(fieldMappings))
	for colID, crmProp := range fieldMappings {
		if strings.TrimSpace(colID) != "" && strings.TrimSpace(crmProp) != "" {
			out = append(out, strings.TrimSpace(colID))
		}
	}
	sort.Strings(out)
	return out
}

func reverseFieldMappings(fieldMappings map[string]string) map[string][]string {
	rev := make(map[string][]string, len(fieldMappings))
	for colID, crmProp := range fieldMappings {
		c := strings.TrimSpace(colID)
		p := strings.TrimSpace(crmProp)
		if c == "" || p == "" {
			continue
		}
		rev[p] = append(rev[p], c)
	}
	for p := range rev {
		sort.Strings(rev[p])
	}
	return rev
}

// HandleDeletion unlinks a record in crm_sync_record_map only — never auto-deletes in HubSpot or TexAu.
func (s *CRMSyncService) HandleDeletion(ctx context.Context, syncConfigID, externalRecordID string) error {
	return s.repo.UnlinkRecordMap(ctx, syncConfigID, externalRecordID)
}

// PushBatchToHubSpot pushes outbound records to HubSpot in chunks of <= 100 records with 429 backoff.
//   - contacts: POST /crm/v3/objects/contacts/batch/upsert with idProperty: "email"
//   - companies: search-then-batch-create/update by domain (never idProperty: "domain")
//   - deals: batch/create or batch/update by external_record_id
//
// For every synced record, last_synced_hash is computed strictly from HubSpot's normalized response properties.
func (s *CRMSyncService) PushBatchToHubSpot(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	records []CRMSyncRecord,
) (*HubSpotBatchPushResult, error) {
	if cfg == nil {
		return nil, fmt.Errorf("%w: sync config is required", ErrCRMSyncInvalidInput)
	}
	if strings.TrimSpace(accessToken) == "" {
		return nil, errors.New("hubspot access token is required")
	}

	result := &HubSpotBatchPushResult{
		Synced: make([]CRMSyncRecordMap, 0, len(records)),
	}
	if len(records) == 0 {
		return result, nil
	}

	mappedCRMFields := mappedCRMPropertyNames(cfg.FieldMappings)

	for start := 0; start < len(records); start += HubSpotMaxBatchSize {
		end := start + HubSpotMaxBatchSize
		if end > len(records) {
			end = len(records)
		}
		chunk := records[start:end]

		var (
			synced []CRMSyncRecordMap
			failed []CRMSyncRecordError
			err    error
		)
		switch cfg.ObjectType {
		case CRMSyncObjectContacts:
			synced, failed, err = s.pushContactsChunk(ctx, cfg, accessToken, chunk, mappedCRMFields)
		case CRMSyncObjectCompanies:
			synced, failed, err = s.pushCompaniesChunk(ctx, cfg, accessToken, chunk, mappedCRMFields)
		case CRMSyncObjectDeals:
			synced, failed, err = s.pushDealsChunk(ctx, cfg, accessToken, chunk, mappedCRMFields)
		default:
			return nil, fmt.Errorf("%w: unsupported object_type %q", ErrCRMSyncInvalidInput, cfg.ObjectType)
		}
		if err != nil {
			if !isHubSpotBatchRejection(err) || ctx.Err() != nil {
				return nil, err
			}
			// HubSpot rejects a whole batch for one invalid record. Report this batch as failed and
			// keep going, or the same bad row would block every later row on every run.
			result.Failed = append(result.Failed, failed...)
			result.Failed = append(result.Failed, CRMSyncRecordError{
				TableRowID: chunk[0].TableRowID,
				Error:      fmt.Sprintf("batch of %d rows starting at this row was rejected: %v", len(chunk), err),
			})
			continue
		}

		for i := range synced {
			if s.repo != nil && cfg.ID != "" {
				if err := s.repo.UpsertRecordMap(ctx, &synced[i]); err != nil {
					return nil, fmt.Errorf("failed to persist crm_sync_record_map: %w", err)
				}
			}
		}
		result.Synced = append(result.Synced, synced...)
		result.Failed = append(result.Failed, failed...)
	}

	return result, nil
}

type hubspotBatchResponse struct {
	Status  string          `json:"status"`
	Results []HubSpotObject `json:"results"`
}

func (s *CRMSyncService) pushContactsChunk(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	chunk []CRMSyncRecord,
	mappedCRMFields []string,
) ([]CRMSyncRecordMap, []CRMSyncRecordError, error) {
	type upsertInput struct {
		ID                 string                 `json:"id"`
		IDProperty         string                 `json:"idProperty"`
		Properties         map[string]interface{} `json:"properties"`
		ObjectWriteTraceID string                 `json:"objectWriteTraceId"`
	}

	inputs := make([]upsertInput, 0, len(chunk))
	byEmail := make(map[string]CRMSyncRecord, len(chunk))
	var failed []CRMSyncRecordError

	for _, rec := range chunk {
		email := strings.ToLower(strings.TrimSpace(canonicalizeSyncValue(rec.Properties["email"])))
		if email == "" {
			failed = append(failed, CRMSyncRecordError{
				TableRowID: rec.TableRowID,
				Error:      "contact record missing required email property",
			})
			continue
		}
		if _, dup := byEmail[email]; dup {
			// HubSpot rejects a batch that upserts the same email twice, failing the whole chunk.
			failed = append(failed, CRMSyncRecordError{
				TableRowID: rec.TableRowID,
				Error:      "skipped: duplicate email in batch (" + email + ")",
			})
			continue
		}
		byEmail[email] = rec
		inputs = append(inputs, upsertInput{
			ID:                 email,
			IDProperty:         "email",
			Properties:         rec.Properties,
			ObjectWriteTraceID: rec.TableRowID,
		})
	}
	if len(inputs) == 0 {
		return nil, failed, nil
	}

	var resp hubspotBatchResponse
	err := s.doHubSpotJSONRequest(ctx, http.MethodPost, "/crm/v3/objects/contacts/batch/upsert", accessToken, map[string]interface{}{
		"inputs": inputs,
	}, &resp)
	if err != nil {
		return nil, failed, err
	}

	byTrace := make(map[string]CRMSyncRecord, len(byEmail))
	for _, rec := range byEmail {
		byTrace[rec.TableRowID] = rec
	}
	now := s.nowFn().UTC()
	synced := make([]CRMSyncRecordMap, 0, len(resp.Results))
	for i, obj := range resp.Results {
		respEmail := strings.ToLower(strings.TrimSpace(canonicalizeSyncValue(obj.Properties["email"])))
		rec, ok := byEmail[respEmail]
		if !ok {
			rec, ok = byTrace[obj.ObjectWriteTraceID]
		}
		if !ok && i < len(inputs) {
			rec = byEmail[inputs[i].ID]
		}
		hashProps := extractMappedResponseProperties(obj.Properties, mappedCRMFields, rec.Properties)
		synced = append(synced, CRMSyncRecordMap{
			SyncConfigID:     cfg.ID,
			TableRowID:       rec.TableRowID,
			ExternalRecordID: obj.ID,
			LastSyncedHash:   ComputeSyncFieldHash(hashProps),
			LastSyncedFields: canonicalizeMappedFields(hashProps),
			LastSyncOrigin:   CRMSyncOriginOutbound,
			LastSyncedAt:     now,
		})
	}
	return synced, failed, nil
}

func (s *CRMSyncService) pushCompaniesChunk(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	chunk []CRMSyncRecord,
	mappedCRMFields []string,
) ([]CRMSyncRecordMap, []CRMSyncRecordError, error) {
	chunk, failed := dedupeChunk(chunk, func(rec CRMSyncRecord) string {
		if id := strings.TrimSpace(rec.ExternalRecordID); id != "" {
			return "id:" + id
		}
		if d := strings.ToLower(strings.TrimSpace(canonicalizeSyncValue(rec.Properties["domain"]))); d != "" {
			return "domain:" + d
		}
		return ""
	})

	// Step 1: Collect domains to search (Companies NEVER use idProperty: "domain").
	domainSet := make(map[string]struct{})
	var domains []string
	for _, rec := range chunk {
		if strings.TrimSpace(rec.ExternalRecordID) != "" {
			continue
		}
		d := strings.ToLower(strings.TrimSpace(canonicalizeSyncValue(rec.Properties["domain"])))
		if d != "" {
			if _, seen := domainSet[d]; !seen {
				domainSet[d] = struct{}{}
				domains = append(domains, d)
			}
		}
	}
	sort.Strings(domains)

	existingByDomain := make(map[string]string)
	if len(domains) > 0 {
		searchBody := map[string]interface{}{
			"filterGroups": []map[string]interface{}{
				{
					"filters": []map[string]interface{}{
						{
							"propertyName": "domain",
							"operator":     "IN",
							"values":       domains,
						},
					},
				},
			},
			"properties": []string{"domain"},
			"limit":      HubSpotMaxBatchSize,
		}
		var searchResp hubspotBatchResponse
		if err := s.doHubSpotJSONRequest(ctx, http.MethodPost, "/crm/v3/objects/companies/search", accessToken, searchBody, &searchResp); err != nil {
			return nil, nil, err
		}
		for _, obj := range searchResp.Results {
			d := strings.ToLower(strings.TrimSpace(canonicalizeSyncValue(obj.Properties["domain"])))
			if d != "" && obj.ID != "" {
				existingByDomain[d] = obj.ID
			}
		}
	}

	// Step 2: Partition into batch/update vs batch/create.
	var toUpdate []CRMSyncRecord
	var toCreate []CRMSyncRecord
	for _, rec := range chunk {
		if strings.TrimSpace(rec.ExternalRecordID) != "" {
			toUpdate = append(toUpdate, rec)
			continue
		}
		d := strings.ToLower(strings.TrimSpace(canonicalizeSyncValue(rec.Properties["domain"])))
		if existingID, ok := existingByDomain[d]; ok {
			rec.ExternalRecordID = existingID
			toUpdate = append(toUpdate, rec)
		} else {
			toCreate = append(toCreate, rec)
		}
	}

	now := s.nowFn().UTC()
	var synced []CRMSyncRecordMap

	if len(toUpdate) > 0 {
		updated, err := s.batchUpdateObjects(ctx, cfg, accessToken, CRMSyncObjectCompanies, toUpdate, mappedCRMFields, now)
		if err != nil {
			return nil, nil, err
		}
		synced = append(synced, updated...)
	}
	if len(toCreate) > 0 {
		created, err := s.batchCreateObjects(ctx, cfg, accessToken, CRMSyncObjectCompanies, toCreate, mappedCRMFields, now)
		if err != nil {
			return nil, nil, err
		}
		synced = append(synced, created...)
	}

	return synced, failed, nil
}

// dedupeChunk keeps the first record per key and reports later ones as skipped (an empty key never
// collides). HubSpot rejects the whole batch when two inputs target the same record.
func dedupeChunk(chunk []CRMSyncRecord, key func(CRMSyncRecord) string) ([]CRMSyncRecord, []CRMSyncRecordError) {
	seen := make(map[string]struct{}, len(chunk))
	out := make([]CRMSyncRecord, 0, len(chunk))
	var skipped []CRMSyncRecordError
	for _, rec := range chunk {
		k := key(rec)
		if k != "" {
			if _, dup := seen[k]; dup {
				skipped = append(skipped, CRMSyncRecordError{
					TableRowID: rec.TableRowID,
					Error:      "skipped: duplicate record in batch (" + k + ")",
				})
				continue
			}
			seen[k] = struct{}{}
		}
		out = append(out, rec)
	}
	return out, skipped
}

func (s *CRMSyncService) pushDealsChunk(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	chunk []CRMSyncRecord,
	mappedCRMFields []string,
) ([]CRMSyncRecordMap, []CRMSyncRecordError, error) {
	chunk, failed := dedupeChunk(chunk, func(rec CRMSyncRecord) string {
		if id := strings.TrimSpace(rec.ExternalRecordID); id != "" {
			return "id:" + id
		}
		return ""
	})
	var toUpdate []CRMSyncRecord
	var toCreate []CRMSyncRecord
	for _, rec := range chunk {
		if strings.TrimSpace(rec.ExternalRecordID) != "" {
			toUpdate = append(toUpdate, rec)
		} else {
			toCreate = append(toCreate, rec)
		}
	}

	now := s.nowFn().UTC()
	var synced []CRMSyncRecordMap

	if len(toUpdate) > 0 {
		updated, err := s.batchUpdateObjects(ctx, cfg, accessToken, CRMSyncObjectDeals, toUpdate, mappedCRMFields, now)
		if err != nil {
			return nil, nil, err
		}
		synced = append(synced, updated...)
	}
	if len(toCreate) > 0 {
		created, err := s.batchCreateObjects(ctx, cfg, accessToken, CRMSyncObjectDeals, toCreate, mappedCRMFields, now)
		if err != nil {
			return nil, nil, err
		}
		synced = append(synced, created...)
	}

	return synced, failed, nil
}

func (s *CRMSyncService) batchUpdateObjects(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	objectType string,
	records []CRMSyncRecord,
	mappedCRMFields []string,
	now time.Time,
) ([]CRMSyncRecordMap, error) {
	type updateInput struct {
		ID         string                 `json:"id"`
		Properties map[string]interface{} `json:"properties"`
	}
	inputs := make([]updateInput, 0, len(records))
	byID := make(map[string]CRMSyncRecord, len(records))
	for _, rec := range records {
		byID[rec.ExternalRecordID] = rec
		inputs = append(inputs, updateInput{
			ID:         rec.ExternalRecordID,
			Properties: rec.Properties,
		})
	}

	var resp hubspotBatchResponse
	path := fmt.Sprintf("/crm/v3/objects/%s/batch/update", objectType)
	if err := s.doHubSpotJSONRequest(ctx, http.MethodPost, path, accessToken, map[string]interface{}{
		"inputs": inputs,
	}, &resp); err != nil {
		return nil, err
	}

	synced := make([]CRMSyncRecordMap, 0, len(resp.Results))
	for i, obj := range resp.Results {
		rec, ok := byID[obj.ID]
		if !ok && i < len(records) {
			rec = records[i]
		}
		hashProps := extractMappedResponseProperties(obj.Properties, mappedCRMFields, rec.Properties)
		synced = append(synced, CRMSyncRecordMap{
			SyncConfigID:     cfg.ID,
			TableRowID:       rec.TableRowID,
			ExternalRecordID: obj.ID,
			LastSyncedHash:   ComputeSyncFieldHash(hashProps),
			LastSyncedFields: canonicalizeMappedFields(hashProps),
			LastSyncOrigin:   CRMSyncOriginOutbound,
			LastSyncedAt:     now,
		})
	}
	return synced, nil
}

func (s *CRMSyncService) batchCreateObjects(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	objectType string,
	records []CRMSyncRecord,
	mappedCRMFields []string,
	now time.Time,
) ([]CRMSyncRecordMap, error) {
	type createInput struct {
		Properties         map[string]interface{} `json:"properties"`
		ObjectWriteTraceID string                 `json:"objectWriteTraceId"`
	}
	inputs := make([]createInput, 0, len(records))
	byTrace := make(map[string]CRMSyncRecord, len(records))
	for _, rec := range records {
		byTrace[rec.TableRowID] = rec
		inputs = append(inputs, createInput{
			Properties:         rec.Properties,
			ObjectWriteTraceID: rec.TableRowID,
		})
	}

	var resp hubspotBatchResponse
	path := fmt.Sprintf("/crm/v3/objects/%s/batch/create", objectType)
	if err := s.doHubSpotJSONRequest(ctx, http.MethodPost, path, accessToken, map[string]interface{}{
		"inputs": inputs,
	}, &resp); err != nil {
		return nil, err
	}

	synced := make([]CRMSyncRecordMap, 0, len(resp.Results))
	for i, obj := range resp.Results {
		// Prefer the echoed trace id; fall back to position only if HubSpot did not echo it.
		rec, ok := byTrace[obj.ObjectWriteTraceID]
		if !ok && i < len(records) {
			rec = records[i]
		}
		hashProps := extractMappedResponseProperties(obj.Properties, mappedCRMFields, rec.Properties)
		synced = append(synced, CRMSyncRecordMap{
			SyncConfigID:     cfg.ID,
			TableRowID:       rec.TableRowID,
			ExternalRecordID: obj.ID,
			LastSyncedHash:   ComputeSyncFieldHash(hashProps),
			LastSyncedFields: canonicalizeMappedFields(hashProps),
			LastSyncOrigin:   CRMSyncOriginOutbound,
			LastSyncedAt:     now,
		})
	}
	return synced, nil
}

// PollHubSpotChanges queries HubSpot CRM Search API for records modified at or after cursor
// (hs_lastmodifieddate >= cursor) for OSS zero-webhook 15-minute polling sync.
// Echo updates whose mapped field hash matches crm_sync_record_map.last_synced_hash are skipped.
func (s *CRMSyncService) PollHubSpotChanges(
	ctx context.Context,
	cfg *CRMSyncConfig,
	accessToken string,
	cursor string,
) (*HubSpotPollResult, error) {
	if cfg == nil {
		return nil, fmt.Errorf("%w: sync config is required", ErrCRMSyncInvalidInput)
	}
	if strings.TrimSpace(accessToken) == "" {
		return nil, errors.New("hubspot access token is required")
	}

	mappedCRMFields := mappedCRMPropertyNames(cfg.FieldMappings)
	propsToFetch := append([]string(nil), mappedCRMFields...)
	modProp := hubSpotLastModifiedProperty(cfg.ObjectType)
	hasLastMod := false
	for _, p := range propsToFetch {
		if p == modProp {
			hasLastMod = true
			break
		}
	}
	if !hasLastMod {
		propsToFetch = append(propsToFetch, modProp)
	}

	effectiveCursor := strings.TrimSpace(cursor)
	if effectiveCursor == "" {
		effectiveCursor = "0"
	}

	type searchResponse struct {
		Results []HubSpotObject `json:"results"`
		Paging  *struct {
			Next *struct {
				After string `json:"after"`
			} `json:"next"`
		} `json:"paging"`
	}

	result := &HubSpotPollResult{
		Changes:    []HubSpotObject{},
		NextCursor: effectiveCursor,
	}

	after := ""
	windowStart := effectiveCursor
	windowFetched := 0
	seen := map[string]struct{}{}
	for {
		reqBody := map[string]interface{}{
			"filterGroups": []map[string]interface{}{
				{
					"filters": []map[string]interface{}{
						{
							"propertyName": modProp,
							"operator":     "GTE",
							"value":        windowStart,
						},
					},
				},
			},
			"sorts": []map[string]interface{}{
				{
					"propertyName": modProp,
					"direction":    "ASCENDING",
				},
			},
			"properties": propsToFetch,
			"limit":      HubSpotMaxBatchSize,
		}
		if after != "" {
			reqBody["after"] = after
		}

		var resp searchResponse
		path := fmt.Sprintf("/crm/v3/objects/%s/search", cfg.ObjectType)
		if err := s.doHubSpotJSONRequest(ctx, http.MethodPost, path, accessToken, reqBody, &resp); err != nil {
			// Return what was read so far: NextCursor only covers fully processed pages.
			return result, err
		}

		for _, obj := range resp.Results {
			if _, dup := seen[obj.ID]; dup {
				// Boundary record re-read after a window restart.
				continue
			}
			seen[obj.ID] = struct{}{}
			result.NextCursor = chooseNewerHubSpotCursor(result.NextCursor, canonicalizeSyncValue(obj.Properties[modProp]), obj.UpdatedAt)

			if s.repo != nil && cfg.ID != "" {
				existing, err := s.repo.GetRecordMapByExternalID(ctx, cfg.ID, obj.ID)
				if err != nil {
					return result, err
				}
				if existing != nil {
					incomingMapped := extractMappedResponseProperties(obj.Properties, mappedCRMFields, nil)
					if IsEchoUpdate(existing.LastSyncedHash, incomingMapped) {
						result.SkippedEchoes++
						continue
					}
				}
			}
			result.Changes = append(result.Changes, obj)
		}

		windowFetched += len(resp.Results)
		if resp.Paging == nil || resp.Paging.Next == nil || strings.TrimSpace(resp.Paging.Next.After) == "" {
			break
		}
		after = resp.Paging.Next.After

		// HubSpot Search refuses to page past 10,000 results. Restart the window from the last seen
		// modified date (sorted ascending) before hitting the cap; seen[] drops the boundary repeats.
		if windowFetched+HubSpotMaxBatchSize >= hubSpotSearchResultCap {
			if result.NextCursor == windowStart {
				return result, fmt.Errorf("hubspot search window at %s has more than %d records with the same modified date", windowStart, hubSpotSearchResultCap)
			}
			windowStart = result.NextCursor
			after = ""
			windowFetched = 0
		}
	}

	return result, nil
}

// hubSpotSearchResultCap is the maximum number of results the CRM Search API will page through.
const hubSpotSearchResultCap = 10000

// hubSpotLastModifiedProperty returns the "last modified" property name: contacts expose
// `lastmodifieddate`, companies and deals expose `hs_lastmodifieddate`.
func hubSpotLastModifiedProperty(objectType string) string {
	if objectType == CRMSyncObjectContacts {
		return "lastmodifieddate"
	}
	return "hs_lastmodifieddate"
}

func chooseNewerHubSpotCursor(current, modVal, updatedAt string) string {
	candidate := strings.TrimSpace(modVal)
	if candidate == "" {
		candidate = strings.TrimSpace(updatedAt)
	}
	if candidate == "" {
		return current
	}
	candTime, candOK := parseHubSpotCursorTime(candidate)
	curTime, curOK := parseHubSpotCursorTime(current)
	if candOK && curOK {
		if candTime.After(curTime) {
			return candidate
		}
		return current
	}
	if strings.TrimSpace(current) == "" || strings.TrimSpace(current) == "0" {
		return candidate
	}
	if candOK && !curOK {
		return candidate
	}
	if !candOK && !curOK && candidate > current {
		return candidate
	}
	return current
}

func parseHubSpotCursorTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.UnixMilli(ms).UTC(), true
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

func (s *CRMSyncService) acquireConfigLock(ctx context.Context, configID string) (func(), error) {
	unlock := s.lockSyncConfig(configID)
	locker, ok := s.repo.(crmSyncAdvisoryLocker)
	if !ok {
		return unlock, nil
	}
	sleep := s.sleepFn
	if sleep == nil {
		sleep = defaultContextSleep
	}
	wait := 10 * time.Millisecond
	const maxWait = 100 * time.Millisecond
	for {
		release, acquired, err := locker.TryLockSyncConfig(ctx, configID)
		if err != nil {
			unlock()
			return nil, fmt.Errorf("failed to acquire sync lock: %w", err)
		}
		if acquired {
			return func() {
				release()
				unlock()
			}, nil
		}
		if err := sleep(ctx, wait); err != nil {
			unlock()
			return nil, fmt.Errorf("failed waiting for sync lock: %w", err)
		}
		if wait < maxWait {
			wait *= 2
			if wait > maxWait {
				wait = maxWait
			}
		}
	}
}

// ProcessHubSpotWebhookEvents routes incoming HubSpot webhook events by portalId,
// skips echo updates matching last_synced_fields (per-property) without corrupting the
// multi-field baseline, ignores unmapped property changes, fails closed on empty
// subscriptionType, and unlinks deleted records without deleting rows.
func (s *CRMSyncService) ProcessHubSpotWebhookEvents(ctx context.Context, events []HubSpotWebhookEvent) (*HubSpotWebhookProcessResult, error) {
	res := &HubSpotWebhookProcessResult{}
	if len(events) == 0 {
		return res, nil
	}

	for _, ev := range events {
		subType := strings.ToLower(strings.TrimSpace(ev.SubscriptionType))
		if subType == "" {
			continue
		}

		portalID := strconv.FormatInt(ev.PortalID, 10)
		configs, err := s.repo.ListSyncConfigsByPortalID(ctx, CRMSyncProviderHubSpot, portalID)
		if err != nil {
			return nil, err
		}
		if len(configs) == 0 {
			res.UnmatchedPortals++
			continue
		}

		extID := strconv.FormatInt(ev.ObjectID, 10)
		isDeletion := strings.HasSuffix(subType, ".deletion")
		isPropertyChange := strings.HasSuffix(subType, ".propertychange")

		for _, cfg := range configs {
			if err := s.processHubSpotWebhookEventForConfig(ctx, cfg, ev, subType, extID, isDeletion, isPropertyChange, res); err != nil {
				return nil, err
			}
		}
	}

	return res, nil
}

func (s *CRMSyncService) processHubSpotWebhookEventForConfig(
	ctx context.Context,
	cfg *CRMSyncConfig,
	ev HubSpotWebhookEvent,
	subType string,
	extID string,
	isDeletion bool,
	isPropertyChange bool,
	res *HubSpotWebhookProcessResult,
) error {
	if !subscriptionMatchesObjectType(subType, cfg.ObjectType) {
		return nil
	}
	// Outbound-only configs never apply HubSpot changes to the table.
	if !crmSyncAllowsInbound(cfg.Direction) {
		return nil
	}

	propName := strings.TrimSpace(ev.PropertyName)
	if isPropertyChange {
		mappedSet := mappedCRMPropertySet(cfg.FieldMappings)
		if propName == "" || !mappedSet[propName] {
			return nil
		}
	}

	release, err := s.acquireConfigLock(ctx, cfg.ID)
	if err != nil {
		return err
	}
	defer release()

	if isDeletion {
		// Deletions unlink in crm_sync_record_map only — never auto-delete in TexAu or HubSpot.
		if err := s.HandleDeletion(ctx, cfg.ID, extID); err != nil {
			return err
		}
		res.Unlinked++
		return nil
	}

	existing, err := s.repo.GetRecordMapByExternalID(ctx, cfg.ID, extID)
	if err != nil {
		return err
	}

	if isPropertyChange {
		incomingVal := canonicalizeSyncValue(ev.PropertyValue)
		if existing == nil {
			// A single-property event cannot build a complete row. Unmapped records are
			// created only by the full-record poll (PollHubSpotChanges), never from a
			// partial webhook, so a webhook never makes a half-empty row.
			return nil
		}
		if len(existing.LastSyncedFields) > 0 {
			if prevVal, ok := existing.LastSyncedFields[propName]; ok && prevVal == incomingVal {
				res.SkippedEchoes++
				return nil
			}
		} else if IsEchoUpdate(existing.LastSyncedHash, map[string]interface{}{propName: incomingVal}) {
			res.SkippedEchoes++
			return nil
		}
		if crmSyncChecksConflicts(cfg) && s.tableAdapter != nil {
			var remoteUpdatedAt time.Time
			if ev.OccurredAt > 0 {
				remoteUpdatedAt = time.UnixMilli(ev.OccurredAt)
			}
			loses, conflictErr := s.webhookChangeLosesConflict(ctx, cfg, existing, propName, remoteUpdatedAt)
			if conflictErr != nil {
				return conflictErr
			}
			if loses {
				res.ConflictsSkipped++
				return nil
			}
		}

		rowID := existing.TableRowID
		if s.tableAdapter != nil {
			crmToCols := reverseFieldMappings(cfg.FieldMappings)
			colValues := make(map[string]interface{}, len(crmToCols[propName]))
			for _, colID := range crmToCols[propName] {
				colValues[colID] = incomingVal
			}
			if len(colValues) > 0 {
				writtenRowID, upsertErr := s.tableAdapter.UpsertRowCells(ctx, cfg.TableID, rowID, colValues)
				if upsertErr != nil {
					return upsertErr
				}
				rowID = writtenRowID
			}
		}

		merged := make(map[string]string, len(existing.LastSyncedFields)+1)
		for k, v := range existing.LastSyncedFields {
			merged[k] = v
		}
		merged[propName] = incomingVal
		existing.TableRowID = rowID
		existing.LastSyncedFields = merged
		existing.LastSyncedHash = computeSyncFieldHashFromStrings(merged)
		existing.LastSyncOrigin = CRMSyncOriginInbound
		existing.LastSyncedAt = s.nowFn().UTC()
		if err := s.repo.UpsertRecordMap(ctx, existing); err != nil {
			return err
		}

		if rowID != "" {
			_ = s.PublishTableRowsMutated(ctx, cfg.WorkspaceID, cfg.TableID, []string{rowID}, "crm_sync_webhook")
		}
	}

	res.Processed++
	return nil
}

// crmSyncAllowsInbound reports whether HubSpot -> TexAu changes may be applied for a direction.
// crmSyncChecksConflicts reports whether inbound changes must be checked against unsynced table
// edits. Only bidirectional configs push TexAu edits, and crm_wins always takes the HubSpot value.
func crmSyncChecksConflicts(cfg *CRMSyncConfig) bool {
	return cfg.Direction == CRMSyncDirectionBidirectional && cfg.ConflictPolicy != CRMSyncConflictCRMWins
}

// inboundLosesConflict reports whether an inbound HubSpot change must be dropped because the
// table row changed since the last sync and the conflict policy keeps the TexAu value.
func inboundLosesConflict(policy string, localChanged bool, localUpdatedAt, remoteUpdatedAt time.Time) bool {
	if !localChanged {
		return false
	}
	switch policy {
	case CRMSyncConflictTexAuWins:
		return true
	case CRMSyncConflictLastWriteWins:
		return !localUpdatedAt.IsZero() && !remoteUpdatedAt.IsZero() && localUpdatedAt.After(remoteUpdatedAt)
	}
	return false
}

// webhookChangeLosesConflict checks one property change against the mapped cells of its row.
func (s *CRMSyncService) webhookChangeLosesConflict(ctx context.Context, cfg *CRMSyncConfig, existing *CRMSyncRecordMap, propName string, remoteAt time.Time) (bool, error) {
	prev, known := existing.LastSyncedFields[propName]
	colIDs := reverseFieldMappings(cfg.FieldMappings)[propName]
	if !known || len(colIDs) == 0 {
		return false, nil
	}
	rows, err := s.tableAdapter.LoadTableRowsByID(ctx, cfg.TableID, []string{existing.TableRowID}, colIDs)
	if err != nil {
		return false, fmt.Errorf("failed to load row %s for conflict check: %w", existing.TableRowID, err)
	}
	if len(rows) == 0 {
		return false, nil
	}
	localChanged := false
	for _, colID := range colIDs {
		if canonicalizeSyncValue(rows[0].Values[colID]) != prev {
			localChanged = true
		}
	}
	return inboundLosesConflict(cfg.ConflictPolicy, localChanged, rows[0].UpdatedAt, remoteAt), nil
}

// rowCRMProperties maps a table row's non-empty mapped cells to HubSpot property names.
func rowCRMProperties(fieldMappings map[string]string, row CRMSyncTableRow) map[string]interface{} {
	props := make(map[string]interface{}, len(fieldMappings))
	for colID, crmProp := range fieldMappings {
		propName := strings.TrimSpace(crmProp)
		if propName == "" {
			continue
		}
		if val, ok := row.Values[colID]; ok && canonicalizeSyncValue(val) != "" {
			props[propName] = val
		}
	}
	return props
}

func crmSyncAllowsInbound(direction string) bool {
	return direction == CRMSyncDirectionInbound || direction == CRMSyncDirectionBidirectional
}

func subscriptionMatchesObjectType(subscriptionType, objectType string) bool {
	sub := strings.ToLower(strings.TrimSpace(subscriptionType))
	if sub == "" {
		return false
	}
	switch objectType {
	case CRMSyncObjectContacts:
		return strings.HasPrefix(sub, "contact.")
	case CRMSyncObjectCompanies:
		return strings.HasPrefix(sub, "company.")
	case CRMSyncObjectDeals:
		return strings.HasPrefix(sub, "deal.")
	default:
		return false
	}
}

func mappedCRMPropertySet(fieldMappings map[string]string) map[string]bool {
	set := make(map[string]bool, len(fieldMappings))
	for _, crmProp := range fieldMappings {
		if p := strings.TrimSpace(crmProp); p != "" {
			set[p] = true
		}
	}
	return set
}

func canonicalizeMappedFields(props map[string]interface{}) map[string]string {
	if len(props) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(props))
	for k, v := range props {
		out[k] = canonicalizeSyncValue(v)
	}
	return out
}

func computeSyncFieldHashFromStrings(fields map[string]string) string {
	asAny := make(map[string]interface{}, len(fields))
	for k, v := range fields {
		asAny[k] = v
	}
	return ComputeSyncFieldHash(asAny)
}

func mappedCRMPropertyNames(fieldMappings map[string]string) []string {
	if len(fieldMappings) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(fieldMappings))
	out := make([]string, 0, len(fieldMappings))
	for _, crmProp := range fieldMappings {
		p := strings.TrimSpace(crmProp)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// extractMappedResponseProperties filters HubSpot's normalized response properties to the mapped
// CRM fields so system metadata (hs_object_id, lastmodifieddate, createdate) does not perturb the hash.
func extractMappedResponseProperties(
	respProps map[string]interface{},
	mappedCRMFields []string,
	fallbackInputProps map[string]interface{},
) map[string]interface{} {
	out := make(map[string]interface{})
	if len(mappedCRMFields) > 0 {
		for _, field := range mappedCRMFields {
			if val, ok := respProps[field]; ok {
				out[field] = val
			} else {
				out[field] = ""
			}
		}
		return out
	}
	if len(fallbackInputProps) > 0 {
		for field := range fallbackInputProps {
			if val, ok := respProps[field]; ok {
				out[field] = val
			} else {
				out[field] = ""
			}
		}
		return out
	}
	for k, v := range respProps {
		out[k] = v
	}
	return out
}

func (s *CRMSyncService) doHubSpotJSONRequest(
	ctx context.Context,
	method string,
	path string,
	accessToken string,
	reqBody interface{},
	out interface{},
) error {
	var bodyBytes []byte
	if reqBody != nil {
		var err error
		bodyBytes, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("failed to marshal hubspot request body: %w", err)
		}
	}

	endpoint := s.baseURL + path
	for attempt := 0; attempt <= HubSpotMaxRetries; attempt++ {
		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
		if err != nil {
			return fmt.Errorf("failed to create hubspot request: %w", sanitizeHTTPError(err))
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("hubspot request failed: %w", sanitizeHTTPError(err))
		}

		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("failed to read hubspot response: %w", readErr)
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt == HubSpotMaxRetries {
				return fmt.Errorf("hubspot rate limit exceeded after %d retries", HubSpotMaxRetries)
			}
			delay := parseRetryAfter(resp.Header.Get("Retry-After"), attempt)
			if err := s.sleepFn(ctx, delay); err != nil {
				return err
			}
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return &hubSpotAPIError{Method: method, Path: path, StatusCode: resp.StatusCode, Body: truncateForError(respBytes, 500)}
		}

		if out != nil && len(respBytes) > 0 {
			if err := json.Unmarshal(respBytes, out); err != nil {
				return fmt.Errorf("failed to decode hubspot response: %w", err)
			}
		}
		return nil
	}

	return errors.New("hubspot request exhausted retries")
}

// hubSpotAPIError is a non-2xx HubSpot answer, so callers can tell a rejected request from an
// outage or an auth failure.
type hubSpotAPIError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *hubSpotAPIError) Error() string {
	return fmt.Sprintf("hubspot api %s %s returned status %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

// isHubSpotBatchRejection reports whether err means HubSpot refused the content of this one
// request (validation or conflict), as opposed to an error every other request would hit too.
func isHubSpotBatchRejection(err error) bool {
	var apiErr *hubSpotAPIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.StatusCode {
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		return true
	}
	return false
}

// truncateForError returns at most max bytes of a response body for inclusion in an error message.
func truncateForError(body []byte, max int) string {
	s := strings.TrimSpace(string(body))
	if len(s) > max {
		return s[:max] + "...(truncated)"
	}
	return s
}

func parseRetryAfter(header string, attempt int) time.Duration {
	h := strings.TrimSpace(header)
	if h != "" {
		if secs, err := strconv.Atoi(h); err == nil && secs >= 0 {
			d := time.Duration(secs) * time.Second
			if d > HubSpotMaxRetryAfter {
				return HubSpotMaxRetryAfter
			}
			return d
		}
		if t, err := http.ParseTime(h); err == nil {
			if d := time.Until(t); d > 0 {
				if d > HubSpotMaxRetryAfter {
					return HubSpotMaxRetryAfter
				}
				return d
			}
			return 0
		}
	}
	// Fallback exponential backoff: 1s, 2s, 4s, 8s, 16s
	backoff := time.Second << uint(attempt)
	if backoff > 30*time.Second {
		backoff = 30 * time.Second
	}
	return backoff
}

// ─── Service interface delegation ────────────────────────────────────────────

func (s *service) crmSync() *CRMSyncService {
	s.crmSyncOnce.Do(func() {
		if s.crmSyncSvc == nil {
			var db *gorm.DB
			if dbProvider, ok := s.repo.(interface{ DB() *gorm.DB }); ok {
				db = dbProvider.DB()
			}
			svc := NewCRMSyncServiceWithDB(db, HubSpotAPIBaseURL, s.integrationHTTPClient)
			if s.repo != nil && s.secretsManagerClient != nil {
				svc.SetCredentialResolver(&serviceCRMSyncCredentialResolver{
					repo:                 s.repo,
					secretsManagerClient: s.secretsManagerClient,
					refresher:            s,
				})
			}
			if pub, ok := s.eventProducer.(CRMSyncEventPublisher); ok {
				svc.SetEventPublisher(pub)
			}
			if s.repo != nil {
				svc.SetRowBudget(s.crmSyncRowBudget)
			}
			if s.eventProducer != nil {
				svc.SetTableNotifier(s.notifyCRMSyncRowsChanged)
			}
			s.crmSyncSvc = svc
		}
	})
	return s.crmSyncSvc
}

// crmSyncRowBudget reports how many rows inbound sync may still add to the table under the
// workspace plan, the same limit AddRowsToTable and CSV import enforce.
func (s *service) crmSyncRowBudget(ctx context.Context, workspaceID, tableID string) (int, int, error) {
	ent, err := s.getWorkspaceEntitlement(ctx, workspaceID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get workspace entitlement: %w", err)
	}
	if ent == nil {
		return 0, 0, errors.New("workspace entitlement not found")
	}
	count, err := s.repo.CountTableRows(ctx, tableID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to count table rows: %w", err)
	}
	remaining := ent.RowsPerTable - count
	if remaining < 0 {
		remaining = 0
	}
	return remaining, ent.RowsPerTable, nil
}

// crmSyncNotifyMaxRowIDs caps the row ids sent in one live-update event; clients reload the
// table on it, so the full list is not needed.
const crmSyncNotifyMaxRowIDs = 500

// notifyCRMSyncRowsChanged tells every client that has the table open to reload its rows. It
// sends row_added without embedded rows, which clients answer with a refetch (as after a CSV
// import). Best effort: the rows are already stored.
func (s *service) notifyCRMSyncRowsChanged(ctx context.Context, tableID string, rowIDs []string) {
	if s.eventProducer == nil || len(rowIDs) == 0 {
		return
	}
	if len(rowIDs) > crmSyncNotifyMaxRowIDs {
		rowIDs = rowIDs[:crmSyncNotifyMaxRowIDs]
	}
	if err := s.eventProducer.PublishTableData(ctx, &events.TableDataEventPayload{
		EventType: "row_added",
		TableID:   tableID,
		RowIDs:    rowIDs,
		Timestamp: time.Now(),
	}); err != nil && s.logger != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"table_id": tableID}).Warn("Failed to publish CRM sync table data event")
	}
}

func (s *service) verifyCRMSyncTableOwnership(ctx context.Context, workspaceID, tableID string, sentinel error) error {
	if s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", sentinel)
	}
	table, err := s.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil || table == nil || table.WorkspaceID != workspaceID {
		return fmt.Errorf("%w: table not found in workspace", sentinel)
	}
	return nil
}

func (s *service) resolveCRMSyncConnectionPortalID(ctx context.Context, workspaceID, connectionID string) (string, error) {
	connID := strings.TrimSpace(connectionID)
	if connID == "" {
		return "", fmt.Errorf("%w: connection_id is required", ErrCRMSyncInvalidInput)
	}
	if s.repo == nil {
		return "", fmt.Errorf("%w: repository unavailable", ErrCRMSyncInvalidInput)
	}
	conn, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, connID, workspaceID)
	if err != nil || conn == nil || conn.WorkspaceID == nil || *conn.WorkspaceID != workspaceID {
		return "", fmt.Errorf("%w: connection_id not found in workspace", ErrCRMSyncInvalidInput)
	}
	portalID := ""
	if conn.AuthConfig != nil {
		portalID = strings.TrimSpace(canonicalizeSyncValue(conn.AuthConfig["portal_id"]))
	}
	if portalID == "" {
		// Connections made before portal_id was stored, or whose lookup failed at connect time, have
		// none: ask HubSpot now so the user does not have to reconnect.
		portalID = s.lookupHubSpotPortalID(ctx, workspaceID, conn)
	}
	if portalID == "" {
		return "", fmt.Errorf("%w: connection is missing portal_id in auth_config", ErrCRMSyncInvalidInput)
	}
	return portalID, nil
}

// lookupHubSpotPortalID asks HubSpot which portal the connection's token belongs to. It returns ""
// when the connection is not a HubSpot one (its token must never be sent to HubSpot) or the lookup fails.
func (s *service) lookupHubSpotPortalID(ctx context.Context, workspaceID string, conn *models.WorkspaceApiKey) string {
	if conn == nil || conn.Package == nil || !strings.Contains(strings.ToLower(conn.Package.PackageKey), "hubspot") {
		return ""
	}
	resolver := s.crmSync().credResolver
	if resolver == nil {
		return ""
	}
	token, err := resolver.ResolveAccessToken(ctx, workspaceID, conn.ID)
	if err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Warn("Failed to resolve HubSpot token for portal_id lookup")
		}
		return ""
	}
	portalID, err := FetchHubSpotPortalIDWithClient(ctx, HubSpotAPIBaseURL, token, s.integrationHTTPClient)
	if err != nil {
		if s.logger != nil {
			s.logger.WithError(ctx, err).Warn("Failed to fetch HubSpot portal_id for CRM sync")
		}
		return ""
	}
	return strings.TrimSpace(portalID)
}

func (s *service) GetTableCRMSync(ctx context.Context, workspaceID, tableID string) (*CRMSyncConfig, error) {
	if err := s.verifyCRMSyncTableOwnership(ctx, workspaceID, tableID, ErrCRMSyncConfigNotFound); err != nil {
		return nil, err
	}
	return s.crmSync().GetSyncConfig(ctx, workspaceID, tableID)
}

func (s *service) verifyCRMSyncFieldMappingsOwnership(ctx context.Context, tableID string, fieldMappings map[string]string) error {
	if len(fieldMappings) == 0 {
		return fmt.Errorf("%w: field_mappings must contain at least one mapped field", ErrCRMSyncInvalidInput)
	}
	if s.repo == nil {
		return fmt.Errorf("%w: repository unavailable", ErrCRMSyncInvalidInput)
	}
	seen := make(map[string]struct{}, len(fieldMappings))
	colIDs := make([]string, 0, len(fieldMappings))
	for rawColID := range fieldMappings {
		trimmed := strings.TrimSpace(rawColID)
		if trimmed == "" || rawColID != trimmed {
			return fmt.Errorf("%w: field_mappings contains an invalid column ID %q", ErrCRMSyncInvalidInput, rawColID)
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			colIDs = append(colIDs, trimmed)
		}
	}
	sort.Strings(colIDs)

	cols, err := s.repo.GetColumnsByIDs(ctx, colIDs, tableID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "invalid input syntax for type uuid") {
			return fmt.Errorf("%w: field_mappings contains an invalid column UUID", ErrCRMSyncInvalidInput)
		}
		return fmt.Errorf("failed to validate field_mappings columns: %w", err)
	}
	valid := make(map[string]bool, len(cols))
	for _, col := range cols {
		if col.TableInstanceID == "" || col.TableInstanceID == tableID {
			valid[col.ID] = true
		}
	}
	for _, colID := range colIDs {
		if !valid[colID] {
			return fmt.Errorf("%w: column %q does not belong to table %q", ErrCRMSyncInvalidInput, colID, tableID)
		}
	}
	return nil
}

func (s *service) CreateTableCRMSync(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	if cfg == nil {
		return nil, fmt.Errorf("%w: config is nil", ErrCRMSyncInvalidInput)
	}
	if err := s.verifyCRMSyncTableOwnership(ctx, cfg.WorkspaceID, cfg.TableID, ErrCRMSyncInvalidInput); err != nil {
		return nil, err
	}
	if err := s.verifyCRMSyncFieldMappingsOwnership(ctx, cfg.TableID, cfg.FieldMappings); err != nil {
		return nil, err
	}
	portalID, err := s.resolveCRMSyncConnectionPortalID(ctx, cfg.WorkspaceID, cfg.ConnectionID)
	if err != nil {
		return nil, err
	}
	cp := cloneCRMSyncConfig(cfg)
	cp.PortalID = portalID
	return s.crmSync().CreateSyncConfig(ctx, cp)
}

func (s *service) UpdateTableCRMSync(ctx context.Context, cfg *CRMSyncConfig) (*CRMSyncConfig, error) {
	if cfg == nil {
		return nil, fmt.Errorf("%w: config is nil", ErrCRMSyncInvalidInput)
	}
	if err := s.verifyCRMSyncTableOwnership(ctx, cfg.WorkspaceID, cfg.TableID, ErrCRMSyncInvalidInput); err != nil {
		return nil, err
	}
	if err := s.verifyCRMSyncFieldMappingsOwnership(ctx, cfg.TableID, cfg.FieldMappings); err != nil {
		return nil, err
	}
	portalID, err := s.resolveCRMSyncConnectionPortalID(ctx, cfg.WorkspaceID, cfg.ConnectionID)
	if err != nil {
		return nil, err
	}
	cp := cloneCRMSyncConfig(cfg)
	cp.PortalID = portalID
	return s.crmSync().UpdateSyncConfig(ctx, cp)
}

func (s *service) DeleteTableCRMSync(ctx context.Context, workspaceID, tableID string) error {
	if err := s.verifyCRMSyncTableOwnership(ctx, workspaceID, tableID, ErrCRMSyncConfigNotFound); err != nil {
		return err
	}
	return s.crmSync().DeleteSyncConfig(ctx, workspaceID, tableID)
}

func (s *service) RunTableCRMSync(ctx context.Context, workspaceID, tableID string) (*CRMSyncRunResult, error) {
	if err := s.verifyCRMSyncTableOwnership(ctx, workspaceID, tableID, ErrCRMSyncConfigNotFound); err != nil {
		return nil, err
	}
	return s.crmSync().RunSync(ctx, workspaceID, tableID)
}

// RunCRMSyncPoll runs all active sync configs. Per-config failures are logged and do not stop the
// others; only a failure to list configs is returned. A config already running on another replica
// is skipped quietly.
func (s *service) RunCRMSyncPoll(ctx context.Context) error {
	results, errs := s.crmSync().RunPeriodicPollAll(ctx)
	for _, e := range errs {
		if errors.Is(e, ErrCRMSyncRunInProgress) {
			continue
		}
		logrus.WithError(e).Warn("crm sync poll: config run failed")
	}
	// A run that returns a result can still carry errors (failed poll, rejected rows); log them too.
	for _, res := range results {
		if res == nil || len(res.Errors) == 0 {
			continue
		}
		logrus.WithFields(logrus.Fields{
			"sync_config_id": res.SyncConfigID,
			"error_count":    len(res.Errors),
			"first_error":    res.Errors[0],
		}).Warn("crm sync poll: config run finished with errors")
	}
	logrus.WithFields(logrus.Fields{"runs": len(results), "errors": len(errs)}).Info("crm sync poll finished")
	return nil
}

func (s *service) ProcessHubSpotWebhook(ctx context.Context, method, uri string, body []byte, timestampHeader, signatureHeader string) (*HubSpotWebhookProcessResult, error) {
	secret := ""
	if s.config != nil {
		secret = s.config.HubSpotClientSecret
	}
	if err := VerifyHubSpotSignatureV3(secret, method, uri, body, timestampHeader, signatureHeader, time.Now()); err != nil {
		return nil, err
	}
	var events []HubSpotWebhookEvent
	if err := json.Unmarshal(body, &events); err != nil {
		return nil, fmt.Errorf("%w: invalid webhook payload: %v", ErrCRMSyncInvalidInput, err)
	}
	// HubSpot signatures are valid for 5 minutes, so a captured batch could be replayed inside that
	// window. Claim each event id once; claims are released if processing fails so HubSpot's retry works.
	var claimed []string
	if s.redisClient != nil {
		fresh := events[:0:0]
		for _, ev := range events {
			if ev.EventID == 0 {
				fresh = append(fresh, ev)
				continue
			}
			key := fmt.Sprintf("backend:hubspot:event:%d:%d", ev.PortalID, ev.EventID)
			ok, err := s.redisClient.SetNX(ctx, key, "1", 2*HubSpotSignatureMaxAge)
			if err == nil && !ok {
				continue // replay or duplicate delivery
			}
			if err == nil {
				claimed = append(claimed, key)
			}
			fresh = append(fresh, ev)
		}
		events = fresh
	}
	res, err := s.crmSync().ProcessHubSpotWebhookEvents(ctx, events)
	if err != nil {
		for _, key := range claimed {
			_ = s.redisClient.Del(ctx, key)
		}
		return nil, err
	}
	return res, nil
}
