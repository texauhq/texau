package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// ==================== WEBHOOK ENDPOINTS ====================

// ListWebhooks handles GET /api/v1/webhooks/:workspaceId
// Returns a paginated list of webhook configurations for the specified workspace
func (h *handler) ListWebhooks(ctx *gin.Context) {
	// Parse workspace ID from URL
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId must be a valid UUID",
		})
		return
	}

	// Parse query parameters
	var query requests.ListWebhooksQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get webhooks from service
	result, err := h.service.GetWebhooksByWorkspace(callerAuthContext(ctx), uri.WorkspaceID, &query)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get webhooks")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Webhooks fetched successfully",
		"data":       result.Data,
		"pagination": result.Pagination,
	})
}

// GetWebhook handles GET /api/v1/webhooks/:workspaceId/:webhookId
// Returns a single webhook configuration by its ID
func (h *handler) GetWebhook(ctx *gin.Context) {
	// Parse workspace ID from URL
	var uri requests.WebhookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and webhookId must be valid UUIDs",
		})
		return
	}

	// Get webhook from service
	webhook, err := h.service.GetWebhookByID(callerAuthContext(ctx), uri.WorkspaceID, uri.WebhookID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get webhook")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Webhook fetched successfully",
		"data":    webhook,
	})
}

// CreateWebhook handles POST /api/v1/webhooks/:workspaceId
// Creates a new webhook configuration for the specified workspace
func (h *handler) CreateWebhook(ctx *gin.Context) {
	// Parse workspace ID from URL
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId must be a valid UUID",
		})
		return
	}

	// Parse request body
	var req requests.CreateWebhookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get user and organization info from context
	userID := ctx.GetString("user_id")
	orgID := ctx.GetString("organization_id")

	// Create webhook via service
	webhook, err := h.service.CreateWebhook(callerAuthContext(ctx), uri.WorkspaceID, orgID, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create webhook")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Webhook created successfully",
		"data":    webhook,
	})
}

// UpdateWebhook handles PUT /api/v1/webhooks/:workspaceId/:webhookId
// Updates an existing webhook configuration
func (h *handler) UpdateWebhook(ctx *gin.Context) {
	// Parse workspace ID and webhook ID from URL
	var uri requests.WebhookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and webhookId must be valid UUIDs",
		})
		return
	}

	// Parse request body
	var req requests.UpdateWebhookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Update webhook via service
	webhook, err := h.service.UpdateWebhook(callerAuthContext(ctx), uri.WorkspaceID, uri.WebhookID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update webhook")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Webhook updated successfully",
		"data":    webhook,
	})
}

// DeleteWebhook handles DELETE /api/v1/webhooks/:workspaceId/:webhookId
// Deletes a webhook configuration and its associated column
func (h *handler) DeleteWebhook(ctx *gin.Context) {
	// Parse workspace ID and webhook ID from URL
	var uri requests.WebhookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and webhookId must be valid UUIDs",
		})
		return
	}

	// Delete webhook via service
	err := h.service.DeleteWebhook(callerAuthContext(ctx), uri.WorkspaceID, uri.WebhookID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete webhook")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Webhook deleted successfully",
	})
}

// GetWebhookEvents handles GET /api/v1/webhooks/:workspaceId/:webhookId/events
// Returns paginated webhook event history
func (h *handler) GetWebhookEvents(ctx *gin.Context) {
	// Parse workspace ID and webhook ID from URL
	var uri requests.WebhookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId and webhookId must be valid UUIDs",
		})
		return
	}

	// Parse query parameters
	var query requests.WebhookEventsQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get webhook events from service
	result, err := h.service.GetWebhookEvents(callerAuthContext(ctx), uri.WorkspaceID, uri.WebhookID, &query)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get webhook events")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Webhook events fetched successfully",
		"data":       result.Data,
		"pagination": result.Pagination,
	})
}

// ListWebhookPresets handles GET /api/v1/webhooks/presets
// Returns the built-in catalog of GTM vendor inbound webhook presets
func (h *handler) ListWebhookPresets(ctx *gin.Context) {
	presets := h.service.GetWebhookPresets()
	ctx.JSON(http.StatusOK, gin.H{
		"message": "Webhook presets fetched successfully",
		"data":    presets,
	})
}

// ReplayWebhookEvent handles POST /api/v1/workspaces/:workspaceId/webhooks/:webhookId/events/:eventId/replay
// Re-processes a stored incoming webhook event and returns its updated status
func (h *handler) ReplayWebhookEvent(ctx *gin.Context) {
	var uri requests.WebhookEventURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "workspaceId, webhookId, and eventId must be valid UUIDs",
		})
		return
	}

	event, err := h.service.ReplayWebhookEvent(callerAuthContext(ctx), uri.WorkspaceID, uri.WebhookID, uri.EventID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to replay webhook event")
		if errors.Is(err, services.ErrWebhookBusy) {
			middleware.HandleError(ctx, backenderr.NewConflictError("Webhook event is currently busy; please retry shortly", nil))
			return
		}
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Webhook event replayed successfully",
		"data":    event,
	})
}

// IngestWebhook handles POST /webhooks/:endpoint_id
// Public endpoint for incoming webhook deliveries; authentication is per webhook (HMAC or bearer)
func (h *handler) IngestWebhook(ctx *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, int64(h.config.WebhookMaxPayloadBytes)))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			middleware.HandleError(ctx, backenderr.WebhookPayloadTooLarge(h.config.WebhookMaxPayloadBytes))
			return
		}
		middleware.HandleError(ctx, backenderr.WebhookInvalidJSON())
		return
	}

	result, err := h.service.IngestWebhook(ctx.Request.Context(), &requests.WebhookIngestRequest{
		EndpointID:     ctx.Param("endpoint_id"),
		Body:           body,
		Signature:      webhookSignature(ctx),
		Headers:        ctx.Request.Header,
		IdempotencyKey: ctx.GetHeader("Idempotency-Key"),
	})
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	status := http.StatusAccepted
	if result.Status == responses.WebhookIngestStatusDuplicate {
		status = http.StatusOK
	}
	ctx.JSON(status, result)
}

// webhookSignature reads the webhook credential from X-Webhook-Signature, falling back to the
// Authorization header so senders that only support "Authorization: Bearer <secret>" can use bearer auth
func webhookSignature(ctx *gin.Context) string {
	if sig := ctx.GetHeader(services.WebhookSignatureHeader); sig != "" {
		return sig
	}
	return ctx.GetHeader("Authorization")
}
