package datasource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	wfredis "github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
	"gorm.io/gorm"
)

var dsReplayShardNames = []string{
	"richapi-core",
	"richapi-social-web-aiark",
	"crm-native",
	"sequencers",
	"ops-collab-utility",
	"composio-ai-waterfalls",
}

type dsCatalogSnapshot struct {
	Packages []dsSnapshotPackage `json:"packages"`
	Actions  []dsSnapshotAction  `json:"actions"`
}

type dsSnapshotPackage struct {
	ID              string         `json:"id"`
	PackageKey      string         `json:"packageKey"`
	AuthConfig      map[string]any `json:"authConfig"`
	TestConfig      map[string]any `json:"testConfig"`
	IsActive        bool           `json:"isActive"`
	IsSystemPackage bool           `json:"isSystemPackage"`
}

type dsSnapshotAction struct {
	ID                     string           `json:"id"`
	ActionKey              string           `json:"actionKey"`
	PackageID              string           `json:"packageId"`
	PackageKey             string           `json:"packageKey"`
	Type                   string           `json:"type"`
	Categories             []string         `json:"categories"`
	IsActive               bool             `json:"isActive"`
	IsPublic               bool             `json:"isPublic"`
	IsAsync                bool             `json:"isAsync"`
	OutputsMultipleResults bool             `json:"outputsMultipleResults"`
	ActionConfig           map[string]any   `json:"actionConfig"`
	InputParameterSchema   []map[string]any `json:"inputParameterSchema"`
	OutputParameterSchema  []map[string]any `json:"outputParameterSchema"`
	PollingConfig          any              `json:"pollingConfig"`
	PricingConfig          map[string]any   `json:"pricingConfig"`
}

type dsShardDoc struct {
	Packages map[string]dsPackageFixture `json:"packages"`
	Actions  map[string]dsActionFixture  `json:"actions"`
}

type dsPackageFixture struct {
	TestAuthHeaders map[string]string `json:"testAuthHeaders"`
	TestAuthQuery   map[string]string `json:"testAuthQuery"`
}

type dsActionFixture struct {
	ExpectedPagination     *entities.PaginationConfig `json:"expectedPagination"`
	PackageKey             string                     `json:"packageKey"`
	ValidInputs            map[string]any             `json:"validInputs"`
	NotFoundInputs         map[string]any             `json:"notFoundInputs"`
	ExpectedRequest        dsExpectedReq              `json:"expectedRequest"`
	MockHitResponse        dsMockResponse             `json:"mockHitResponse"`
	MockMissResponse       dsMockResponse             `json:"mockMissResponse"`
	ExpectedNonNullOutputs []string                   `json:"expectedNonNullOutputs"`
}

type dsExpectedReq struct {
	Method      string `json:"method"`
	Host        string `json:"host"`
	PathPattern string `json:"pathPattern"`
	SamplePath  string `json:"samplePath"`
}

type dsMockResponse struct {
	Status int `json:"status"`
	Body   any `json:"body"`
}

type dsReplayBundle struct {
	Packages       map[string]*entities.ActionPackage
	Actions        []dsSnapshotAction
	ActionsByKey   map[string]dsSnapshotAction
	RegistriesByID map[string]*entities.ActionRegistry
	PkgFixtures    map[string]dsPackageFixture
	ActFixtures    map[string]dsActionFixture
}

var (
	dsReplayOnce sync.Once
	dsReplayData *dsReplayBundle
	dsReplayErr  error
)

func findDSRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "db", "seeds")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "services", "workflow", "go.mod")); err == nil {
				if _, fixErr := os.Stat(filepath.Join(dir, "scripts", "qa", "fixtures")); fixErr != nil {
					if os.Getenv("QA_REQUIRE_FIXTURES") == "1" {
						t.Fatalf("QA_REQUIRE_FIXTURES=1 but scripts/qa/fixtures is missing at %s", dir)
					}
					if os.IsNotExist(fixErr) {
						t.Skip("scripts/qa/fixtures not present (exported OSS tree); skipping private fixture replay")
					}
					t.Fatalf("stat scripts/qa/fixtures at %s: %v", dir, fixErr)
				}
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root above working directory")
		}
		dir = parent
	}
}

