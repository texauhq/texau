package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xeipuuv/gojsonschema"
	"golang.org/x/time/rate"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

const (
	// webhookIdempotencyKeyPrefix namespaces incoming webhook idempotency keys in Redis.
	webhookIdempotencyKeyPrefix = "backend:webhook:idempotency:"
	// webhookEntCachePrefix caches non-secret workspace webhook rate/payload caps in Redis.
	webhookEntCachePrefix = "backend:webhook:ent:"
	// Legacy key prefix retained for backward-compatible cache invalidation on webhook updates.
	webhookMetaCachePrefix = "backend:webhook:meta:"
	webhookMetaCacheTTL    = 5 * time.Minute
	// webhookCfgCachePrefix caches WebhookConfig lookups (and NOT_FOUND sentinels) in Redis.
	webhookCfgCachePrefix    = "webhook:cfg:"
	webhookCfgCacheTTL       = 5 * time.Minute
	webhookCfgNotFoundMarker = "NOT_FOUND"
	webhookCfgNotFoundTTL    = 60 * time.Second
	// webhookInlineDBMaxBytes spills payloads larger than 64 KB to S3 so Postgres WebhookEvent stays compact.
	webhookInlineDBMaxBytes = 64 * 1024
	// maxWebhookUnpackItems caps how many array items one webhook request can unpack via items_path.
	maxWebhookUnpackItems = 500
)

type cachedWorkspaceWebhookLimits struct {
	EndpointRPS     int  `json:"endpointRps"`
	WorkspaceRPS    int  `json:"workspaceRps"`
	MaxPayloadBytes int  `json:"maxPayloadBytes"`
	EventsPerMonth  int  `json:"eventsPerMonth"`
	IsSelfHost      bool `json:"isSelfHost"`
	// NotEntitled is true when the plan no longer includes webhooks; EventsBlocked when the plan
	// sets a zero monthly event quota (nil means unlimited, 0 means none).
	NotEntitled   bool `json:"notEntitled,omitempty"`
	EventsBlocked bool `json:"eventsBlocked,omitempty"`
}

// checkWebhookWorkspaceAllowed rejects deliveries for a read-only (suspended) workspace or one whose
// plan no longer allows webhooks or webhook events. Read-only state is read fresh from the database
// so a billing suspension takes effect at once; plan limits come from the short-lived cache.
func (s *service) checkWebhookWorkspaceAllowed(ctx context.Context, workspaceID string, limits *cachedWorkspaceWebhookLimits) error {
	if workspaceID == "" {
		return nil
	}
	ws, err := s.repo.GetWorkspaceFields(ctx, workspaceID, "id", "isReadOnly")
	if err != nil {
		return fmt.Errorf("failed to load workspace for webhook: %w", err)
	}
	if ws == nil || ws.IsReadOnly {
		return backendErrors.NewDomainError(backendErrors.CodeForbidden, "Workspace is read-only; webhook deliveries are paused.", http.StatusForbidden, nil)
	}
	if limits != nil && (limits.NotEntitled || limits.EventsBlocked) {
		return backendErrors.NewPlanLimitError(backendErrors.CodeFeatureNotAvailable, "The workspace plan does not include webhook events.", 0, 0)
	}
	return nil
}

