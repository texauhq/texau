package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ListWorkbookMembers handles GET /api/v1/workbooks/:workbookId/members
func (h *handler) ListWorkbookMembers(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	actorUserID := ctx.GetString("user_id")
	wsRole := models.WorkspaceRole(ctx.GetString("membership_role"))

	members, err := h.service.ListWorkbookMembers(ctx.Request.Context(), uri.WorkbookID, workspaceID, actorUserID, wsRole)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to list workbook members")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"data": members})
}

// UpsertWorkbookMember handles POST /api/v1/workbooks/:workbookId/members
func (h *handler) UpsertWorkbookMember(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.UpsertWorkbookMemberRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	actorUserID := ctx.GetString("user_id")
	wsRole := models.WorkspaceRole(ctx.GetString("membership_role"))

	member, err := h.service.UpsertWorkbookMember(ctx.Request.Context(), uri.WorkbookID, workspaceID, actorUserID, wsRole, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to upsert workbook member")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Workbook member saved", "data": member})
}

// UpdateWorkbookMemberRole handles PATCH /api/v1/workbooks/:workbookId/members/:userId
func (h *handler) UpdateWorkbookMemberRole(ctx *gin.Context) {
	var uri requests.WorkbookMemberURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.UpdateWorkbookMemberRoleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	actorUserID := ctx.GetString("user_id")
	wsRole := models.WorkspaceRole(ctx.GetString("membership_role"))

	member, err := h.service.UpdateWorkbookMemberRole(ctx.Request.Context(), uri.WorkbookID, workspaceID, actorUserID, wsRole, uri.UserID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update workbook member role")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Workbook member role updated", "data": member})
}

// DeleteWorkbookMember handles DELETE /api/v1/workbooks/:workbookId/members/:userId
func (h *handler) DeleteWorkbookMember(ctx *gin.Context) {
	var uri requests.WorkbookMemberURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	actorUserID := ctx.GetString("user_id")
	wsRole := models.WorkspaceRole(ctx.GetString("membership_role"))

	if err := h.service.DeleteWorkbookMember(ctx.Request.Context(), uri.WorkbookID, workspaceID, actorUserID, wsRole, uri.UserID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete workbook member")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"message": "Workbook member removed"})
}

// CloneWorkbook handles POST /api/v1/workbooks/:workbookId/clone
func (h *handler) CloneWorkbook(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.CloneWorkbookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")
	wsRole := models.WorkspaceRole(ctx.GetString("membership_role"))

	wb, err := h.service.CloneWorkbook(ctx.Request.Context(), uri.WorkbookID, workspaceID, userID, wsRole, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to clone workbook")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"message": "Workbook cloned successfully", "data": wb})
}

// HandoverWorkbook handles POST /api/v1/workbooks/:workbookId/handover
func (h *handler) HandoverWorkbook(ctx *gin.Context) {
	var uri requests.WorkbookURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	var req requests.HandoverWorkbookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	workspaceID := workspaceIDFromContext(ctx)
	userID := ctx.GetString("user_id")
	wsRole := models.WorkspaceRole(ctx.GetString("membership_role"))

	wb, err := h.service.HandoverWorkbook(ctx.Request.Context(), uri.WorkbookID, workspaceID, userID, wsRole, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to hand over workbook")
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"message": "Workbook handed over successfully", "data": wb})
}
