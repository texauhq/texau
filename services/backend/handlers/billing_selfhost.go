package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GetSubscriptionStatus handles GET /billing/subscriptions/status/:workspaceId
func (h *handler) GetSubscriptionStatus(ctx *gin.Context) {
	workspaceID := ctx.Param("workspaceId")

	status, err := h.service.GetSubscriptionStatus(ctx.Request.Context(), workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get subscription status")
		handleError(ctx, err, "Failed to get subscription status")
		return
	}

	ctx.JSON(http.StatusOK, status)
}
