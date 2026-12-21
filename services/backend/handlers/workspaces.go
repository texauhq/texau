package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// ==================== WORKSPACE CRUD OPERATIONS ====================

func (h *handler) CreateWorkspace(ctx *gin.Context) {
	userID := ctx.GetString("user_id")
	userEmail := ctx.GetString("user_email")

	var req requests.CreateWorkspaceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.CreateWorkspace(ctx.Request.Context(), userID, userEmail, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to create workspace")
		middleware.HandleError(ctx, err)
		return
	}

	// Build response
	response := gin.H{
		"data":    result.Workspace,
		"message": "Workspace Created Successfully",
	}

	ctx.JSON(http.StatusCreated, response)
}

func (h *handler) GetUserWorkspaces(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	workspaces, err := h.service.GetUserWorkspaces(ctx.Request.Context(), userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get user workspaces")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Workspaces Fetched Successfully",
		"data":    workspaces,
	})
}

// GetWorkspacePricing returns the pricing model for a workspace. Owner decision: every
// workspace reports the legacy model until v3 pricing goes live (see responses.V3FreePricing).
func (h *handler) GetWorkspacePricing(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, responses.LegacyPricing())
}

// CheckWorkspaceSlug answers GET /workspaces/slug-check?slug= with {available} and, when the
// slug is not available, reason: invalid, reserved or taken.
func (h *handler) CheckWorkspaceSlug(ctx *gin.Context) {
	reason, err := h.service.WorkspaceSlugStatus(ctx.Request.Context(), ctx.Query("slug"))
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to check workspace slug")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check slug"})
		return
	}
	if reason != "" {
		ctx.JSON(http.StatusOK, gin.H{"available": false, "reason": reason})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"available": true})
}

func (h *handler) GetWorkspaceByID(ctx *gin.Context) {
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	// Get role from guard context
	roleStr := ctx.GetString("membership_role")
	role := models.WorkspaceRole(roleStr)

	workspace, err := h.service.GetWorkspaceByIDOnly(ctx.Request.Context(), uri.WorkspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workspace")
		middleware.HandleError(ctx, err)
		return
	}

	// Opening a workspace fetches it; that is the "lastOpened" shown on the workspace picker.
	h.service.RecordWorkspaceOpened(ctx.Request.Context(), ctx.GetString("user_id"), uri.WorkspaceID)

	response := responses.ToWorkspaceResponse(workspace, &role)
	ctx.JSON(http.StatusOK, gin.H{
		"message": "Workspace fetched Successfully",
		"data":    response,
	})
}

// GetMilestoneProgress handles GET /api/v1/workspaces/progress-milestone
func (h *handler) GetMilestoneProgress(ctx *gin.Context) {
	// Get workspace ID from header
	workspaceID := workspaceIDFromContext(ctx)
	if workspaceID == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"message": "Workspace ID is required in header",
		})
		return
	}

	// Fetch milestone progress
	progress, err := h.service.GetMilestoneProgress(ctx.Request.Context(), workspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get milestone progress")
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"message": "Failed to get milestone progress",
		})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Milestone progress fetched successfully",
		"data":    progress,
	})
}

func (h *handler) UpdateWorkspace(ctx *gin.Context) {
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	var req requests.UpdateWorkspaceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	workspace, err := h.service.UpdateWorkspace(ctx.Request.Context(), uri.WorkspaceID, &req)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update workspace")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"data": workspace, "message": "Workspace Updated Successfully"})
}

func (h *handler) DeleteWorkspace(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	if err := h.service.DeleteWorkspace(ctx.Request.Context(), uri.WorkspaceID, userID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete workspace")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Workspace deleted successfully"})
}

// ==================== WORKSPACE MEMBER/INVITE OPERATIONS ====================

