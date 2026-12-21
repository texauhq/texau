package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== WORKBOOK OPERATIONS ====================

// CreateWorkbook handles POST /api/v1/workbooks
func (h *handler) CreateWorkbook(ctx *gin.Context) {
	var req requests.CreateWorkbookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	req.WorkspaceID = workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	// Default to creating a default table unless explicitly disabled via query param.
	req.CreateDefaultTable = true
	if createDefaultTable, err := strconv.ParseBool(ctx.Query("createDefaultTable")); err == nil {
		req.CreateDefaultTable = createDefaultTable
	}

	// Default to seeding the default table with a column and row unless disabled via query param.
	req.CreateDefaults = true
	if createDefaults, err := strconv.ParseBool(ctx.Query("createDefaults")); err == nil {
		req.CreateDefaults = createDefaults
	}

	wb, err := h.service.CreateWorkbook(ctx.Request.Context(), &req, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create workbook")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"message": "Workbook created successfully", "data": wb})
}

// GetWorkbook handles GET /api/v1/workbooks/:workbookId
func (h *handler) GetWorkbook(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")
	includeTables := ctx.Query("includeTables") == "true"

	var (
		wb  interface{}
		err error
	)
	if includeTables {
		wb, err = h.service.GetWorkbookWithTables(ctx.Request.Context(), uri.WorkbookID, workspaceID, userID)
	} else {
		wb, err = h.service.GetWorkbook(ctx.Request.Context(), uri.WorkbookID, workspaceID, userID)
	}
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workbook")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": wb})
}

// ListWorkspaceWorkbooks handles GET /api/v1/workbooks
func (h *handler) ListWorkspaceWorkbooks(ctx *gin.Context) {
	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")
	var query requests.WorkbookListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.GetWorkspaceWorkbooks(ctx.Request.Context(), workspaceID, userID, query.Page, query.Limit, query.Search, query.SortBy, query.SortOrder, query.IsFavorite)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list workbooks")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"data": result.Workbooks,
		"pagination": gin.H{
			"total": result.Total,
			"page":  result.Page,
			"limit": result.Limit,
		},
	})
}

// UpdateWorkbook handles PATCH /api/v1/workbooks/:workbookId
func (h *handler) UpdateWorkbook(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.UpdateWorkbookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	wb, err := h.service.UpdateWorkbook(ctx.Request.Context(), uri.WorkbookID, workspaceID, &req, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update workbook")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Workbook updated successfully", "data": wb})
}

// BulkDeleteWorkbooks handles DELETE /api/v1/workbooks
func (h *handler) BulkDeleteWorkbooks(ctx *gin.Context) {
	var req requests.BulkDeleteWorkbooksRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)

	if err := h.service.BulkDeleteWorkbooks(ctx.Request.Context(), req.WorkbookIDs, workspaceID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to bulk delete workbooks")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Workbooks deleted successfully"})
}

// ReorderWorkbookTables handles PATCH /api/v1/workbooks/:workbookId/tables/reorder
func (h *handler) ReorderWorkbookTables(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.ReorderWorkbookTablesRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)

	if err := h.service.ReorderWorkbookTables(ctx.Request.Context(), uri.WorkbookID, workspaceID, &req); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to reorder workbook tables")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Tables reordered successfully"})
}

// GetWorkbookGraph handles GET /api/v1/workbooks/:workbookId/graph
func (h *handler) GetWorkbookGraph(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)

	graph, err := h.service.GetWorkbookGraph(ctx.Request.Context(), uri.WorkbookID, workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workbook graph")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": graph})
}

// ==================== TABLE VIEW OPERATIONS ====================

// ListTableViews handles GET /api/v1/tables/:tableId/views
func (h *handler) ListTableViews(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)

	views, err := h.service.ListTableViews(ctx.Request.Context(), uri.TableID, workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list table views")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": views})
}

// CreateTableView handles POST /api/v1/tables/:tableId/views
func (h *handler) CreateTableView(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.CreateTableViewRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	req.WorkspaceID = workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	view, err := h.service.CreateTableView(ctx.Request.Context(), uri.TableID, &req, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create table view")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"message": "View saved successfully", "data": view})
}

// UpdateTableView handles PUT /api/v1/tables/:tableId/views/:viewId
func (h *handler) UpdateTableView(ctx *gin.Context) {
	var uri requests.TableViewURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.UpdateTableViewRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	req.WorkspaceID = workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	view, err := h.service.UpdateTableView(ctx.Request.Context(), uri.TableID, uri.ViewID, &req, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update table view")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "View updated successfully", "data": view})
}

// DeleteTableView handles DELETE /api/v1/tables/:tableId/views/:viewId
func (h *handler) DeleteTableView(ctx *gin.Context) {
	var uri requests.TableViewURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)

	if err := h.service.DeleteTableView(ctx.Request.Context(), uri.TableID, uri.ViewID, workspaceID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete table view")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "View deleted successfully"})
}

// CopyColumnsFromTable handles POST /api/v1/tables/copy-columns-from with an optional
// ?tableId=<uuid> query param:
//   - tableId present — copy the selected columns into that existing table
//   - tableId absent  — create a new table (newTableName required) and copy into it
//
// The workspace is read from the X-Workspace-Id header (not the request body).
func (h *handler) CopyColumnsFromTable(ctx *gin.Context) {
	// tableId is optional: absent means "create a new table" mode.
	targetTableID := ctx.Query("tableId")
	if targetTableID != "" {
		if _, err := uuid.Parse(targetTableID); err != nil {
			middleware.HandleError(ctx, backendErrors.NewValidationError("tableId must be a valid UUID", nil))
			return
		}
	}

	var req requests.CopyColumnsFromTableRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	// WorkspaceID is sourced from the header; any value in the body is ignored (json:"-").
	req.WorkspaceID = workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	table, err := h.service.CopyColumnsFromTable(ctx.Request.Context(), targetTableID, &req, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to copy columns from existing table")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"message": "Columns copied from existing table successfully", "data": table})
}
