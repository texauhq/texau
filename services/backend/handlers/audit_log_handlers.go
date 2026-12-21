package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

// ==================== AUDIT LOG OPERATIONS ====================

// GetAuditLogs retrieves audit logs with filtering and pagination support
func (h *handler) GetAuditLogs(ctx *gin.Context) {
	authorizedWorkspaceID := ctx.GetString("workspace_id")
	pathWorkspaceID := ctx.Param("workspaceId")
	if strings.TrimSpace(pathWorkspaceID) == "" || pathWorkspaceID != authorizedWorkspaceID {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "A matching workspace ID is required"})
		return
	}
	var req requests.GetAuditLogsRequest

	// 1. Bind Query Parameters to Request Struct
	if err := ctx.ShouldBindQuery(&req); err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Warn("Audit log validation failed")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 2. Handle Pagination (Responsibility of the Handler)
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 100 {
		req.Limit = 20
	}
	offset := (req.Page - 1) * req.Limit

	// 3. Map Request fields to Filter Map
	// Using only the fields present in the AuditLogResponse
	filters := map[string]interface{}{
		"id":                req.ID,
		"eventType":         req.EventType,
		"affectedUserId":    req.AffectedUserID,
		"affectedUserEmail": req.AffectedUserEmail,
		"initiatedByUserId": req.InitiatedByUserID,
		"organizationId":    req.OrganizationID,
		"workspaceId":       authorizedWorkspaceID,
		"message":           req.Message,
		"status":            req.Status,
		"source":            req.Source,
		"sourceIp":          req.SourceIP,
	}
	// A filter on the affected user must not match invite rows for a non-admin: the row count
	// alone would confirm who was invited.
	isAdmin := middleware.HasRoleOrAbove(models.WorkspaceRole(ctx.GetString("membership_role")), models.WorkspaceRoleAdmin)
	if !isAdmin && (req.AffectedUserEmail != "" || req.AffectedUserID != "") {
		filters["excludeEventTypes"] = inviteAuditEventTypes
	}

	// 4. Call Service Layer
	logs, total, err := h.service.GetAuditLogs(
		ctx.Request.Context(),
		filters,
		req.Limit,
		offset,
	)

	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to fetch audit logs from service")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}

	// 5. Build Standardized Response
	if !isAdmin {
		redactInviteAuditLogs(logs)
	}
	writeAuditLogPage(ctx, logs, total, req.Page, req.Limit)
}

// inviteAuditEventTypes are the audit rows that name an invitee.
var inviteAuditEventTypes = []string{models.EventTypeWorkspaceMemberInvited, models.EventTypeWorkspaceInviteLinkRegenerated}

// redactInviteAuditLogs removes the invitee's email and user id and the invite token from
// invite audit rows, in place. Viewers and editors may read audit logs but must not see who
// was invited or the hosted invite id, which is the accept token. Details written as a map
// are copied first.
func redactInviteAuditLogs(logs []models.AuditLog) {
	for i := range logs {
		l := &logs[i]
		if !slices.Contains(inviteAuditEventTypes, l.EventType) {
			continue
		}
		l.AffectedUserEmail = nil
		l.AffectedUserID = nil
		msg := "A member was invited to the workspace"
		if l.EventType == models.EventTypeWorkspaceInviteLinkRegenerated {
			msg = "An invite link was regenerated"
		}
		l.Message = &msg
		var details map[string]interface{}
		switch d := l.Details.(type) {
		case []byte:
			_ = json.Unmarshal(d, &details)
		case map[string]interface{}:
			details = d
		}
		redacted := make(map[string]interface{}, len(details))
		for k, v := range details {
			if k != "InviteID" && k != "InviteeEmail" {
				redacted[k] = v
			}
		}
		// ToAuditLogResponse reads details as raw JSON bytes.
		l.Details, _ = json.Marshal(redacted)
	}
}

// writeAuditLogPage writes one page of audit rows in the pagination envelope shared by the
// workspace and admin audit-log endpoints.
func writeAuditLogPage(ctx *gin.Context, logs []models.AuditLog, total, page, limit int) {
	result := make([]*responses.AuditLogResponse, 0, len(logs))
	for i := range logs {
		result = append(result, responses.ToAuditLogResponse(&logs[i]))
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	ctx.JSON(http.StatusOK, responses.PaginatedResponse{
		Data:    result,
		Message: "Audit logs fetched successfully",
		Pagination: responses.PaginationInfo{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	})
}

const (
	adminAuditLogDefaultLimit = 50
	adminAuditLogMaxLimit     = 200
)

// AdminListAuditLogs handles GET /api/v1/admin/audit-logs. It lists every audit row, newest
// first, including rows that carry no workspace, which the workspace endpoint cannot reach.
func (h *handler) AdminListAuditLogs(ctx *gin.Context) {
	var req requests.AdminAuditLogsRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	from, err := parseAuditTime(req.From)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "from must be an RFC 3339 timestamp"})
		return
	}
	to, err := parseAuditTime(req.To)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "to must be an RFC 3339 timestamp"})
		return
	}

	page := req.Page
	if page < 1 {
		page = 1
	}
	limit := req.Limit
	if limit < 1 {
		limit = adminAuditLogDefaultLimit
	}
	if limit > adminAuditLogMaxLimit {
		limit = adminAuditLogMaxLimit
	}

	filters := map[string]interface{}{
		"eventType":          req.Action,
		"userId":             req.UserID,
		"workspaceId":        req.WorkspaceID,
		"allowAllWorkspaces": true,
	}
	if from != nil {
		filters["createdFrom"] = *from
	}
	if to != nil {
		filters["createdTo"] = *to
	}

	logs, total, err := h.service.GetAuditLogs(ctx.Request.Context(), filters, limit, (page-1)*limit)
	if err != nil {
		h.logger.WithError(ctx.Request.Context(), err).Error("Failed to fetch admin audit logs")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}
	writeAuditLogPage(ctx, logs, total, page, limit)
}

// parseAuditTime parses an optional RFC 3339 query value; an empty value yields nil.
func parseAuditTime(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, fmt.Errorf("parse audit time: %w", err)
	}
	return &t, nil
}