func loadDSReplayBundle(t *testing.T) *dsReplayBundle {
	t.Helper()
	repoRoot := findDSRepoRoot(t)

	dsReplayOnce.Do(func() {
		tmpDir, err := os.MkdirTemp("", "ds-catalog-snap-*")
		if err != nil {
			dsReplayErr = err
			return
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()

		snapPath := filepath.Join(tmpDir, "effective_catalog.json")
		cmd := exec.Command("go", "-C", filepath.Join(repoRoot, "services", "backend"), "test", "-count=1", "-run", "^TestActionCatalog_ExportEffectiveSnapshot$", "./data/")
		cmd.Env = append(os.Environ(), "EXPORT_EFFECTIVE_CATALOG_JSON="+snapPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			dsReplayErr = fmt.Errorf("export effective catalog failed: %w\n%s", err, string(out))
			return
		}

		rawSnap, err := os.ReadFile(snapPath)
		if err != nil {
			dsReplayErr = fmt.Errorf("read snapshot: %w", err)
			return
		}

		var snap dsCatalogSnapshot
		if err := json.Unmarshal(rawSnap, &snap); err != nil {
			dsReplayErr = fmt.Errorf("parse snapshot: %w", err)
			return
		}

		bundle := &dsReplayBundle{
			Packages:       make(map[string]*entities.ActionPackage, len(snap.Packages)),
			Actions:        snap.Actions,
			ActionsByKey:   make(map[string]dsSnapshotAction, len(snap.Actions)),
			RegistriesByID: make(map[string]*entities.ActionRegistry, len(snap.Actions)),
			PkgFixtures:    make(map[string]dsPackageFixture),
			ActFixtures:    make(map[string]dsActionFixture),
		}

		for _, pkg := range snap.Packages {
			authRaw, _ := json.Marshal(pkg.AuthConfig)
			testRaw, _ := json.Marshal(pkg.TestConfig)
			entPkg := &entities.ActionPackage{
				ID:              pkg.ID,
				PackageKey:      pkg.PackageKey,
				AuthConfig:      string(authRaw),
				TestConfig:      string(testRaw),
				IsActive:        pkg.IsActive,
				IsSystemPackage: pkg.IsSystemPackage,
			}
			if pkg.AuthConfig == nil {
				entPkg.AuthConfig = ""
			}
			if pkg.TestConfig == nil {
				entPkg.TestConfig = ""
			}
			bundle.Packages[pkg.ID] = entPkg
		}

		for _, act := range snap.Actions {
			bundle.ActionsByKey[act.ActionKey] = act
			acBytes, _ := json.Marshal(act.ActionConfig)
			acStr := string(acBytes)
			var acPtr *string
			if act.ActionConfig != nil {
				acPtr = &acStr
			}
			inBytes, _ := json.Marshal(act.InputParameterSchema)
			outBytes, _ := json.Marshal(act.OutputParameterSchema)
			priceBytes, _ := json.Marshal(act.PricingConfig)

			bundle.RegistriesByID[act.ID] = &entities.ActionRegistry{
				ID:                    act.ID,
				ActionKey:             act.ActionKey,
				ActionName:            act.ActionKey,
				PackageID:             act.PackageID,
				Type:                  act.Type,
				IsActive:              act.IsActive,
				IsPublic:              act.IsPublic,
				IsAsync:               act.IsAsync,
				ActionConfig:          acPtr,
				InputParameterSchema:  string(inBytes),
				OutputParameterSchema: string(outBytes),
				PricingConfig:         string(priceBytes),
			}
		}

		for _, shard := range dsReplayShardNames {
			path := filepath.Join(repoRoot, "scripts", "qa", "fixtures", shard+".json")
			raw, err := os.ReadFile(path)
			if err != nil {
				dsReplayErr = fmt.Errorf("read fixture shard %s: %w", shard, err)
				return
			}
			var doc dsShardDoc
			if err := json.Unmarshal(raw, &doc); err != nil {
				dsReplayErr = fmt.Errorf("parse fixture shard %s: %w", shard, err)
				return
			}
			for k, v := range doc.Packages {
				bundle.PkgFixtures[k] = v
			}
			for k, v := range doc.Actions {
				bundle.ActFixtures[k] = v
			}
		}

		dsReplayData = bundle
	})

	require.NoError(t, dsReplayErr)
	require.NotNil(t, dsReplayData)
	require.Len(t, dsReplayData.Packages, 21)
	require.Len(t, dsReplayData.Actions, 204)
	return dsReplayData
}

type dsReplayDataManager struct {
	data.Manager
	mu         sync.Mutex
	apiKeys    map[string]*entities.OrganizationApiKey
	savedCells []entities.CellData
	offsets    map[string]string
}

func (m *dsReplayDataManager) GetOrganizationApiKeyByID(_ context.Context, id string) (*entities.OrganizationApiKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if k, ok := m.apiKeys[id]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("api key %q not found", id)
}

func (m *dsReplayDataManager) BulkUpsertCells(_ context.Context, cells []entities.CellData) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.savedCells = append(m.savedCells, cells...)
	return nil
}

func (m *dsReplayDataManager) CheckCrossTableTarget(context.Context, string, string, string) error {
	return nil
}

func (m *dsReplayDataManager) GetCell(context.Context, string, string) (*entities.CellData, error) {
	return nil, errors.New("not found")
}

func (m *dsReplayDataManager) GetVerifiedRichAPIWorkspaceKeyID(context.Context, string) (string, error) {
	return "", gorm.ErrRecordNotFound
}

func (m *dsReplayDataManager) GetActiveRichAPIWorkspaceKey(ctx context.Context, workspaceID string) (*entities.OrganizationApiKey, error) {
	return nil, gorm.ErrRecordNotFound
}

func (m *dsReplayDataManager) GetVerifiedWorkspaceAPIKeyByPackageKey(context.Context, string, string) (*entities.OrganizationApiKey, error) {
	return nil, gorm.ErrRecordNotFound
}

func (m *dsReplayDataManager) UpdateDatasourceOffset(_ context.Context, columnID, expected, next string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	config := map[string]any{}
	if raw := m.offsets[columnID]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &config); err != nil {
			return false, err
		}
	}
	stored, _ := config["current_offset"].(string)
	if stored != expected {
		return false, nil
	}
	config["current_offset"] = next
	encoded, err := json.Marshal(config)
	if err != nil {
		return false, err
	}
	if m.offsets == nil {
		m.offsets = make(map[string]string)
	}
	m.offsets[columnID] = string(encoded)
	return true, nil
}

func (m *dsReplayDataManager) resetSavedCells() []entities.CellData {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.savedCells
	m.savedCells = nil
	return out
}

type dsReplayCacheManager struct {
	wfredis.CacheManager
	packages   map[string]*entities.ActionPackage
	registries map[string]*entities.ActionRegistry
}

func (c *dsReplayCacheManager) GetActionRegistry(_ context.Context, actionID string) (*entities.ActionRegistry, error) {
	if r, ok := c.registries[actionID]; ok {
		return r, nil
	}
	return nil, fmt.Errorf("action registry %q not found", actionID)
}

