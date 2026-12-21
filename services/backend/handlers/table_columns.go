package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// ==================== TABLE COLUMN OPERATIONS ====================

// CreateTableColumn handles POST /api/v1/tables/:tableId/columns
func (h *handler) CreateTableColumn(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.CreateColumnRequest
	if err := bindJSONRejectingDuplicateKeys(ctx, &req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	// Pass userID through context for inline prompt creation in AI columns
	userID := ctx.GetString("user_id")
	reqCtx := context.WithValue(ctx.Request.Context(), contextkeys.UserID, userID)

	column, err := h.service.CreateTableColumn(reqCtx, uri.TableID, workspaceID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create table column")
		// Note: Column name conflicts no longer occur - service auto-generates unique names
		// However, displayName conflicts are validated and return 409
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Column Created Successfully",
		"data":    h.columnResponseForCaller(ctx, column),
	})
}

// UpdateTableColumn handles PATCH /api/v1/tables/:tableId/columns/:columnId
func (h *handler) UpdateTableColumn(ctx *gin.Context) {
	// Bind URI parameters
	var uri requests.TableColumnURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.UpdateColumnRequest
	if err := bindJSONRejectingDuplicateKeys(ctx, &req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	// Pass userID through context for table update tracking
	userID := ctx.GetString("user_id")
	reqCtx := context.WithValue(ctx.Request.Context(), contextkeys.UserID, userID)

	column, err := h.service.UpdateTableColumn(reqCtx, uri.TableID, workspaceID, uri.ColumnID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update table column")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Column Updated Successfully",
		"data":    h.columnResponseForCaller(ctx, column),
	})
}

// BulkUpdateColumnVisibility handles PATCH /api/v1/tables/:tableId/columns/visibility
func (h *handler) BulkUpdateColumnVisibility(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.BulkUpdateColumnVisibilityRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	if err := h.service.BulkUpdateColumnVisibility(ctx.Request.Context(), uri.TableID, workspaceID, &req); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to bulk update column visibility")
		middleware.HandleError(ctx, err)
		return
	}

	action := "hidden"
	if req.IsVisible {
		action = "visible"
	}
	ctx.JSON(http.StatusOK, gin.H{
		"message": "Columns updated successfully",
		"data": gin.H{
			"isVisible": req.IsVisible,
			"action":    action,
		},
	})
}

// GetTableColumnConfig handles GET /api/v1/tables/:tableId/columns/:columnId/config
func (h *handler) GetTableColumnConfig(ctx *gin.Context) {
	// Bind URI parameters
	var uri requests.TableColumnURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	reqCtx := context.WithValue(ctx.Request.Context(), contextkeys.WorkspaceRole, string(effectiveCallerRole(ctx)))

	column, err := h.service.GetTableColumnConfig(reqCtx, uri.TableID, workspaceID, uri.ColumnID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get table column config")
		middleware.HandleError(ctx, err)
		return
	}

	resp := responses.ToColumnConfigResponse(column)
	if !middleware.HasRoleOrAbove(effectiveCallerRole(ctx), models.WorkspaceRoleEditor) {
		resp.ProcessorConfig = responses.RedactHTTPHeaderValues(resp.ProcessorConfig)
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Column configuration retrieved successfully",
		"data":    resp,
	})
}

// columnResponseForCaller hides a column's configuration from a personal access token.
func (h *handler) columnResponseForCaller(ctx *gin.Context, column *models.TableColumn) interface{} {
	resp := responses.ToColumnResponse(column)
	if middleware.IsAgentRequest(ctx) {
		info := h.service.AgentColumnInsights(ctx.Request.Context(), []models.TableColumn{*column})[column.ID]
		return responses.AgentSafeColumn(*resp, info)
	}
	return resp
}
