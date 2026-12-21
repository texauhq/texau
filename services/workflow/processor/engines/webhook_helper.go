package engines

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// webhookChannelPrefix is the Redis pub/sub channel prefix for provider webhook callbacks.
// The full channel name is webhookChannelPrefix + correlationID, matching the backend handler.
const webhookChannelPrefix = "workflow:webhook:callback:"

// webhookPendingPrefix marks a correlationID as awaiting exactly one callback. The backend consumes
// it (GETDEL) before publishing, so a signed URL cannot be replayed or used after the run ends.
const webhookPendingPrefix = "workflow:webhook:pending:"

// WebhookHelper provides shared webhook-callback logic reused by the processor and datasource
// engines. It subscribes to a per-correlationID Redis channel before the engine makes the
// outbound POST, then blocks until the provider calls back or the timeout fires.
type WebhookHelper struct {
	redisClient clients.RedisClient
	logger      *clients.Logger
}

// NewWebhookHelper creates a WebhookHelper.
func NewWebhookHelper(redisClient clients.RedisClient, logger *clients.Logger) *WebhookHelper {
	return &WebhookHelper{
		redisClient: redisClient,
		logger:      logger,
	}
}

// WebhookSubscription is returned by Subscribe. It confirms the Redis subscription is active
// and provides a Wait method to block until the provider callback arrives.
// The caller must call Wait exactly once; it closes the subscription on return.
type WebhookSubscription struct {
	correlationID string
	cfg           *entities.WebhookConfig
	ps            *redis.PubSub
	resultCh      chan string
	helper        *WebhookHelper
}

// Subscribe subscribes to the per-correlationID Redis channel and blocks until Redis confirms
// the subscription is active. The caller should fire the outbound POST immediately after this
// returns, then call Wait to receive the callback body.
//
// This two-phase design eliminates the race condition where the provider calls back before the
// subscription is live: Subscribe → confirmed → POST → Wait.
func (h *WebhookHelper) Subscribe(ctx context.Context, correlationID string, cfg *entities.WebhookConfig) (*WebhookSubscription, error) {
	channel := webhookChannelPrefix + correlationID

	pendingKey := webhookPendingPrefix + correlationID
	if err := h.redisClient.Set(ctx, pendingKey, "1", cfg.GetTimeout()+time.Minute); err != nil {
		return nil, fmt.Errorf("failed to register pending callback %s: %w", correlationID, err)
	}

	ps := h.redisClient.Subscribe(ctx, channel)

	// Block until Redis confirms the subscription is active before returning to the caller.
	// Any message published after this point will be delivered to ps.ReceiveMessage.
	if _, err := ps.Receive(ctx); err != nil {
		_ = ps.Close()
		_ = h.redisClient.Del(ctx, pendingKey)
		return nil, fmt.Errorf("failed to confirm redis subscription for callback %s: %w", correlationID, err)
	}

	h.logger.WithFields(ctx, map[string]interface{}{
		"correlation_id": correlationID,
		"channel":        channel,
		"timeout_ms":     cfg.TimeoutMs,
	}).Debug("Subscribed to webhook callback channel, ready for provider POST")

	// Buffer=1 so the publisher never blocks if we have already timed out.
	resultCh := make(chan string, 1)
	go func() {
		msg, err := ps.ReceiveMessage(ctx)
		if err != nil {
			// ctx cancelled or subscription closed — goroutine exits cleanly
			return
		}
		resultCh <- msg.Payload
	}()

	return &WebhookSubscription{
		correlationID: correlationID,
		cfg:           cfg,
		ps:            ps,
		resultCh:      resultCh,
		helper:        h,
	}, nil
}

// Wait blocks until the provider posts the callback or the configured timeout fires.
// It closes the Redis subscription before returning.
func (s *WebhookSubscription) Wait(ctx context.Context) ([]byte, error) {
	defer func() {
		_ = s.helper.redisClient.Del(context.WithoutCancel(ctx), webhookPendingPrefix+s.correlationID)
		if err := s.ps.Close(); err != nil {
			s.helper.logger.WithFields(ctx, map[string]interface{}{
				"correlation_id": s.correlationID,
				"error":          err.Error(),
			}).Warn("Failed to close Redis pub/sub subscription")
		}
	}()

	waitCtx, cancel := context.WithTimeout(ctx, s.cfg.GetTimeout())
	defer cancel()

	select {
	case payload := <-s.resultCh:
		s.helper.logger.WithFields(ctx, map[string]interface{}{
			"correlation_id": s.correlationID,
			"payload_size":   len(payload),
		}).Debug("Received webhook callback from provider")

		return s.helper.extractPayload(ctx, s.correlationID, []byte(payload), s.cfg.DataPath)

	case <-waitCtx.Done():
		return nil, fmt.Errorf("webhook callback timed out after %dms waiting for correlationID %s", s.cfg.TimeoutMs, s.correlationID)
	}
}

// extractPayload returns the full payload if dataPath is empty, or the JSONPath-extracted
// sub-value marshalled back to JSON if dataPath is set.
func (h *WebhookHelper) extractPayload(ctx context.Context, correlationID string, payload []byte, dataPath string) ([]byte, error) {
	if dataPath == "" {
		return payload, nil
	}

	var obj interface{}
	if err := json.Unmarshal(payload, &obj); err != nil {
		return nil, fmt.Errorf("failed to unmarshal webhook callback payload for correlationID %s: %w", correlationID, err)
	}

	extracted := utils.ExtractValueWithJSONPath(obj, dataPath)
	if extracted == nil {
		h.logger.WithFields(ctx, map[string]interface{}{
			"correlation_id": correlationID,
			"data_path":      dataPath,
		}).Warn("webhookConfig.dataPath returned no value from callback payload")
		// Fall back to full payload so the engine can still attempt to process it
		return payload, nil
	}

	result, err := json.Marshal(extracted)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal extracted webhook payload for correlationID %s: %w", correlationID, err)
	}

	return result, nil
}
