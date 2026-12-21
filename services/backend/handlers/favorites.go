package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

type ToggleFavoriteRequest struct {
	ItemID   string                  `json:"itemId" binding:"required,uuid"`
	ItemType models.FavoriteItemType `json:"itemType" binding:"required,oneof=table_instance table_template waterfall_template prompt workbook"`
}

// ToggleFavorite toggles favorite status for any item type
func (h *handler) ToggleFavorite(ctx *gin.Context) {
	userID := ctx.GetString("user_id")
	workspaceID := workspaceIDFromContext(ctx)

	var req ToggleFavoriteRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	isFavorite, err := h.service.ToggleFavorite(ctx.Request.Context(), userID, workspaceID, req.ItemType, req.ItemID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to toggle favorite")
		middleware.HandleError(ctx, err)
		return
	}

	action := "favorited"
	if !isFavorite {
		action = "unfavorited"
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message":    "Item " + action + " successfully",
		"isFavorite": isFavorite,
	})
}
