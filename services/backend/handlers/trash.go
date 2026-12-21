package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ListTrash handles GET /workspaces/:workspaceId/trash.
func (h *handler) ListTrash(ctx *gin.Context) {
	items, err := h.service.ListTrash(ctx.Request.Context(), ctx.Param("workspaceId"))
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list trash")
		middleware.HandleError(ctx, err)
		return
	}
	if items == nil {
		items = []models.TrashItem{}
	}
	ctx.JSON(http.StatusOK, gin.H{"items": items, "retentionDays": int(data.TrashRetention.Hours() / 24)})
}

// RestoreWorkbook handles PUT /workspaces/:workspaceId/workbooks/restore/:workbookId.
func (h *handler) RestoreWorkbook(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
		WorkbookID  string `uri:"workbookId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and workbookId must be valid UUIDs"})
		return
	}

	workbook, err := h.service.RestoreWorkbook(ctx.Request.Context(), uri.WorkspaceID, uri.WorkbookID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to restore workbook")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, workbook)
}