func (h *handler) InviteUserToWorkspace(ctx *gin.Context) {
	userID := ctx.GetString("user_id")
	userEmail := ctx.GetString("user_email")

	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	var req requests.InviteUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	created, err := h.service.InviteUserToWorkspace(ctx.Request.Context(), uri.WorkspaceID, &req, userID, userEmail)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to invite user")
		middleware.HandleError(ctx, err)
		return
	}

	body := gin.H{"message": "Invitation sent successfully"}
	if created != nil && created.InviteLink != "" {
		body["inviteLink"] = created.InviteLink
	}
	ctx.JSON(http.StatusCreated, body)
}

func (h *handler) GetWorkspaceInvites(ctx *gin.Context) {
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	invites, err := h.service.GetWorkspaceInvites(ctx.Request.Context(), uri.WorkspaceID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workspace invites")
		middleware.HandleError(ctx, err)
		return
	}

	result := make([]*responses.WorkspaceInviteResponse, 0, len(invites))
	for _, invite := range invites {
		inviteResponse := responses.ToWorkspaceInviteResponse(&invite)
		result = append(result, inviteResponse)
	}

	ctx.JSON(http.StatusOK, gin.H{"data": result, "message": "Workspace Invites Fetched Successfully"})
}

func (h *handler) JoinWorkspace(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	if err := h.service.JoinWorkspace(ctx.Request.Context(), uri.WorkspaceID, userID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to join workspace")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Successfully joined workspace"})
}

func (h *handler) AcceptInvite(ctx *gin.Context) {
	userID := ctx.GetString("user_id")
	userEmail := ctx.GetString("user_email")

	_, inviteID, ok := h.bindInviteRef(ctx)
	if !ok {
		return
	}

	if err := h.service.AcceptInvite(ctx.Request.Context(), inviteID, userID, userEmail); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to accept invite")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Invite accepted successfully"})
}

func (h *handler) DeclineInvite(ctx *gin.Context) {
	userEmail := ctx.GetString("user_email")

	_, inviteID, ok := h.bindInviteRef(ctx)
	if !ok {
		return
	}

	if err := h.service.DeclineInvite(ctx.Request.Context(), inviteID, userEmail); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to decline invite")
		middleware.HandleError(ctx, err)
		return
	}

	// The decline already happened; a failed undo token only costs the Undo button.
	var undoToken *string
	if token, err := h.service.IssueInviteDeclineUndoToken(ctx.Request.Context(), ctx.GetString("user_id"), inviteID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to issue invite decline undo token")
	} else {
		undoToken = &token
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Invite declined successfully", "ok": true, "undoToken": undoToken})
}

// bindInviteRef reads workspaceId and inviteId. Hosted invite ids must be UUIDs.
// Local mode also accepts the 32-byte hex acceptance secret. A bad value keeps
// the hosted 400 message.
func (h *handler) bindInviteRef(ctx *gin.Context) (string, string, bool) {
	workspaceID := ctx.Param("workspaceId")
	inviteID := ctx.Param("inviteId")
	if _, err := uuid.Parse(workspaceID); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and inviteId must be valid UUIDs"})
		return "", "", false
	}
	if _, err := uuid.Parse(inviteID); err != nil {
		local := h.config != nil && h.config.Features.AuthProvider == edition.AuthProviderLocal
		if !local || len(inviteID) != 64 {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and inviteId must be valid UUIDs"})
			return "", "", false
		}
	}
	return workspaceID, inviteID, true
}

// LookupInvite is the public GET /invites/:token. The token is the invite ID from the email link.
func (h *handler) LookupInvite(ctx *gin.Context) {
	invite, err := h.service.LookupInvite(ctx.Request.Context(), ctx.Param("token"))
	if err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, invite)
}

// UndoInviteDecline is POST /invites/undo {undoToken}: it puts the declined invite back to pending.
func (h *handler) UndoInviteDecline(ctx *gin.Context) {
	var req requests.UndoRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "undoToken is required"})
		return
	}
	if err := h.service.UndoInviteDecline(ctx.Request.Context(), ctx.GetString("user_id"), req.UndoToken); err != nil {
		middleware.HandleError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *handler) CancelInvite(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.WorkspaceInviteURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and inviteId must be valid UUIDs"})
		return
	}

	if err := h.service.CancelInvite(ctx.Request.Context(), uri.WorkspaceID, uri.InviteID, userID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to cancel invite")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Invite canceled successfully"})
}