func (c *dsReplayCacheManager) GetActionPackage(_ context.Context, packageID string) (*entities.ActionPackage, error) {
	if p, ok := c.packages[packageID]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("action package %q not found", packageID)
}

type dsReplayRedisClient struct {
	messages []map[string]any
	store    map[string]string
}

func (s *dsReplayRedisClient) Get(_ context.Context, key string, dest *string) error {
	if s.store != nil {
		if val, ok := s.store[key]; ok {
			*dest = val
		}
	}
	return nil
}
func (s *dsReplayRedisClient) Set(_ context.Context, key, val string, _ time.Duration) error {
	if s.store == nil {
		s.store = make(map[string]string)
	}
	s.store[key] = val
	return nil
}
func (s *dsReplayRedisClient) Del(_ context.Context, key string) error {
	delete(s.store, key)
	return nil
}
func (s *dsReplayRedisClient) XAdd(_ context.Context, _ string, values map[string]interface{}) (string, error) {
	cp := make(map[string]any, len(values))
	for k, v := range values {
		cp[k] = v
	}
	s.messages = append(s.messages, cp)
	return "1-0", nil
}
func (s *dsReplayRedisClient) Eval(context.Context, string, []string, ...interface{}) (interface{}, error) {
	return nil, nil
}
func (s *dsReplayRedisClient) Subscribe(context.Context, ...string) *redis.PubSub {
	return &redis.PubSub{}
}
func (s *dsReplayRedisClient) Publish(context.Context, string, string) error { return nil }
func (s *dsReplayRedisClient) RawClient() *redis.Client                      { return nil }

type dsReplaySecretsManager struct {
	mu      sync.Mutex
	secrets map[string]string
}

func (s *dsReplaySecretsManager) Get(_ context.Context, _, keyName string) (interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.secrets[keyName]
	if !ok {
		return nil, fmt.Errorf("secret %q not found", keyName)
	}
	return v, nil
}
func (s *dsReplaySecretsManager) Update(_ context.Context, _, keyName string, value interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if str, ok := value.(string); ok {
		s.secrets[keyName] = str
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	s.secrets[keyName] = string(b)
	return nil
}
func (s *dsReplaySecretsManager) DeleteKey(context.Context, string, string) error { return nil }
func (s *dsReplaySecretsManager) DeleteWorkspaceKeys(context.Context, string, string) error {
	return nil
}
func (s *dsReplaySecretsManager) DeleteSecret(context.Context, string, int64) error { return nil }
func (s *dsReplaySecretsManager) List(context.Context, ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

type dsReplayRateLimiter struct{}

func (dsReplayRateLimiter) WaitForPermission(context.Context, ratelimit.RateLimitConfig) error {
	return nil
}
func (dsReplayRateLimiter) TryAcquire(context.Context, ratelimit.RateLimitConfig) (*ratelimit.AcquireDecision, error) {
	return &ratelimit.AcquireDecision{Allowed: true, Reason: "ok"}, nil
}
func (dsReplayRateLimiter) RecordExternalRateLimit(string, time.Duration) {}
func (dsReplayRateLimiter) ScopeCredential(_ context.Context, id string) string {
	return id
}

type dsRecordedHTTP struct {
	Method  string
	Host    string
	Path    string
	RawURL  string
	Headers http.Header
	Body    string
}

type dsRouter struct {
	mu          sync.Mutex
	handler     func(req *http.Request, body string) (*http.Response, error)
	requests    []dsRecordedHTTP
	oauthBearer string
}

func (r *dsRouter) setFixedResponse(pf dsPackageFixture, resp dsMockResponse) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = nil
	r.oauthBearer = pf.TestAuthHeaders["authorization"]
	r.handler = func(req *http.Request, _ string) (*http.Response, error) {
		b, err := json.Marshal(resp.Body)
		if err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: resp.Status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(b)),
			Request:    req,
		}, nil
	}
}

func (r *dsRouter) setDynamicHandler(pf dsPackageFixture, fn func(req *http.Request, body string) (*http.Response, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = nil
	r.oauthBearer = pf.TestAuthHeaders["authorization"]
	r.handler = fn
}

func (r *dsRouter) lastRequests() []dsRecordedHTTP {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]dsRecordedHTTP, len(r.requests))
	copy(out, r.requests)
	return out
}

func (r *dsRouter) roundTrip(req *http.Request) (*http.Response, error) {
	var bodyBytes []byte
	if req.Body != nil {
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
	}
	bodyStr := string(bodyBytes)

	r.mu.Lock()
	r.requests = append(r.requests, dsRecordedHTTP{
		Method:  req.Method,
		Host:    req.URL.Host,
		Path:    req.URL.EscapedPath(),
		RawURL:  req.URL.String(),
		Headers: req.Header.Clone(),
		Body:    bodyStr,
	})
	fn := r.handler
	r.mu.Unlock()

	if fn == nil {
		return nil, errors.New("dsRouter has no active handler")
	}
	return fn(req, bodyStr)
}

func (r *dsRouter) handleOAuthToken(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	bearer := r.oauthBearer
	r.mu.Unlock()

	token := "mock-oauth-token"
	if fields := strings.Fields(bearer); len(fields) == 2 {
		token = fields[1]
	}
	payload, _ := json.Marshal(map[string]any{
		"access_token":  token,
		"refresh_token": "mock-rotated-refresh-token",
		"expires_in":    3600,
	})
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(payload)),
		Request:    req,
	}, nil
}

type dsReplayHarness struct {
	bundle      *dsReplayBundle
	engine      *Engine
	router      *dsRouter
	dataManager *dsReplayDataManager
	redisClient *dsReplayRedisClient
	workspaceID string
}