// IngestWebhook accepts an incoming webhook delivery: it checks plan payload/RPS limits,
// authenticates and validates the request, deduplicates via idempotency key, enforces
// monthly event quota, spills >64 KB payloads to S3, records a WebhookEvent, and queues it.
func (s *service) IngestWebhook(ctx context.Context, req *requests.WebhookIngestRequest) (*responses.WebhookIngestResponse, error) {
	endpointID, err := utils.SlugToUUID(req.EndpointID)
	if err != nil {
		return nil, backendErrors.WebhookInvalidEndpoint()
	}

	config, err := s.loadWebhookConfigCached(ctx, endpointID)
	if err != nil {
		return nil, fmt.Errorf("failed to get webhook config: %w", err)
	}
	if config == nil || config.Type != models.WebhookDirectionIncoming {
		return nil, backendErrors.WebhookNotFound()
	}
	if !config.IsActive {
		return nil, backendErrors.WebhookInactive()
	}

	limits := s.loadWorkspaceWebhookLimits(ctx, config.WorkspaceID)

	// 1. Payload byte cap (self-host preserves global WebhookMaxPayloadBytes default).
	if limits.MaxPayloadBytes > 0 && len(req.Body) > limits.MaxPayloadBytes {
		return nil, backendErrors.NewDomainError(
			"PAYLOAD_TOO_LARGE",
			fmt.Sprintf("Webhook payload exceeds plan limit (%d bytes)", limits.MaxPayloadBytes),
			http.StatusRequestEntityTooLarge,
			map[string]interface{}{"limit": limits.MaxPayloadBytes, "current": len(req.Body)},
		)
	}

	// 2. Per-endpoint & per-workspace aggregate RPS via Redis (falls back to in-memory limiter if Redis unavailable).
	if err := s.enforceWebhookRPS(ctx, endpointID, config.WorkspaceID, limits); err != nil {
		return nil, err
	}

	// 3. Authenticate before consuming monthly event quota so unauthenticated floods cannot burn a tenant's quota.
	authForCheck := config.Auth
	if secret, ok := config.Auth["secret"].(string); ok && utils.IsEncrypted(secret) {
		encKey := ""
		prevKey := ""
		if s.config != nil {
			encKey = s.config.EncryptionKey
			prevKey = s.config.EncryptionKeyPrevious
		}
		decrypted, decErr := utils.DecryptStrictWithKeys(secret, encKey, prevKey)
		if decErr != nil {
			s.logger.WithError(ctx, decErr).WithFields(map[string]interface{}{"endpoint_id": endpointID}).Error("Failed to decrypt webhook auth secret")
			return nil, backendErrors.WebhookAuthFailed()
		}
		cloned := make(models.Base64JSONB, len(config.Auth))
		for k, v := range config.Auth {
			cloned[k] = v
		}
		cloned["secret"] = decrypted
		authForCheck = cloned
	}
	signature := resolveWebhookSignature(authForCheck, req.Signature, req.Headers)
	if err := authenticateWebhook(authForCheck, req.Body, signature, lookupHeaderCaseInsensitive(req.Headers, WebhookTimestampHeader)); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"endpoint_id": endpointID}).Warn("Webhook authentication failed")
		return nil, backendErrors.WebhookAuthFailed()
	}

	if err := s.checkWebhookWorkspaceAllowed(ctx, config.WorkspaceID, limits); err != nil {
		return nil, err
	}

	if len(req.Body) == 0 {
		return nil, backendErrors.WebhookEmptyPayload()
	}

	itemsPath, _ := config.Event["items_path"].(string)
	itemsPath = strings.TrimSpace(itemsPath)

	trimmedBody := bytes.TrimSpace(req.Body)
	if itemsPath != "" && len(trimmedBody) > 0 && trimmedBody[0] == '[' {
		if itemsPath != "$" && itemsPath != "." && itemsPath != "@this" {
			return nil, backendErrors.NewValidationError(fmt.Sprintf("items_path %q not found in top-level array payload (use \"$\" for root array)", itemsPath), nil)
		}
		var topArray []interface{}
		if err := json.Unmarshal(trimmedBody, &topArray); err != nil {
			return nil, backendErrors.WebhookInvalidJSON()
		}
		return s.ingestWebhookUnpackedSlice(ctx, config, limits, req, signature, topArray)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(req.Body, &payload); err != nil {
		return nil, backendErrors.WebhookInvalidJSON()
	}

	if itemsPath != "" {
		return s.ingestWebhookUnpackedItems(ctx, config, limits, req, signature, payload, itemsPath)
	}

	if err := validateWebhookPayload(effectiveWebhookSchema(config), payload); err != nil {
		return nil, err
	}

	// 4. Deduplicate BEFORE consuming monthly event quota so duplicate retries do not burn quota.
	idempotencyKey := req.IdempotencyKey
	if idempotencyKey == "" {
		idempotencyKey, _ = payload["idempotency_key"].(string)
	}
	// Timestamped signatures (hmac with X-Webhook-Timestamp, hmac_calendly) are single-use inside the
	// replay window, so a captured request cannot be replayed with a stripped or changed Idempotency-Key.
	replayKey, isReplay, err := s.claimWebhookReplayGuard(ctx, endpointID, config, req, signature)
	if err != nil {
		return nil, err
	}
	if isReplay {
		return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusDuplicate}, nil
	}

	eventID, isDup, err := s.persistAndPublishWebhookItem(ctx, endpointID, config, limits, payload, req.Body, idempotencyKey, replayKey)
	if err != nil {
		return nil, err
	}
	if isDup {
		return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusDuplicate}, nil
	}
	return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusAccepted, EventID: eventID}, nil
}

