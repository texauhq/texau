package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// ==================== WATERFALL TEMPLATE OPERATIONS ====================

// GetWaterfallTemplates handles GET /api/v1/waterfall-templates
func (h *handler) GetWaterfallTemplates(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var req requests.GetWaterfallTemplatesRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	// tags uses comma-separated format: ?tags=a,b,c
	if tagsStr := ctx.Query("tags"); tagsStr != "" {
		req.Tags = strings.Split(tagsStr, ",")
		for i := range req.Tags {
			req.Tags[i] = strings.TrimSpace(req.Tags[i])
		}
	}

	reqCtx := ctx.Request.Context()
	if workspaceID := ctx.GetString("workspace_id"); workspaceID != "" {
		reqCtx = context.WithValue(reqCtx, contextkeys.WorkspaceID, workspaceID)
	}

	response, err := h.service.GetWaterfallTemplates(reqCtx, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get waterfall templates")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// GetWaterfallTemplate handles GET /api/v1/waterfall-templates/:id
func (h *handler) GetWaterfallTemplate(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.WaterfallTemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	reqCtx := ctx.Request.Context()
	if workspaceID := ctx.GetString("workspace_id"); workspaceID != "" {
		reqCtx = context.WithValue(reqCtx, contextkeys.WorkspaceID, workspaceID)
	}

	// Get waterfall template
	response, err := h.service.GetWaterfallTemplateByID(reqCtx, userID, uri.TemplateID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get waterfall template")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// ==================== WATERFALL GROUP OPERATIONS ====================

// CreateWaterfallGroup handles POST /api/v1/tables/:tableId/waterfall-groups
func (h *handler) CreateWaterfallGroup(ctx *gin.Context) {
	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.CreateWaterfallGroupRequest
	if err := bindJSONRejectingDuplicateKeys(ctx, &req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	response, err := h.service.CreateWaterfallGroup(callerAuthContext(ctx), uri.TableID, workspaceID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create waterfall group")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Waterfall group created successfully",
		"data":    response,
	})
}

// GetWaterfallGroup handles GET /api/v1/tables/:tableId/waterfall-groups/:groupId
func (h *handler) GetWaterfallGroup(ctx *gin.Context) {
	var uri requests.WaterfallGroupURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	response, err := h.service.GetWaterfallGroupByID(ctx.Request.Context(), uri.TableID, workspaceID, uri.GroupID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get waterfall group")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Waterfall group retrieved successfully",
		"data":    response,
	})
}

// UpdateWaterfallGroup handles PATCH /api/v1/tables/:tableId/waterfall-groups/:groupId
func (h *handler) UpdateWaterfallGroup(ctx *gin.Context) {
	var uri requests.WaterfallGroupURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.UpdateWaterfallGroupRequest
	if err := bindJSONRejectingDuplicateKeys(ctx, &req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	response, err := h.service.UpdateWaterfallGroup(callerAuthContext(ctx), uri.TableID, workspaceID, uri.GroupID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update waterfall group")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Waterfall group updated successfully",
		"data":    response,
	})
}

// DeleteWaterfallGroup handles DELETE /api/v1/tables/:tableId/waterfall-groups/:groupId
func (h *handler) DeleteWaterfallGroup(ctx *gin.Context) {
	var uri requests.WaterfallGroupURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var query requests.DeleteWaterfallGroupQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)

	if err := h.service.DeleteWaterfallGroup(ctx.Request.Context(), uri.TableID, workspaceID, uri.GroupID, query.Force); err != nil {
		if depErr, ok := err.(*services.WaterfallGroupDependencyError); ok {
			h.logger.WithError(ctx.Request.Context(), err).Warn("Waterfall group deletion blocked by external dependencies")
			deps := make([]responses.ColumnDependencyInfo, 0, len(depErr.Dependencies))
			for _, d := range depErr.Dependencies {
				deps = append(deps, responses.ColumnDependencyInfo{
					ColumnID:       d.ColumnID,
					ColumnName:     d.ColumnName,
					DisplayName:    d.DisplayName,
					DependencyType: d.DependencyType,
					WaterfallGroup: d.WaterfallGroup,
				})
			}
			ctx.JSON(http.StatusConflict, responses.DeleteColumnErrorResponse{
				Success:          false,
				Message:          depErr.Error(),
				Code:             string(services.ErrorCodeColumnHasDependencies),
				ColumnID:         depErr.GroupID,
				ColumnName:       depErr.GroupName,
				DependentColumns: deps,
			})
			return
		}
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete waterfall group")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Waterfall group deleted successfully",
	})
}

// SaveWaterfallAsTemplate handles POST /api/v1/tables/:tableId/waterfall-groups/:groupId/save-as-template
func (h *handler) SaveWaterfallAsTemplate(ctx *gin.Context) {
	var uri requests.SaveWaterfallAsTemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.SaveWaterfallAsTemplateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")

	orgId := ctx.GetString("organization_id")

	response, err := h.service.SaveWaterfallAsTemplate(ctx.Request.Context(), uri.TableID, workspaceID, uri.GroupID, userID, orgId, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to save waterfall as template")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, gin.H{
		"message": "Waterfall template created successfully",
		"data":    response,
	})
}