func newDSReplayHarness(t *testing.T) *dsReplayHarness {
	t.Helper()
	bundle := loadDSReplayBundle(t)
	wsID := "ws-ds-replay"

	dm := &dsReplayDataManager{apiKeys: make(map[string]*entities.OrganizationApiKey)}
	sm := &dsReplaySecretsManager{secrets: make(map[string]string)}

	for _, pkg := range bundle.Packages {
		acctID := "acct-" + pkg.PackageKey
		secretRef := "sec-" + pkg.PackageKey
		pf := bundle.PkgFixtures[pkg.PackageKey]
		authType, _ := dsParseAuthType(pkg.AuthConfig)

		switch authType {
		case "oauth2":
			var metaPtr *string
			if pkg.PackageKey == "GoHighLeve1Package" {
				meta := `{"location_id":"loc_mock_123"}`
				metaPtr = &meta
			}
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:                      acctID,
				IsActive:                true,
				PackageID:               pkg.ID,
				OrganizationID:          "org-ds",
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
				AuthConfig:              metaPtr,
			}
			credBytes, _ := json.Marshal(map[string]any{
				"client_id":     "mock-client-id-" + pkg.PackageKey,
				"client_secret": "mock-client-secret-" + pkg.PackageKey,
				"refresh_token": "mock-refresh-token-" + pkg.PackageKey,
			})
			sm.secrets[secretRef] = string(credBytes)
		case "bearer_token":
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:                      acctID,
				IsActive:                true,
				PackageID:               pkg.ID,
				OrganizationID:          "org-ds",
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
			}
			token := strings.TrimPrefix(pf.TestAuthHeaders["authorization"], "Bearer ")
			if token == "" {
				token = "mock-bearer-" + pkg.PackageKey
			}
			credBytes, _ := json.Marshal(map[string]any{"api_key": token})
			sm.secrets[secretRef] = string(credBytes)
		case "api_key":
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:                      acctID,
				IsActive:                true,
				PackageID:               pkg.ID,
				OrganizationID:          "org-ds",
				WorkspaceID:             &wsID,
				ExternalSecretReference: &secretRef,
			}
			token := dsFirstFixtureAPIKeyValue(pkg.AuthConfig, pf, pkg.PackageKey)
			credBytes, _ := json.Marshal(map[string]any{"api_key": token})
			sm.secrets[secretRef] = string(credBytes)
		}
	}

	rc := &dsReplayRedisClient{}
	cm := &dsReplayCacheManager{packages: bundle.Packages, registries: bundle.RegistriesByID}
	router := &dsRouter{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	extClient := &http.Client{Transport: roundTripFunc(router.roundTrip)}
	oauthClient := &http.Client{Transport: roundTripFunc(router.handleOAuthToken)}

	authHelper := utils.NewAuthHelper(logger, oauthClient)
	credHelper := engines.NewCredentialsHelper(dm, sm, logger, nil)
	authHelper.SetCredentialsUpdater(credHelper)

	eng := &Engine{
		dataManager:          dm,
		cacheManager:         cm,
		redisClient:          rc,
		secretsManagerClient: sm,
		logger:               logger,
		credentialsHelper:    credHelper,
		authHelper:           authHelper,
		httpHelper:           utils.NewHTTPHelper(logger, authHelper),
		pollingHelper:        engines.NewPollingHelper(logger, extClient, authHelper),
		httpClient:           extClient,
		rateLimiter:          dsReplayRateLimiter{},
	}

	return &dsReplayHarness{
		bundle:      bundle,
		engine:      eng,
		router:      router,
		dataManager: dm,
		redisClient: rc,
		workspaceID: wsID,
	}
}

func dsParseAuthType(raw string) (string, map[string]any) {
	if raw == "" {
		return "none", nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return "none", nil
	}
	t, _ := m["type"].(string)
	return t, m
}

func dsFirstFixtureAPIKeyValue(authRaw string, pf dsPackageFixture, pkgKey string) string {
	var ac map[string]any
	_ = json.Unmarshal([]byte(authRaw), &ac)
	if fields, ok := ac["fields"].([]any); ok && len(fields) > 0 {
		if fld, ok := fields[0].(map[string]any); ok {
			name, _ := fld["name"].(string)
			placement, _ := fld["placement"].(string)
			if placement == "header" {
				for hk, hv := range pf.TestAuthHeaders {
					if strings.EqualFold(hk, name) {
						return hv
					}
				}
			}
			if placement == "query" {
				if qv, ok := pf.TestAuthQuery[name]; ok && qv != "" {
					return qv
				}
			}
		}
	}
	for _, v := range pf.TestAuthHeaders {
		if v != "" {
			return v
		}
	}
	for _, v := range pf.TestAuthQuery {
		if v != "" {
			return v
		}
	}
	return "mock-key-" + pkgKey
}