func (s *service) claimWebhookReplayGuard(ctx context.Context, endpointID string, config *models.WebhookConfig, req *requests.WebhookIngestRequest, signature string) (string, bool, error) {
	if !webhookSignatureIsTimestamped(config.Auth, lookupHeaderCaseInsensitive(req.Headers, WebhookTimestampHeader)) || s.redisClient == nil {
		return "", false, nil
	}
	sum := sha256.Sum256([]byte(signature))
	replayKey := webhookIdempotencyKeyPrefix + "replay:" + config.WorkspaceID + ":" + config.ID + ":" + hex.EncodeToString(sum[:])
	claimed, err := s.redisClient.SetNX(ctx, replayKey, "1", 2*webhookReplayWindow+time.Minute)
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"endpoint_id": endpointID}).Error("Webhook replay check failed")
		return "", false, nil
	}
	if !claimed {
		s.logger.WithFields(ctx, map[string]interface{}{"endpoint_id": endpointID}).Warn("Replayed signed webhook delivery ignored")
		return "", true, nil
	}
	return replayKey, false, nil
}

func (s *service) ingestWebhookUnpackedItems(
	ctx context.Context,
	config *models.WebhookConfig,
	limits *cachedWorkspaceWebhookLimits,
	req *requests.WebhookIngestRequest,
	signature string,
	payload map[string]interface{},
	itemsPath string,
) (*responses.WebhookIngestResponse, error) {
	if itemsPath == "$" || itemsPath == "." || itemsPath == "@this" {
		return nil, backendErrors.NewValidationError(fmt.Sprintf("items_path %q must resolve to a JSON array", itemsPath), nil)
	}
	rawItems, exists := extractWebhookPayloadValue(payload, itemsPath)
	if !exists {
		return nil, backendErrors.NewValidationError(fmt.Sprintf("items_path %q not found in payload", itemsPath), nil)
	}
	itemsSlice, ok := rawItems.([]interface{})
	if !ok {
		return nil, backendErrors.NewValidationError(fmt.Sprintf("items_path %q must resolve to a JSON array", itemsPath), nil)
	}
	return s.ingestWebhookUnpackedSlice(ctx, config, limits, req, signature, itemsSlice)
}

