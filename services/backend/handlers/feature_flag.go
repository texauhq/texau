package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

const growthBookWebhookMaxBodyBytes int64 = 1 << 20 // 1 MiB

// GrowthBookWebhook handles POST /api/v1/feature-flag/webhook
// It authenticates via the HMAC X-GrowthBook-Signature header and delegates
// all cache-update logic to the growthbook pkg client.
func (h *handler) GrowthBookWebhook(ctx *gin.Context) {
	if h.config == nil || h.config.GrowthbookWebhookSecret == "" {
		h.logger.WithContext(ctx.Request.Context()).Warn("GrowthBook webhook: signing secret is not configured")
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"message": "Webhook secret is not configured"})
		return
	}

	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, growthBookWebhookMaxBodyBytes)
	body, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "Request body too large"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Failed to read request body"})
		return
	}

	// The SDK client key is public (shipped to browsers), so it cannot authenticate the sender.
	// GrowthBook signs the raw body with the webhook secret: X-GrowthBook-Signature = hex HMAC-SHA256.
	if !validGrowthBookSignature(h.config.GrowthbookWebhookSecret, body, ctx.GetHeader("X-GrowthBook-Signature")) {
		h.logger.WithContext(ctx.Request.Context()).Warn("GrowthBook webhook: unauthorized request")
		ctx.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return
	}

	if h.growthbookClient == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"message": "Feature flag client is not configured"})
		return
	}

	if err := h.growthbookClient.HandleFeatureEventWebhook(ctx.Request.Context(), body, h.config.GrowthbookEnv); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("GrowthBook webhook: failed to process event")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "ok"})
}

func validGrowthBookSignature(secret string, body []byte, header string) bool {
	got, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(header), "sha256="))
	if err != nil || len(got) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}