func dsFormatDirectValue(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case bool:
		return strconv.FormatBool(val)
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func (h *dsReplayHarness) buildExecRequest(
	t *testing.T,
	act dsSnapshotAction,
	inputs map[string]any,
	outputMapping map[string]string,
	cursor string,
	pageSizeOverride int,
) *utils.ExecutionRequest {
	t.Helper()
	reg := h.bundle.RegistriesByID[act.ID]
	pagCfg, err := entities.ParsePaginationConfig(reg.ActionConfig)
	require.NoError(t, err)

	pageSize := pageSizeOverride
	if pageSize <= 0 && pagCfg != nil && pagCfg.PageSize > 0 {
		pageSize = pagCfg.PageSize
	}
	if pageSize <= 0 {
		pageSize = 25
	}

	inputMapping := make(entities.FlexibleStringMap, len(inputs))
	for k, v := range inputs {
		inputMapping[k] = dsFormatDirectValue(v)
	}

	return &utils.ExecutionRequest{
		JobID:          "job-ds-" + act.ActionKey,
		RowId:          "row-ds-0",
		RowIndex:       0,
		TotalRows:      1,
		IsColumnLevel:  true,
		OrganizationID: "org-ds",
		WorkspaceID:    h.workspaceID,
		UserID:         "user-ds",
		TableID:        "table-ds",
		LRUCacheManager: lru.NewCacheManager(h.engine.logger, &entities.Config{
			LRUCacheJobCapacity: 100,
			LRUCacheRowCapacity: 100,
		}),
		DataManager:      h.dataManager,
		CurrentCursor:    cursor,
		PageSize:         pageSize,
		PaginationConfig: pagCfg,
		Node: &entities.Node{
			ID:   "col-" + act.ActionKey,
			Type: "datasource",
			ColumnConfig: &entities.ColumnConfig{
				ActionID:      act.ID,
				AccountID:     "acct-" + act.PackageKey,
				InputMapping:  inputMapping,
				OutputMapping: entities.FlexibleStringMap(outputMapping),
			},
		},
	}
}

var (
	dsBraceRe       = regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)
	dsDoubleBraceRe = regexp.MustCompile(`\{\{[^}]*\}\}`)
)

func dsAssertJSONStringsNoDoubleBraces(t *testing.T, actionKey string, node any) {
	t.Helper()
	switch v := node.(type) {
	case string:
		assert.NotContains(t, v, "{{", "%s body string contains '{{': %q", actionKey, v)
		assert.NotContains(t, v, "}}", "%s body string contains '}}': %q", actionKey, v)
	case []any:
		for _, item := range v {
			dsAssertJSONStringsNoDoubleBraces(t, actionKey, item)
		}
	case map[string]any:
		for _, item := range v {
			dsAssertJSONStringsNoDoubleBraces(t, actionKey, item)
		}
	}
}

func assertDSOutboundContract(
	t *testing.T,
	act dsSnapshotAction,
	pkg *entities.ActionPackage,
	pf dsPackageFixture,
	fix dsActionFixture,
	rec dsRecordedHTTP,
) {
	t.Helper()
	lowerURL := strings.ToLower(rec.RawURL)
	assert.NotContains(t, rec.RawURL, "{{", "%s URL contains '{{': %s", act.ActionKey, rec.RawURL)
	assert.NotContains(t, rec.RawURL, "}}", "%s URL contains '}}': %s", act.ActionKey, rec.RawURL)
	assert.False(t, dsDoubleBraceRe.MatchString(rec.RawURL), "%s URL contains unresolved '{{...}}': %s", act.ActionKey, rec.RawURL)
	assert.NotContains(t, lowerURL, "%7b%7b", "%s URL contains encoded '{{': %s", act.ActionKey, rec.RawURL)
	assert.NotContains(t, lowerURL, "%7d%7d", "%s URL contains encoded '}}': %s", act.ActionKey, rec.RawURL)
	assert.NotContains(t, rec.Body, "{{", "%s body contains '{{': %s", act.ActionKey, rec.Body)
	assert.False(t, dsDoubleBraceRe.MatchString(rec.Body), "%s body contains unresolved '{{...}}': %s", act.ActionKey, rec.Body)
	if strings.TrimSpace(rec.Body) != "" {
		var decoded any
		if err := json.Unmarshal([]byte(rec.Body), &decoded); err == nil {
			dsAssertJSONStringsNoDoubleBraces(t, act.ActionKey, decoded)
		} else {
			assert.NotContains(t, rec.Body, "}}", "%s non-JSON body contains '}}': %s", act.ActionKey, rec.Body)
		}
	}
	for _, uninjected := range []string{"{api_key}", "{access_token}", "{Authorization}"} {
		assert.NotContains(t, rec.RawURL, uninjected, "%s URL contains uninjected %s", act.ActionKey, uninjected)
		assert.NotContains(t, rec.Body, uninjected, "%s body contains uninjected %s", act.ActionKey, uninjected)
	}
	for k, vals := range rec.Headers {
		for _, v := range vals {
			assert.NotContains(t, v, "{{", "%s header %s contains '{{': %q", act.ActionKey, k, v)
			assert.NotContains(t, v, "}}", "%s header %s contains '}}': %q", act.ActionKey, k, v)
			assert.False(t, dsDoubleBraceRe.MatchString(v), "%s header %s contains unresolved '{{...}}': %q", act.ActionKey, k, v)
			assert.False(t, dsBraceRe.MatchString(v), "%s header %s contains uninjected brace: %q", act.ActionKey, k, v)
		}
	}

	assert.Equal(t, fix.ExpectedRequest.Method, rec.Method, "%s method mismatch", act.ActionKey)
	assert.Equal(t, fix.ExpectedRequest.Host, rec.Host, "%s host mismatch", act.ActionKey)
	pathRe, err := regexp.Compile(fix.ExpectedRequest.PathPattern)
	require.NoError(t, err)
	assert.True(t, pathRe.MatchString(rec.Path), "%s path %q did not match %q", act.ActionKey, rec.Path, fix.ExpectedRequest.PathPattern)

	authType, authMap := dsParseAuthType(pkg.AuthConfig)
	switch authType {
	case "oauth2", "bearer_token":
		assert.Equal(t, pf.TestAuthHeaders["authorization"], rec.Headers.Get("Authorization"), "%s Authorization header mismatch", act.ActionKey)
	case "api_key":
		fields, _ := authMap["fields"].([]any)
		for _, rawFld := range fields {
			fld, ok := rawFld.(map[string]any)
			if !ok {
				continue
			}
			name, _ := fld["name"].(string)
			placement, _ := fld["placement"].(string)
			switch placement {
			case "header":
				want := dsFirstFixtureAPIKeyValue(pkg.AuthConfig, pf, pkg.PackageKey)
				assert.Equal(t, want, rec.Headers.Get(name), "%s header %s mismatch", act.ActionKey, name)
			case "query":
				parsed, parseErr := http.NewRequest(http.MethodGet, rec.RawURL, nil)
				require.NoError(t, parseErr)
				assert.NotEmpty(t, parsed.URL.Query().Get(name), "%s missing query auth %s", act.ActionKey, name)
			}
		}
	}
}