func (s *service) ingestWebhookUnpackedSlice(
	ctx context.Context,
	config *models.WebhookConfig,
	limits *cachedWorkspaceWebhookLimits,
	req *requests.WebhookIngestRequest,
	signature string,
	itemsSlice []interface{},
) (*responses.WebhookIngestResponse, error) {
	if len(itemsSlice) > maxWebhookUnpackItems {
		return nil, backendErrors.NewDomainError(
			"WEBHOOK_ITEMS_LIMIT_EXCEEDED",
			fmt.Sprintf("Webhook items_path array exceeds maximum of %d items", maxWebhookUnpackItems),
			http.StatusBadRequest,
			map[string]interface{}{"limit": maxWebhookUnpackItems, "count": len(itemsSlice)},
		)
	}
	if len(itemsSlice) == 0 {
		return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusAccepted, UnpackedCount: 0}, nil
	}

	schema := effectiveWebhookSchema(config)
	itemPayloads := make([]map[string]interface{}, 0, len(itemsSlice))
	for i, raw := range itemsSlice {
		itemMap, ok := raw.(map[string]interface{})
		if !ok {
			return nil, backendErrors.NewValidationError(fmt.Sprintf("items_path[%d] must be a JSON object", i), nil)
		}
		if err := validateWebhookPayload(schema, itemMap); err != nil {
			return nil, err
		}
		itemPayloads = append(itemPayloads, itemMap)
	}

	// Preflight monthly quota against current usage before persisting partial batch items.
	if !limits.IsSelfHost && limits.EventsPerMonth > 0 && s.redisClient != nil {
		now := time.Now().UTC()
		candKey := fmt.Sprintf("quota:ws:%s:webhook_events:%04d-%02d", config.WorkspaceID, now.Year(), now.Month())
		if rawCnt, gErr := s.redisClient.Get(ctx, candKey); gErr == nil && rawCnt != "" {
			if cur, pErr := strconv.ParseInt(rawCnt, 10, 64); pErr == nil && cur >= int64(limits.EventsPerMonth) {
				return nil, backendErrors.NewPlanLimitError(
					backendErrors.CodeLimitWebhookEvents,
					fmt.Sprintf("monthly webhook event limit reached (%d/%d). Upgrade your plan for higher webhook volume.", cur, limits.EventsPerMonth),
					int64(limits.EventsPerMonth),
					cur,
				)
			}
		}
	}

	replayKey, isReplay, err := s.claimWebhookReplayGuard(ctx, config.ID, config, req, signature)
	if err != nil {
		return nil, err
	}
	if isReplay {
		return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusDuplicate}, nil
	}

	idempotencyPath, _ := config.Event["idempotency_path"].(string)
	idempotencyPath = strings.TrimSpace(idempotencyPath)

	eventIDs := make([]string, 0, len(itemPayloads))
	for idx, itemMap := range itemPayloads {
		itemIdemKey := resolveWebhookItemIdempotencyKey(itemMap, idempotencyPath, req.IdempotencyKey, idx)
		itemBytes, _ := json.Marshal(itemMap)
		eventID, isDup, err := s.persistAndPublishWebhookItem(ctx, config.ID, config, limits, itemMap, itemBytes, itemIdemKey, "")
		if err != nil {
			s.releaseWebhookIdempotencyKey(ctx, replayKey)
			return nil, err
		}
		if isDup {
			continue
		}
		eventIDs = append(eventIDs, eventID)
	}

	if len(eventIDs) == 0 {
		return &responses.WebhookIngestResponse{Status: responses.WebhookIngestStatusDuplicate}, nil
	}
	return &responses.WebhookIngestResponse{
		Status:        responses.WebhookIngestStatusAccepted,
		EventID:       eventIDs[0],
		EventIDs:      eventIDs,
		UnpackedCount: len(eventIDs),
	}, nil
}

func resolveWebhookItemIdempotencyKey(item map[string]interface{}, idempotencyPath, reqIdemKey string, idx int) string {
	if idempotencyPath != "" {
		if val, ok := extractWebhookPayloadValue(item, idempotencyPath); ok && val != nil {
			if s := strings.TrimSpace(fmt.Sprintf("%v", val)); s != "" {
				return s
			}
		}
	}
	if reqIdemKey != "" {
		return fmt.Sprintf("%s:%d", reqIdemKey, idx)
	}
	if k, ok := item["idempotency_key"].(string); ok {
		return k
	}
	return ""
}

