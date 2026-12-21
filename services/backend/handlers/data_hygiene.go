package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

func (h *handler) ListDeletedTableColumns(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
		TableID     string `uri:"tableId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	cols, err := h.service.ListDeletedTableColumns(ctx.Request.Context(), uri.WorkspaceID, uri.TableID)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var result interface{} = cols
	if !canEditTableConfig(ctx) {
		result = responses.RedactStoredConfig(cols)
	}
	ctx.JSON(http.StatusOK, gin.H{"columns": result})
}

func (h *handler) RestoreTableColumn(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
		TableID     string `uri:"tableId" binding:"required,uuid"`
		ColumnID    string `uri:"columnId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	col, err := h.service.RestoreTableColumn(ctx.Request.Context(), uri.WorkspaceID, uri.TableID, uri.ColumnID)
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var result interface{} = col
	if !canEditTableConfig(ctx) {
		result = responses.RedactStoredConfig(col)
	}
	ctx.JSON(http.StatusOK, gin.H{"column": result})
}

func (h *handler) DedupeTable(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
		TableID     string `uri:"tableId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	var body struct {
		KeyColumnID string                  `json:"keyColumnId" binding:"required,uuid"`
		Strategy    services.DedupeStrategy `json:"strategy"`
	}
	if err := ctx.ShouldBindJSON(&body); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	res, err := h.service.DedupeTable(ctx.Request.Context(), services.DedupeTableRequest{
		WorkspaceID: uri.WorkspaceID,
		TableID:     uri.TableID,
		KeyColumnID: body.KeyColumnID,
		Strategy:    body.Strategy,
	})
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, res)
}

func (h *handler) ListSuppressionEntries(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	entries, err := h.service.ListSuppressionEntries(ctx.Request.Context(), uri.WorkspaceID, ctx.Query("kind"))
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"entries": entries})
}

func (h *handler) AddSuppressionEntries(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	var body struct {
		Entries []services.SuppressionEntryInput `json:"entries" binding:"required,min=1"`
	}
	if err := ctx.ShouldBindJSON(&body); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	userID := ctx.GetString("user_id")
	if err := h.service.AddSuppressionEntries(ctx.Request.Context(), uri.WorkspaceID, userID, body.Entries); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"status": "ok"})
}

func (h *handler) RemoveSuppressionEntry(ctx *gin.Context) {
	var uri struct {
		WorkspaceID string `uri:"workspaceId" binding:"required,uuid"`
		EntryID     string `uri:"entryId" binding:"required,uuid"`
	}
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, backendErrors.NewValidationError(err.Error(), nil))
		return
	}
	if err := h.service.RemoveSuppressionEntry(ctx.Request.Context(), uri.WorkspaceID, uri.EntryID); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func canEditTableConfig(ctx *gin.Context) bool {
	role := ctx.GetString("workbook_role")
	if role == "" {
		role = ctx.GetString("membership_role")
	}
	return !middleware.IsAgentRequest(ctx) && middleware.HasRoleOrAbove(models.WorkspaceRole(role), models.WorkspaceRoleEditor)
}
