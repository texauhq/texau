package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const webhookCallbackChannelPrefix = "workflow:webhook:callback:"

// webhookCallbackPendingPrefix is set by the workflow engine while it waits for a callback.
const webhookCallbackPendingPrefix = "workflow:webhook:pending:"

// webhookCallbackPendingRestoreTTL is the longest possible wait (10 min cap) plus the engine's 1 min grace.
const webhookCallbackPendingRestoreTTL = 11 * time.Minute

// ProviderWebhookCallback handles POST /api/v1/providers/webhooks/:correlationId
//
// This is a public endpoint (no auth required) — external providers call it asynchronously
// after the workflow engine sends them an HTTP request containing this URL.
//
// Security: the URL contains a ?sig=<HMAC-SHA256> query parameter computed by the workflow
// engine over the correlationID using WEBHOOK_HMAC_SECRET. We validate the signature here
// before reading the body, rejecting forged or replayed requests at near-zero CPU cost.
// If WEBHOOK_HMAC_SECRET is not configured the endpoint answers 503: an unsigned callback URL
// would let anyone inject results into a waiting workflow run.
//
// Flow:
//  1. Workflow engine POSTs to provider with {{webhookURL}} = .../providers/webhooks/<correlationID>?sig=<sig>
//  2. Provider does its async work, then POSTs the result to this URL (preserving query params)
//  3. This handler validates the HMAC sig, reads the body, and publishes it to the Redis channel
//     "workflow:webhook:callback:<correlationID>" so the waiting engine can unblock
func (h *handler) ProviderWebhookCallback(ctx *gin.Context) {
	correlationID := ctx.Param("correlationId")
	if _, err := uuid.Parse(correlationID); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid correlationId"})
		return
	}

	if h.config.WebhookHMACSecret == "" {
		h.logger.WithContext(ctx.Request.Context()).Error("Provider webhook callback rejected: WEBHOOK_HMAC_SECRET is not set")
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"message": "provider webhook callbacks are not configured"})
		return
	}

	// Validate the HMAC signature before any body is read: pure CPU, no Redis, no I/O.
	sig := ctx.Query("sig")
	if sig == "" {
		ctx.JSON(http.StatusUnauthorized, gin.H{"message": "missing signature"})
		return
	}
	mac := hmac.New(sha256.New, []byte(h.config.WebhookHMACSecret))
	mac.Write([]byte(correlationID))
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		ctx.JSON(http.StatusUnauthorized, gin.H{"message": "invalid signature"})
		return
	}

	// The signature only proves the URL was issued by us, and it is reusable. The workflow engine
	// registers a pending marker while it waits; consume it so each issued URL works once and only
	// while a run is waiting.
	pending, err := h.redisClient.GetDel(ctx.Request.Context(), webhookCallbackPendingPrefix+correlationID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to check pending provider webhook callback")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "failed to verify callback"})
		return
	}
	if pending == "" {
		ctx.JSON(http.StatusGone, gin.H{"message": "callback is not pending or was already received"})
		return
	}

	// Put the marker back if the callback is not accepted, so the provider's retry is not refused.
	accepted := false
	defer func() {
		if !accepted {
			if err := h.redisClient.Set(context.WithoutCancel(ctx.Request.Context()), webhookCallbackPendingPrefix+correlationID, "1", webhookCallbackPendingRestoreTTL); err != nil {
				h.logger.WithError(ctx.Request.Context(), err).Warn("Failed to restore pending provider webhook marker")
			}
		}
	}()

	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1<<20) // 1MB limit
	body, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "request body too large"})
			return
		}
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to read provider webhook callback body")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "failed to read request body"})
		return
	}

	channel := webhookCallbackChannelPrefix + correlationID
	if err := h.redisClient.Publish(ctx.Request.Context(), channel, string(body)); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).WithFields(map[string]any{
			"correlation_id": correlationID,
		}).Error("Failed to publish provider webhook callback to Redis")
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "failed to publish callback"})
		return
	}

	accepted = true
	h.logger.WithContext(ctx.Request.Context()).WithFields(map[string]any{
		"correlation_id": correlationID,
		"body_size":      len(body),
	}).Info("Provider webhook callback published")

	ctx.JSON(http.StatusOK, gin.H{"message": "callback received"})
}