func (s *service) persistAndPublishWebhookItem(
	ctx context.Context,
	endpointID string,
	config *models.WebhookConfig,
	limits *cachedWorkspaceWebhookLimits,
	payload map[string]interface{},
	rawBytes []byte,
	idempotencyKey string,
	replayKey string,
) (string, bool, error) {
	var redisKey string
	if idempotencyKey != "" && s.redisClient != nil {
		redisKey = webhookIdempotencyKeyPrefix + config.WorkspaceID + ":" + config.ID + ":" + idempotencyKey
		ttlSec := 3600
		if s.config != nil && s.config.WebhookIdempotencyTTLSec > 0 {
			ttlSec = s.config.WebhookIdempotencyTTLSec
		}
		ttl := time.Duration(ttlSec) * time.Second
		claimed, err := s.redisClient.SetNX(ctx, redisKey, "1", ttl)
		if err != nil {
			// Fail open: a Redis outage must not drop webhook deliveries
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"endpoint_id": endpointID}).Error("Webhook idempotency check failed")
			redisKey = ""
		} else if !claimed {
			s.logger.WithFields(ctx, map[string]interface{}{
				"endpoint_id":     endpointID,
				"idempotency_key": idempotencyKey,
			}).Info("Duplicate webhook delivery ignored")
			return "", true, nil
		}
	}

	// 5. Monthly webhook event cap per workspace (Redis counter; fail open on Redis outage).
	var monthQuotaKey string
	if !limits.IsSelfHost && limits.EventsPerMonth > 0 && s.redisClient != nil {
		now := time.Now().UTC()
		candKey := fmt.Sprintf("quota:ws:%s:webhook_events:%04d-%02d", config.WorkspaceID, now.Year(), now.Month())
		count, rErr := s.redisClient.IncrExpire(ctx, candKey, 35*24*time.Hour)
		if rErr != nil {
			s.logger.WithError(ctx, rErr).WithFields(map[string]interface{}{"workspace_id": config.WorkspaceID}).Warn("Webhook monthly counter check failed, failing open")
		} else if count > int64(limits.EventsPerMonth) {
			if raw := s.redisClient.GetRawClient(); raw != nil {
				_ = raw.Decr(ctx, candKey).Err()
			}
			s.releaseWebhookIdempotencyKey(ctx, redisKey)
			s.releaseWebhookIdempotencyKey(ctx, replayKey)
			return "", false, backendErrors.NewPlanLimitError(
				backendErrors.CodeLimitWebhookEvents,
				fmt.Sprintf("monthly webhook event limit reached (%d/%d). Upgrade your plan for higher webhook volume.", count-1, limits.EventsPerMonth),
				int64(limits.EventsPerMonth),
				count-1,
			)
		} else {
			monthQuotaKey = candKey
		}
	}

	// Spill >64 KB payloads to S3 so Postgres WebhookEvent rows remain compact.
	eventID := uuid.Must(uuid.NewV7()).String()
	storedPayload := payload
	if !limits.IsSelfHost && len(rawBytes) > webhookInlineDBMaxBytes && s.s3Client != nil {
		s3Key := webhookSpillS3Key(config.WorkspaceID, eventID)
		if upErr := s.s3Client.Upload(ctx, s3Key, rawBytes, "application/json"); upErr != nil {
			s.logger.WithError(ctx, upErr).WithFields(map[string]interface{}{"event_id": eventID}).Warn("Failed to spill large webhook payload to S3, storing inline")
		} else {
			storedPayload = map[string]interface{}{
				"_s3_key": s3Key,
				"_bytes":  len(rawBytes),
			}
		}
	}

	event := &models.WebhookEvent{
		ID:              eventID,
		WebhookConfigID: config.ID,
		Payload:         storedPayload,
		Status:          models.WebhookEventStatusProcessing,
	}
	if err := s.repo.CreateWebhookEvent(ctx, event); err != nil {
		s.refundWebhookMonthlyQuota(ctx, monthQuotaKey)
		s.releaseWebhookIdempotencyKey(ctx, redisKey)
		s.releaseWebhookIdempotencyKey(ctx, replayKey)
		if errors.Is(err, data.ErrWebhookDestinationInactive) {
			return "", false, backendErrors.WebhookInactive()
		}
		return "", false, fmt.Errorf("failed to store webhook event: %w", err)
	}

	msg := &events.WebhookEventPayload{
		EventID:        event.ID,
		ConfigID:       config.ID,
		TableID:        config.TableInstanceID,
		ColumnID:       config.ColumnID,
		Payload:        payload,
		EventType:      config.Event,
		UserID:         config.CreatedByUserID,
		OrganizationID: config.OrganizationID,
		WorkspaceID:    config.WorkspaceID,
		IdempotencyKey: redisKey,
	}
	if err := s.eventProducer.PublishWebhookEvent(ctx, string(config.Type), msg); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"event_id": event.ID}).Error("Failed to queue webhook event")
		errMsg := "We could not queue this event. Please retry."
		if updateErr := s.repo.UpdateWebhookEventStatus(ctx, event.ID, models.WebhookEventStatusFailed, &errMsg); updateErr != nil {
			s.logger.WithError(ctx, updateErr).WithFields(map[string]interface{}{"event_id": event.ID}).Error("Failed to mark webhook event as failed")
		}
		// Let the sender's retry through instead of reporting it as a duplicate or burning quota.
		s.refundWebhookMonthlyQuota(ctx, monthQuotaKey)
		s.releaseWebhookIdempotencyKey(ctx, redisKey)
		s.releaseWebhookIdempotencyKey(ctx, replayKey)
		return "", false, backendErrors.WebhookQueueFailed()
	}

	return event.ID, false, nil
}