func assertDSExtractsOutputs(t *testing.T, act dsSnapshotAction, fix dsActionFixture, bodyJSON any) {
	t.Helper()
	outputsByName := make(map[string]map[string]any, len(act.OutputParameterSchema))
	for _, outParam := range act.OutputParameterSchema {
		if name, _ := outParam["name"].(string); name != "" {
			outputsByName[name] = outParam
		}
	}
	for _, outName := range fix.ExpectedNonNullOutputs {
		schemaField, ok := outputsByName[outName]
		require.True(t, ok, "%s: expectedNonNullOutputs %q missing in schema", act.ActionKey, outName)
		jsonPath, _ := schemaField["outputPath"].(string)
		require.NotEmpty(t, jsonPath, "%s: output %q has empty outputPath", act.ActionKey, outName)

		vals, err := utils.ExtractWithPositionPreservation(bodyJSON, jsonPath)
		require.NoError(t, err, "%s: ExtractWithPositionPreservation failed for %q (%q)", act.ActionKey, outName, jsonPath)
		hasNonNil := false
		for _, v := range vals {
			if v == nil {
				continue
			}
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			hasNonNil = true
			break
		}
		assert.True(t, hasNonNil, "%s: JSONPath %q for %q extracted no non-nil values", act.ActionKey, jsonPath, outName)
	}
}