// RegenerateInviteLink handles POST /workspaces/:workspaceId/invites/:inviteId/link. It
// replaces the invite's acceptance token and returns the new link, without sending any email.
func (h *handler) RegenerateInviteLink(ctx *gin.Context) {
	var uri requests.WorkspaceInviteURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and inviteId must be valid UUIDs"})
		return
	}

	created, err := h.service.RegenerateInviteLink(ctx.Request.Context(), uri.WorkspaceID, uri.InviteID, ctx.GetString("user_id"))
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to regenerate invite link")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, created)
}

func (h *handler) GetWorkspaceMembers(ctx *gin.Context) {
	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	var query requests.PaginationQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.GetWorkspaceMembers(ctx.Request.Context(), uri.WorkspaceID, query.Page, query.Limit, query.Search)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workspace members")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, result)
}

func (h *handler) UpdateMemberRole(ctx *gin.Context) {
	var uri requests.WorkspaceMemberURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and memberId must be valid UUIDs"})
		return
	}

	var req requests.UpdateMemberRoleRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	userID := ctx.GetString("user_id")
	member, err := h.service.UpdateMemberRole(ctx.Request.Context(), uri.WorkspaceID, uri.MemberID, req.Role, userID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to update member role")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, member)
}

func (h *handler) RemoveMember(ctx *gin.Context) {
	var uri requests.WorkspaceMemberURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and memberId must be valid UUIDs"})
		return
	}

	if err := h.service.RemoveMember(ctx.Request.Context(), uri.WorkspaceID, uri.MemberID); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to remove member")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "Member removed successfully"})
}

// ==================== WORKSPACE TABLE OPERATIONS ====================

func (h *handler) GetWorkspaceTables(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.WorkspaceURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId must be a valid UUID"})
		return
	}

	var query requests.GetWorkspaceTablesQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		middleware.HandleError(ctx, err)
		return
	}

	result, err := h.service.GetWorkspaceTables(ctx.Request.Context(), uri.WorkspaceID, query.Page, query.Limit, userID, query.Search, query.WorkbookID, query.SortBy, query.SortOrder)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to get workspace tables")
		middleware.HandleError(ctx, err)
		return
	}

	// A personal access token sees the schema only (see responses.AgentSafeTable). Anything
	// but the expected shape is refused rather than passed through unfiltered.
	if middleware.IsAgentRequest(ctx) {
		tables, ok := result["data"].([]*responses.TableResponse)
		if !ok {
			ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to get workspace tables"})
			return
		}
		safe := make([]*responses.AgentTableResponse, len(tables))
		for i, t := range tables {
			if t == nil {
				continue
			}
			infos := h.service.AgentColumnInsights(ctx.Request.Context(), columnsFromResponses(t.Columns))
			safe[i] = responses.AgentSafeTable(t, infos)
		}
		filtered := make(map[string]interface{}, len(result))
		for k, v := range result {
			filtered[k] = v
		}
		filtered["data"] = safe
		result = filtered
	}

	ctx.JSON(http.StatusOK, result)
}

func (h *handler) DeleteTableFromWorkspace(ctx *gin.Context) {
	userID := ctx.GetString("user_id")

	var uri requests.WorkspaceTableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and tableId must be valid UUIDs"})
		return
	}

	var req requests.DeleteTableRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		// If no body provided, default to soft delete
		req.Hard = false
	}

	result, err := h.service.DeleteTableFromWorkspace(ctx.Request.Context(), uri.WorkspaceID, uri.TableID, userID, req.Hard)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete table")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, result)
}