func (s *service) refundWebhookMonthlyQuota(ctx context.Context, monthQuotaKey string) {
	if monthQuotaKey == "" || s.redisClient == nil {
		return
	}
	if raw := s.redisClient.GetRawClient(); raw != nil {
		_ = raw.Decr(ctx, monthQuotaKey).Err()
	}
}

func (s *service) loadWorkspaceWebhookLimits(ctx context.Context, workspaceID string) *cachedWorkspaceWebhookLimits {
	limits := &cachedWorkspaceWebhookLimits{}
	if s.config != nil {
		limits.EndpointRPS = s.config.WebhookEndpointRPS
		limits.MaxPayloadBytes = s.config.WebhookMaxPayloadBytes
	}
	if workspaceID == "" {
		return limits
	}
	if s.redisClient != nil {
		if raw, err := s.redisClient.Get(ctx, webhookEntCachePrefix+workspaceID); err == nil && raw != "" {
			var cached cachedWorkspaceWebhookLimits
			if uErr := json.Unmarshal([]byte(raw), &cached); uErr == nil {
				return &cached
			}
		}
	}

	if ent, eErr := s.repo.GetWorkspaceEntitlement(ctx, workspaceID); eErr == nil && ent != nil {
		limits.IsSelfHost = ent.IsSelfHost()
		if !limits.IsSelfHost {
			limits.NotEntitled = !ent.HasFeature(models.FeatureWebhooks)
			limits.EventsBlocked = ent.WebhookEventsPerMonth != nil && *ent.WebhookEventsPerMonth <= 0
			if ent.WebhookEndpointRps != nil && *ent.WebhookEndpointRps > 0 {
				limits.EndpointRPS = *ent.WebhookEndpointRps
			}
			if ent.WebhookWorkspaceRps != nil && *ent.WebhookWorkspaceRps > 0 {
				limits.WorkspaceRPS = *ent.WebhookWorkspaceRps
			}
			if ent.WebhookMaxPayloadBytes != nil && *ent.WebhookMaxPayloadBytes > 0 {
				limits.MaxPayloadBytes = *ent.WebhookMaxPayloadBytes
			}
			if ent.WebhookEventsPerMonth != nil && *ent.WebhookEventsPerMonth > 0 {
				limits.EventsPerMonth = *ent.WebhookEventsPerMonth
			}
		}
	}

	if s.redisClient != nil {
		if b, mErr := json.Marshal(limits); mErr == nil {
			_ = s.redisClient.Set(ctx, webhookEntCachePrefix+workspaceID, string(b), webhookMetaCacheTTL)
		}
	}
	return limits
}