func TestCatalogReplay_AllDatasourceAndPaginatedActions(t *testing.T) {
	h := newDSReplayHarness(t)

	var dsActions []dsSnapshotAction
	var composioMultiCount int
	for _, act := range h.bundle.Actions {
		if prov, _ := act.ActionConfig["provider"].(string); strings.EqualFold(prov, "composio") {
			if act.OutputsMultipleResults {
				composioMultiCount++
			}
			continue
		}
		if act.OutputsMultipleResults || act.ActionConfig["pagination"] != nil {
			dsActions = append(dsActions, act)
		}
	}
	require.Equal(t, 1, composioMultiCount, "expected only salesforce-soql-query as composio multi-output action")
	require.Len(t, dsActions, 55, "expected 55 non-Composio datasource/paginated/multi-output actions")

	for _, act := range dsActions {
		act := act
		fix := h.bundle.ActFixtures[act.ActionKey]
		pkg := h.bundle.Packages[act.PackageID]
		pf := h.bundle.PkgFixtures[act.PackageKey]

		t.Run(act.ActionKey, func(t *testing.T) {
			t.Run("hit", func(t *testing.T) {
				h.redisClient.messages = nil
				h.dataManager.resetSavedCells()
				h.router.setFixedResponse(pf, fix.MockHitResponse)

				req := h.buildExecRequest(t, act, fix.ValidInputs, nil, "", 0)
				res, err := h.engine.Execute(context.Background(), req)
				require.NoError(t, err)
				require.NotNil(t, res)
				require.Equal(t, entities.CellStatusCompleted, res.Status, "%s hit failed: %v", act.ActionKey, res.Error)

				reqs := h.router.lastRequests()
				require.Len(t, reqs, 1)
				assertDSOutboundContract(t, act, pkg, pf, fix, reqs[0])

				assertDSExtractsOutputs(t, act, fix, res.Value)
			})

			t.Run("not_found_miss", func(t *testing.T) {
				h.redisClient.messages = nil
				h.dataManager.resetSavedCells()
				h.router.setFixedResponse(pf, fix.MockMissResponse)

				missInputs := fix.NotFoundInputs
				if len(missInputs) == 0 {
					missInputs = fix.ValidInputs
				}
				req := h.buildExecRequest(t, act, missInputs, nil, "", 0)
				res, err := h.engine.Execute(context.Background(), req)
				require.NoError(t, err)
				require.NotNil(t, res)
				assert.Equal(t, entities.CellStatusNotFound, res.Status, "%s expected not_found on miss, got %s (%v)", act.ActionKey, res.Status, res.Error)

				for _, msg := range h.redisClient.messages {
					assert.Equal(t, "fail", msg["event"], "%s not_found must only emit fail credit cancel", act.ActionKey)
				}
			})
		})
	}

	t.Run("paginated_two_page_cursor_and_page_replay", func(t *testing.T) {
		cursorCases := []struct {
			actionKey          string
			expectedCursorKey  string
			forbiddenCursorKey string
		}{
			{actionKey: "texau-profile-posts", expectedCursorKey: "pagination_token", forbiddenCursorKey: "paginationToken"},
			{actionKey: "texau-profile-comments", expectedCursorKey: "pagination_token", forbiddenCursorKey: "paginationToken"},
			{actionKey: "texau-profile-reactions", expectedCursorKey: "pagination_token", forbiddenCursorKey: "paginationToken"},
			{actionKey: "texau-post-reactions", expectedCursorKey: "paginationToken", forbiddenCursorKey: "pagination_token"},
		}

		for _, tc := range cursorCases {
			tc := tc
			t.Run(tc.actionKey, func(t *testing.T) {
				act, ok := h.bundle.ActionsByKey[tc.actionKey]
				require.True(t, ok, "missing action %s", tc.actionKey)
				fix := h.bundle.ActFixtures[tc.actionKey]
				pf := h.bundle.PkgFixtures[act.PackageKey]

				pageCount := 0
				h.router.setDynamicHandler(pf, func(req *http.Request, body string) (*http.Response, error) {
					pageCount++
					var bodyMap map[string]any
					require.NoError(t, json.Unmarshal([]byte(body), &bodyMap))
					_, hasForbidden := bodyMap[tc.forbiddenCursorKey]
					assert.False(t, hasForbidden, "%s sent unexpected cursor key %q", tc.actionKey, tc.forbiddenCursorKey)

					hitBytes, err := json.Marshal(fix.MockHitResponse.Body)
					require.NoError(t, err)
					var payload map[string]any
					require.NoError(t, json.Unmarshal(hitBytes, &payload))

					if pageCount == 1 {
						_, hasCursor := bodyMap[tc.expectedCursorKey]
						assert.False(t, hasCursor, "%s page 1 should omit empty %s", tc.actionKey, tc.expectedCursorKey)
						payload["paginationToken"] = "cursor-page-2-" + tc.actionKey
					} else {
						assert.Equal(t, "cursor-page-2-"+tc.actionKey, bodyMap[tc.expectedCursorKey], "%s page 2 must send cursor under %s", tc.actionKey, tc.expectedCursorKey)
						delete(payload, "paginationToken")
					}

					outBytes, _ := json.Marshal(payload)
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewReader(outBytes)),
						Request:    req,
					}, nil
				})

				// Page 1
				req1 := h.buildExecRequest(t, act, fix.ValidInputs, nil, "", 50)
				res1, err := h.engine.Execute(context.Background(), req1)
				require.NoError(t, err)
				require.Equal(t, entities.CellStatusCompleted, res1.Status)
				nextCursor, _ := res1.Metadata["next_cursor"].(string)
				require.Equal(t, "cursor-page-2-"+tc.actionKey, nextCursor)

				// Page 2 (terminal)
				req2 := h.buildExecRequest(t, act, fix.ValidInputs, nil, nextCursor, 50)
				res2, err := h.engine.Execute(context.Background(), req2)
				require.NoError(t, err)
				require.Equal(t, entities.CellStatusCompleted, res2.Status)
				terminalCursor, _ := res2.Metadata["next_cursor"].(string)
				assert.Empty(t, terminalCursor)
				assert.Equal(t, 2, pageCount)
			})
		}

		t.Run("texau-lead-search_zero_based_two_pages", func(t *testing.T) {
			act := h.bundle.ActionsByKey["texau-lead-search"]
			fix := h.bundle.ActFixtures["texau-lead-search"]
			pf := h.bundle.PkgFixtures[act.PackageKey]

			seenPages := make([]float64, 0, 2)
			h.router.setDynamicHandler(pf, func(req *http.Request, body string) (*http.Response, error) {
				var bodyMap map[string]any
				require.NoError(t, json.Unmarshal([]byte(body), &bodyMap))
				pageNum, _ := bodyMap["page"].(float64)
				seenPages = append(seenPages, pageNum)
				assert.Equal(t, float64(25), bodyMap["limit"])

				hitBytes, err := json.Marshal(fix.MockHitResponse.Body)
				require.NoError(t, err)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(hitBytes)),
					Request:    req,
				}, nil
			})

			res1, err := h.engine.Execute(context.Background(), h.buildExecRequest(t, act, fix.ValidInputs, nil, "0", 25))
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res1.Status)

			res2, err := h.engine.Execute(context.Background(), h.buildExecRequest(t, act, fix.ValidInputs, nil, "25", 25))
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res2.Status)

			assert.Equal(t, []float64{0, 1}, seenPages)
		})

		// Zoho search and GoHighLevel search take a 1-based page number, not the raw offset.
		for _, tc := range []struct{ key, in string }{
			{"zoho-search-leads", "query"},
			{"gohighlevel-search-contacts", "body"},
			{"gohighlevel-search-opportunities", "body"},
		} {
			t.Run(tc.key+"_one_based_pages", func(t *testing.T) {
				act := h.bundle.ActionsByKey[tc.key]
				fix := h.bundle.ActFixtures[tc.key]
				pf := h.bundle.PkgFixtures[act.PackageKey]

				var seenPages []string
				h.router.setDynamicHandler(pf, func(req *http.Request, body string) (*http.Response, error) {
					if tc.in == "query" {
						seenPages = append(seenPages, req.URL.Query().Get("page"))
					} else {
						var bodyMap map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &bodyMap))
						seenPages = append(seenPages, fmt.Sprint(bodyMap["page"]))
					}
					hitBytes, err := json.Marshal(fix.MockHitResponse.Body)
					require.NoError(t, err)
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewReader(hitBytes)),
						Request:    req,
					}, nil
				})

				for _, cursor := range []string{"0", "25"} {
					res, err := h.engine.Execute(context.Background(), h.buildExecRequest(t, act, fix.ValidInputs, nil, cursor, 25))
					require.NoError(t, err)
					require.Equal(t, entities.CellStatusCompleted, res.Status)
				}
				assert.Equal(t, []string{"1", "2"}, seenPages)
			})
		}

		t.Run("zoho-search-contacts_bracket_jsonpath_position_preservation", func(t *testing.T) {
			act := h.bundle.ActionsByKey["zoho-search-contacts"]
			fix := h.bundle.ActFixtures["zoho-search-contacts"]
			pf := h.bundle.PkgFixtures[act.PackageKey]
			h.router.setFixedResponse(pf, fix.MockHitResponse)

			outMap := make(map[string]string, len(fix.ExpectedNonNullOutputs))
			for _, name := range fix.ExpectedNonNullOutputs {
				outMap[name] = "col-out-" + name
			}
			h.dataManager.resetSavedCells()

			res, err := h.engine.Execute(context.Background(), h.buildExecRequest(t, act, fix.ValidInputs, outMap, "", 25))
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res.Status)

			saved := h.dataManager.resetSavedCells()
			require.Equal(t, len(outMap), len(saved), "expected every mapped output field to be extracted")
			byCol := make(map[string]entities.CellData, len(saved))
			for _, cell := range saved {
				byCol[cell.ColumnID] = cell
			}
			dupCell, ok := byCol["col-out-is_duplicate_flag"]
			require.True(t, ok, "expected col-out-is_duplicate_flag cell to be persisted")
			assert.Equal(t, "Mock is_duplicate_flag", dupCell.Value, "$.data[*]['$is_duplicate'] must extract scalar value, not element object")
		})
	})
}