func (h *handler) DeleteTableColumnFromWorkspace(ctx *gin.Context) {
	var uri requests.WorkspaceTableColumnURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId, tableId, and columnId must be valid UUIDs"})
		return
	}

	// Parse query parameter for deletion mode
	var query requests.DeleteColumnQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid query parameter: mode, if provided, must be 'cascade' or 'parent-only'"})
		return
	}
	// Pass userID through context for table update tracking
	userID := ctx.GetString("user_id")
	reqCtx := context.WithValue(ctx.Request.Context(), contextkeys.UserID, userID)

	_, err := h.service.DeleteTableColumnFromWorkspace(reqCtx, uri.WorkspaceID, uri.TableID, uri.ColumnID, query.Mode)
	if err != nil {
		// Check if it's a structured column deletion error
		if colErr, ok := err.(*services.ColumnDeletionError); ok {
			h.logger.WithError(ctx.Request.Context(), err).Warn("Column deletion blocked")

			// Map error code to HTTP status
			statusCode := http.StatusBadRequest
			switch colErr.Code {
			case services.ErrorCodeColumnNotFound:
				statusCode = http.StatusNotFound
			case services.ErrorCodeColumnHasDependencies:
				statusCode = http.StatusConflict
			case services.ErrorCodeColumnHasTriggers:
				statusCode = http.StatusConflict
			case services.ErrorCodeLastActionInWaterfall:
				statusCode = http.StatusConflict
			}

			// Convert dependencies to response format
			var deps []responses.ColumnDependencyInfo
			for _, dep := range colErr.DependentColumns {
				deps = append(deps, responses.ColumnDependencyInfo{
					ColumnID:       dep.ColumnID,
					ColumnName:     dep.ColumnName,
					DisplayName:    dep.DisplayName,
					DependencyType: dep.DependencyType,
					WaterfallGroup: dep.WaterfallGroup,
				})
			}

			errorResponse := responses.DeleteColumnErrorResponse{
				Success:          false,
				Message:          colErr.Message,
				Code:             string(colErr.Code),
				ColumnID:         colErr.ColumnID,
				ColumnName:       colErr.ColumnName,
				DependentColumns: deps,
				WaterfallGroups:  colErr.WaterfallGroups,
			}

			ctx.JSON(statusCode, errorResponse)
			return
		}

		// Generic error
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete table column")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "Column deleted successfully",
	})
}

func (h *handler) RestoreTableInWorkspace(ctx *gin.Context) {
	var uri requests.WorkspaceTableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and tableId must be valid UUIDs"})
		return
	}

	table, err := h.service.RestoreTableInWorkspace(ctx.Request.Context(), uri.WorkspaceID, uri.TableID)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to restore table")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, h.toTableResponseForCaller(ctx, table))
}

func (h *handler) DeleteTableRowsFromWorkspace(ctx *gin.Context) {
	var uri requests.WorkspaceTableURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId and tableId must be valid UUIDs"})
		return
	}

	var req requests.DeleteRowsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		handleValidationError(ctx, err)
		return
	}

	sel, err := req.ToSelection()
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	result, err := h.service.DeleteTableRowsFromWorkspace(ctx.Request.Context(), uri.WorkspaceID, uri.TableID, sel)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to delete table rows")
		middleware.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, result)
}

// columnsFromResponses rebuilds the column fields the agent column policy reads from column
// responses. Masked header values do not matter: the policy looks at which keys are present.
func columnsFromResponses(cols []responses.ColumnResponse) []models.TableColumn {
	out := make([]models.TableColumn, 0, len(cols))
	for _, c := range cols {
		col := models.TableColumn{
			ID: c.ID, ColumnType: c.ColumnType, ColumnOrder: c.ColumnOrder, ActionID: c.ActionID,
			WebhookConfigID: c.WebhookConfigID, ParentColumnID: c.ParentColumnID, WaterfallGroupID: c.WaterfallGroupID,
		}
		if c.ProcessorConfig != nil {
			col.ProcessorConfig = c.ProcessorConfig
		}
		if c.DerivedConfig != nil {
			col.DerivedConfig = c.DerivedConfig
		}
		if c.DatasourceConfig != nil {
			col.DatasourceConfig = c.DatasourceConfig
		}
		if c.OutConfig != nil {
			col.OutConfig = c.OutConfig
		}
		out = append(out, col)
	}
	return out
}