// loadWebhookConfigCached looks up a webhook config in Redis under webhook:cfg:{endpointID}
// (5m TTL) or a "NOT_FOUND" negative-cache sentinel (60s TTL), falling back to Postgres on
// cache miss or Redis outage.
func (s *service) loadWebhookConfigCached(ctx context.Context, endpointID string) (*models.WebhookConfig, error) {
	cacheKey := webhookCfgCachePrefix + endpointID
	if s.redisClient != nil {
		if raw, err := s.redisClient.Get(ctx, cacheKey); err == nil && raw != "" {
			if raw == webhookCfgNotFoundMarker {
				return nil, nil
			}
			var cached models.WebhookConfig
			if uErr := json.Unmarshal([]byte(raw), &cached); uErr == nil {
				return &cached, nil
			}
		}
	}

	config, err := s.repo.GetWebhookConfigByIDUnscoped(ctx, endpointID)
	if err != nil {
		return nil, err
	}

	if s.redisClient != nil {
		if config == nil {
			_ = s.redisClient.Set(ctx, cacheKey, webhookCfgNotFoundMarker, webhookCfgNotFoundTTL)
		} else if b, mErr := json.Marshal(config); mErr == nil {
			_ = s.redisClient.Set(ctx, cacheKey, string(b), webhookCfgCacheTTL)
		}
	}

	return config, nil
}

func (s *service) invalidateWebhookMetaCache(ctx context.Context, webhookID string) {
	if s.redisClient != nil && webhookID != "" {
		_ = s.redisClient.Del(ctx, webhookCfgCachePrefix+webhookID, webhookMetaCachePrefix+webhookID)
	}
}

func (s *service) invalidateWorkspaceWebhookLimitsCache(ctx context.Context, workspaceID string) {
	if s.redisClient != nil && workspaceID != "" {
		_ = s.redisClient.Del(ctx, webhookEntCachePrefix+workspaceID)
	}
}

func (s *service) enforceWebhookRPS(ctx context.Context, endpointID, workspaceID string, limits *cachedWorkspaceWebhookLimits) error {
	if s.redisClient != nil {
		sec := time.Now().UTC().Unix()
		if limits.EndpointRPS > 0 {
			epKey := fmt.Sprintf("backend:webhook:rps:ep:%s:%d", endpointID, sec)
			cnt, err := s.redisClient.IncrExpire(ctx, epKey, 2*time.Second)
			if err != nil || cnt == 0 {
				if err != nil {
					s.logger.WithError(ctx, err).Warn("Redis webhook endpoint RPS check failed, falling back to in-memory limiter")
				}
				if !s.webhookEndpointLimiterWithRPS(endpointID, limits.EndpointRPS).Allow() {
					return backendErrors.WebhookRateLimited()
				}
			} else if cnt > int64(limits.EndpointRPS) {
				s.logger.WithFields(ctx, map[string]interface{}{"endpoint_id": endpointID, "rps": limits.EndpointRPS}).Warn("Webhook endpoint rate limit exceeded")
				return backendErrors.WebhookRateLimited()
			}
		}
		if !limits.IsSelfHost && limits.WorkspaceRPS > 0 && workspaceID != "" {
			wsKey := fmt.Sprintf("backend:webhook:rps:ws:%s:%d", workspaceID, sec)
			cnt, err := s.redisClient.IncrExpire(ctx, wsKey, 2*time.Second)
			if err != nil {
				s.logger.WithError(ctx, err).Warn("Redis webhook workspace RPS check failed, failing open")
			} else if cnt > int64(limits.WorkspaceRPS) {
				s.logger.WithFields(ctx, map[string]interface{}{"workspace_id": workspaceID, "rps": limits.WorkspaceRPS}).Warn("Webhook workspace aggregate rate limit exceeded")
				return backendErrors.WebhookRateLimited()
			}
		}
		return nil
	}

	if !s.webhookEndpointLimiterWithRPS(endpointID, limits.EndpointRPS).Allow() {
		s.logger.WithFields(ctx, map[string]interface{}{"endpoint_id": endpointID}).Warn("Webhook endpoint rate limit exceeded")
		return backendErrors.WebhookRateLimited()
	}
	return nil
}

