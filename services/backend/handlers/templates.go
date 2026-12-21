package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// ==================== TEMPLATE OPERATIONS ====================

// GetTemplates handles GET /api/v1/templates
func (h *handler) GetTemplates(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var req requests.GetTemplatesRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	// A personal access token gets ids and names only: full templates carry node and graph
	// configuration that was not reviewed for secrets.
	if middleware.IsAgentRequest(ctx) {
		req.Minimal = true
	}

	// The workspace is sourced from the membership middleware; any value in the query is
	// ignored. The admin listing runs without that middleware and keeps its own filter.
	reqCtx := ctx.Request.Context()
	if workspaceID := ctx.GetString("workspace_id"); workspaceID != "" {
		if req.WorkspaceID != "" {
			req.WorkspaceID = workspaceID
		}
		reqCtx = context.WithValue(reqCtx, contextkeys.WorkspaceID, workspaceID)
	}
	response, err := h.service.GetTemplates(reqCtx, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get templates")
		middleware.HandleError(ctx, err)
		return
	}

	if req.Minimal {
		minimalData := make([]map[string]interface{}, len(response.Data))
		for i, template := range response.Data {
			minimalData[i] = map[string]interface{}{
				"id":           template.ID,
				"templateName": template.TemplateName,
			}
		}

		ctx.JSON(http.StatusOK, map[string]interface{}{
			"data": minimalData,
			"pagination": map[string]interface{}{
				"total":      response.Pagination.Total,
				"page":       response.Pagination.Page,
				"limit":      response.Pagination.Limit,
				"totalPages": response.Pagination.TotalPages,
			},
		})
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// GetTemplate handles GET /api/v1/templates/:id
func (h *handler) GetTemplate(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// WorkspaceID is sourced from the membership middleware; any value in the query is ignored
	workspaceID := ctx.GetString("workspace_id")

	// Get template
	response, err := h.service.GetTemplateByID(ctx.Request.Context(), userID, workspaceID, uri.TemplateID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get template")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// GetTemplateForAdmin handles GET /api/v1/admin/templates/:id
func (h *handler) GetTemplateForAdmin(ctx *gin.Context) {
	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get template (admin is not scoped to a workspace and needs no userID validation)
	response, err := h.service.GetTemplateByID(ctx.Request.Context(), "", "", uri.TemplateID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get template for admin")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// UpdateTemplateMetadata handles PATCH /api/v1/admin/templates/:id
func (h *handler) UpdateTemplateMetadata(ctx *gin.Context) {
	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.UpdateTemplateMetadataRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}

	// Update template metadata (no user validation required for admin)
	response, err := h.service.UpdateTemplateMetadata(ctx.Request.Context(), "", uri.TemplateID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update template metadata")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// GetTemplatePreview handles GET /api/v1/templates/:id/preview
func (h *handler) GetTemplatePreview(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Get template preview
	response, err := h.service.GetTemplatePreview(ctx.Request.Context(), userID, ctx.GetString("workspace_id"), uri.TemplateID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get template preview")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// CloneTemplate handles POST /api/v1/templates/:id/clone
func (h *handler) CloneTemplate(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.CloneTemplateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}

	// WorkspaceID is sourced from the membership middleware; any value in the body is ignored
	req.WorkspaceID = ctx.GetString("workspace_id")

	// Use longer timeout for clone operation (60s) to handle:
	// - Remote Redis cache lookups (~300-600ms per action/package)
	// - Complex template validation
	// - SQL generation with multiple waterfall expansions
	// - Transaction execution
	// NOTE: Using context.Background() instead of ctx.Request.Context() to avoid
	// parent context cancellation (likely from load balancer/frontend 10s timeout)

	response, err := h.service.CloneTemplateToWorkflow(ctx.Request.Context(), userID, uri.TemplateID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to clone template")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// CreateTemplate handles POST /api/v1/templates
func (h *handler) CreateTemplate(ctx *gin.Context) {
	userID := ctx.GetString("user_id")
	orgID := ctx.GetString("organization_id")

	var req requests.CreateTemplateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}

	// WorkspaceID is sourced from the membership middleware; any value in the body is ignored
	req.WorkspaceID = ctx.GetString("workspace_id")

	// Create template with preview
	response, err := h.service.CreateTemplateWithPreview(ctx.Request.Context(), userID, orgID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create template with preview")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// RefreshTemplatePreview handles POST /api/v1/templates/:id/refresh-preview
func (h *handler) RefreshTemplatePreview(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var req requests.RefreshTemplatePreviewRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}

	// Perform custom validation
	if err := req.Validate(); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	// Pass the middleware-validated workspace ID via context so the service can enforce tenancy
	reqCtx := ctx.Request.Context()
	if workspaceID := ctx.GetString("workspace_id"); workspaceID != "" {
		reqCtx = context.WithValue(reqCtx, contextkeys.WorkspaceID, workspaceID)
	}

	// Refresh template preview
	response, err := h.service.RefreshTemplatePreview(reqCtx, userID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to refresh template preview")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, response)
}

// SaveTableAsTemplate handles POST /api/v1/tables/:tableId/save-as-template
func (h *handler) SaveTableAsTemplate(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.TableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	var req requests.SaveTableAsTemplateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}

	// Get workspace ID from header
	workspaceID := workspaceIDFromContext(ctx)
	organizationID := ctx.GetString("organization_id")

	// Save table as template
	response, err := h.service.SaveTableAsTemplate(ctx.Request.Context(), userID, workspaceID, organizationID, uri.TableID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to save table as template")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, response)
}
func (h *handler) DeleteTemplate(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	// WorkspaceID is sourced from the membership middleware; the raw header is ignored
	workspaceID := ctx.GetString("workspace_id")
	// Delete template
	err := h.service.DeleteTemplate(ctx.Request.Context(), userID, uri.TemplateID, workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete template")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "template deleted successfully"})
}