func TestQA04OffsetCompletionUsesRequestCursor(t *testing.T) {
	m := &dsReplayDataManager{offsets: map[string]string{"col": `{"current_offset":"3","run_settings":{"auto_trigger":false},"unknown":{"enabled":true}}`}}
	engine := &Engine{dataManager: m, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	req := &utils.ExecutionRequest{
		Node:          &entities.Node{ColumnConfig: &entities.ColumnConfig{CurrentOffset: "1"}},
		CurrentCursor: "3",
		IsColumnLevel: true,
	}
	result := utils.NewCompletedResult(nil, map[string]interface{}{"api_result_count": 2})
	engine.finalizeProcessedDatasourceResult(context.Background(), req, result, "", 3, "col", false)
	want := `{"current_offset":"5","run_settings":{"auto_trigger":false},"unknown":{"enabled":true}}`
	require.JSONEq(t, want, m.offsets["col"])

	req.CurrentCursor = ""
	req.Node.ColumnConfig.CurrentOffset = "3"
	stale := utils.NewCompletedResult(nil, map[string]interface{}{"api_result_count": 1})
	engine.finalizeProcessedDatasourceResult(context.Background(), req, stale, "", 3, "col", true)
	require.JSONEq(t, want, m.offsets["col"])

	req.Node.ColumnConfig.CurrentOffset = "5"
	engine.finalizeProcessedDatasourceResult(context.Background(), req, result, "", 5, "col", true)
	require.JSONEq(t, `{"current_offset":"7","run_settings":{"auto_trigger":false},"unknown":{"enabled":true}}`, m.offsets["col"])
}

func TestQA08CatalogListStrategies(t *testing.T) {
	bundle := loadDSReplayBundle(t)
	var cases int
	for key, fixture := range bundle.ActFixtures {
		if fixture.ExpectedPagination == nil {
			continue
		}
		cases++
		t.Run(key, func(t *testing.T) {
			action := bundle.ActionsByKey[key]
			reg := bundle.RegistriesByID[action.ID]
			require.NotNil(t, reg)
			actual, err := entities.ParsePaginationConfig(reg.ActionConfig)
			require.NoError(t, err)
			require.NotNil(t, actual)
			expected := fixture.ExpectedPagination
			require.Equal(t, expected.Type, actual.Type)
			require.Equal(t, expected.PaginationParam, actual.PaginationParam)
			require.Equal(t, expected.LimitParam, actual.LimitParam)
			require.Equal(t, expected.PageSize, actual.PageSize)
			require.Equal(t, expected.MaxCount, actual.MaxCount)
			require.Equal(t, expected.IdentityPath, actual.IdentityPath)
			require.Equal(t, expected.NextValuePath, actual.NextValuePath)
			require.Equal(t, expected.TotalCountPath, actual.TotalCountPath)
			require.True(t, actual.AutoFetch)
		})
	}
	require.Equal(t, 11, cases)
	for _, key := range []string{"pipedrive-list-users", "salesforce-soql-query"} {
		action := bundle.ActionsByKey[key]
		cfg, err := entities.ParsePaginationConfig(bundle.RegistriesByID[action.ID].ActionConfig)
		require.NoError(t, err)
		require.Nil(t, cfg, key)
	}
}

func TestQA08DatasourcePageCreditEventsAreDeferred(t *testing.T) {
	h := newDSReplayHarness(t)
	act := h.bundle.ActionsByKey["slack-list-channel-members"]
	reg := *h.bundle.RegistriesByID[act.ID]
	reg.PricingConfig = `{"credits":{"basic":2,"success_only":true}}`
	h.engine.cacheManager = &dsReplayCacheManager{packages: h.bundle.Packages, registries: map[string]*entities.ActionRegistry{act.ID: &reg}}
	fixture := h.bundle.ActFixtures[act.ActionKey]
	pf := h.bundle.PkgFixtures[act.PackageKey]
	for i, page := range []dsMockResponse{
		fixture.MockHitResponse,
		{Status: 403, Body: map[string]any{"error": "forbidden"}},
		{Status: 500, Body: map[string]any{"error": "unavailable"}},
	} {
		h.router.setFixedResponse(pf, page)
		req := h.buildExecRequest(t, act, fixture.ValidInputs, nil, "", 0)
		req.SkipCreditDeduction = true
		req.DeferDatasourceOffset = true
		if i > 0 {
			req.CurrentCursor = "members-page-2"
		}
		result, err := h.engine.Execute(context.Background(), req)
		require.NoError(t, err)
		status := entities.CellStatusCompleted
		if i > 0 {
			status = entities.CellStatusFailed
		}
		require.Equal(t, status, result.Status, "%v", result.Error)
	}
	require.Empty(t, h.redisClient.messages, "a page must not settle the import's reservation")
	req := h.buildExecRequest(t, act, fixture.ValidInputs, nil, "", 0)
	result, err := h.engine.Execute(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusFailed, result.Status)
}