// webhookEndpointLimiter returns the per-endpoint in-memory fallback rate limiter using configured default RPS.
func (s *service) webhookEndpointLimiter(endpointID string) *rate.Limiter {
	defaultRPS := 0
	if s.config != nil {
		defaultRPS = s.config.WebhookEndpointRPS
	}
	return s.webhookEndpointLimiterWithRPS(endpointID, defaultRPS)
}

// webhookEndpointLimiterWithRPS returns the per-endpoint in-memory fallback rate limiter for rps.
func (s *service) webhookEndpointLimiterWithRPS(endpointID string, rps int) *rate.Limiter {
	if limiter, ok := s.webhookRateLimiters.Load(endpointID); ok {
		return limiter.(*rate.Limiter)
	}
	if rps <= 0 && s.config != nil {
		rps = s.config.WebhookEndpointRPS
	}
	if rps <= 0 {
		rps = 100
	}
	limiter, _ := s.webhookRateLimiters.LoadOrStore(endpointID, rate.NewLimiter(rate.Limit(rps), rps))
	return limiter.(*rate.Limiter)
}

// releaseWebhookIdempotencyKey removes a claimed idempotency key after a failed ingest
func (s *service) releaseWebhookIdempotencyKey(ctx context.Context, redisKey string) {
	if redisKey == "" || s.redisClient == nil {
		return
	}
	if err := s.redisClient.Del(ctx, redisKey); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to release webhook idempotency key")
	}
}

// validateWebhookPayload checks the payload against the webhook's JSON schema, if one is configured
func validateWebhookPayload(schema models.Base64JSONB, payload map[string]interface{}) error {
	if len(schema) == 0 {
		return nil
	}

	rawSchema, err := json.Marshal(map[string]any(schema))
	if err != nil {
		return fmt.Errorf("failed to encode webhook schema: %w", err)
	}
	var document any
	if err := json.Unmarshal(rawSchema, &document); err != nil {
		return fmt.Errorf("failed to read webhook schema: %w", err)
	}
	if !webhookSchemaReferencesAreLocal(document) {
		return backendErrors.WebhookSchemaFailed("external schema references are not allowed")
	}

	result, err := gojsonschema.Validate(
		localWebhookSchemaLoader{gojsonschema.NewBytesLoader(rawSchema)},
		gojsonschema.NewGoLoader(payload),
	)
	if err != nil {
		return fmt.Errorf("failed to validate webhook payload: %w", err)
	}
	if !result.Valid() {
		details := make([]string, 0, len(result.Errors()))
		for _, desc := range result.Errors() {
			details = append(details, desc.String())
		}
		return backendErrors.WebhookSchemaFailed(strings.Join(details, "; "))
	}
	return nil
}

func webhookSchemaReferencesAreLocal(document any) bool {
	switch value := document.(type) {
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok && !strings.HasPrefix(ref, "#") {
			return false
		}
		for _, child := range value {
			if !webhookSchemaReferencesAreLocal(child) {
				return false
			}
		}
	case []any:
		for _, child := range value {
			if !webhookSchemaReferencesAreLocal(child) {
				return false
			}
		}
	}
	return true
}

// The schema compiler can resolve fragment references relative to a nested id.
// Keep its fallback loader offline even when a resolution leaves the local schema pool.
type localWebhookSchemaLoader struct{ gojsonschema.JSONLoader }

func (l localWebhookSchemaLoader) LoaderFactory() gojsonschema.JSONLoaderFactory { return l }

func (localWebhookSchemaLoader) New(string) gojsonschema.JSONLoader {
	return blockedWebhookSchemaLoader{gojsonschema.NewBytesLoader(nil)}
}

type blockedWebhookSchemaLoader struct{ gojsonschema.JSONLoader }

func (blockedWebhookSchemaLoader) LoadJSON() (any, error) {
	return nil, fmt.Errorf("external schema loading is disabled")
}

// webhookSpillS3Key is the S3 object key for a webhook payload too large to store inline.
func webhookSpillS3Key(workspaceID, eventID string) string {
	return fmt.Sprintf("webhooks/%s/%s.json", workspaceID, eventID)
}
