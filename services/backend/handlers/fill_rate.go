package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// GetActionFillRates handles GET /workspaces/:workspaceId/actions/fill-rates?scope=workspace|global.
func (h *handler) GetActionFillRates(ctx *gin.Context) {
	scope := ctx.DefaultQuery("scope", "workspace")
	rates, err := h.service.GetActionFillRates(ctx.Request.Context(), ctx.Param("workspaceId"), scope)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get action fill rates")
		middleware.HandleError(ctx, err)
		return
	}
	if rates == nil {
		rates = []models.ActionFillRate{}
	}
	ctx.JSON(http.StatusOK, gin.H{"scope": scope, "windowDays": int(services.FillRateWindow.Hours() / 24), "items": rates})
}
