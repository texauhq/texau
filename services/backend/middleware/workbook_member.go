package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"gorm.io/gorm"
)

// WorkbookMember validates per-workbook RBAC membership when explicit WorkbookMember rows exist,
// falling back to the caller's workspace role for unrestricted workbooks.
type WorkbookMember struct {
	repo   data.RepositoryManager
	logger *clients.Logger
}

// NewWorkbookMember creates a new workbook member middleware.
func NewWorkbookMember(repo data.RepositoryManager, logger *clients.Logger) *WorkbookMember {
	return &WorkbookMember{
		repo:   repo,
		logger: logger,
	}
}

// RequireRole enforces at least minRole on the target :workbookId.
func (m *WorkbookMember) RequireRole(minRole models.WorkspaceRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		workbookID := c.Param("workbookId")
		if workbookID == "" {
			abortWorkbookForbidden(c, "Workbook ID is required")
			return
		}
		m.enforceWorkbookRole(c, workbookID, minRole)
	}
}

// RequireTableRole enforces at least minRole on the table's parent workbook (if the table belongs
// to a workbook), or falls back to the caller's workspace role for standalone tables.
func (m *WorkbookMember) RequireTableRole(minRole models.WorkspaceRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		tableID := c.Param("tableId")
		workspaceID := c.GetString("workspace_id")
		wsRole := models.WorkspaceRole(c.GetString("membership_role"))
		if c.GetString("user_id") == "" || wsRole == "" {
			abortWorkbookForbidden(c, "Workspace membership is required")
			return
		}

		if tableID != "" && m.repo != nil {
			tbl, err := m.repo.GetTableByID(c.Request.Context(), tableID, workspaceID)
			if errors.Is(err, data.ErrTableNotFound) {
				HandleError(c, backenderr.NewNotFoundError("table not found"))
				c.Abort()
				return
			}
			if err != nil {
				if m.logger != nil {
					m.logger.WithError(c.Request.Context(), err).Warn("Failed to resolve table for workbook RBAC")
				}
				abortWorkbookForbidden(c, "You don’t have permission to perform this action in this workspace.")
				return
			}
			if tbl != nil && tbl.WorkbookID != nil && *tbl.WorkbookID != "" {
				m.enforceWorkbookRole(c, *tbl.WorkbookID, minRole)
				return
			}
		}

		if !HasRoleOrAbove(wsRole, minRole) {
			abortWorkbookForbidden(c, "You don’t have permission to perform this action in this workspace.")
			return
		}
		c.Next()
	}
}

func (m *WorkbookMember) enforceWorkbookRole(c *gin.Context, workbookID string, minRole models.WorkspaceRole) {
	userID := c.GetString("user_id")
	if userID == "" {
		abortWorkbookForbidden(c, "Unauthorized")
		return
	}
	workspaceID := c.GetString("workspace_id")
	if workspaceID == "" {
		abortWorkbookForbidden(c, "Workspace ID is required")
		return
	}
	wsRole := models.WorkspaceRole(c.GetString("membership_role"))
	if wsRole == "" {
		abortWorkbookForbidden(c, "Workspace membership is required")
		return
	}

	effectiveRole, notFound, ok := m.resolveEffectiveRole(c.Request.Context(), workbookID, workspaceID, userID, wsRole)
	if notFound {
		HandleError(c, backenderr.NewNotFoundError("workbook not found"))
		c.Abort()
		return
	}
	if !ok {
		abortWorkbookForbidden(c, "You’re not a member of this workbook, so you can’t perform this action.")
		return
	}

	if !HasRoleOrAbove(effectiveRole, minRole) {
		abortWorkbookForbidden(c, "You don’t have permission to perform this action on this workbook.")
		return
	}

	c.Set("workbook_role", string(effectiveRole))
	c.Next()
}

func (m *WorkbookMember) resolveEffectiveRole(
	ctx context.Context,
	workbookID, workspaceID, userID string,
	wsRole models.WorkspaceRole,
) (models.WorkspaceRole, bool, bool) {
	if m.repo == nil {
		return wsRole, false, true
	}
	// Bind workbookID to workspaceID so cross-workspace workbook IDs cannot be probed
	// (a foreign-workspace ID and a deleted/non-existent ID both return ErrRecordNotFound -> 404).
	wb, err := m.repo.GetWorkbookByID(ctx, workbookID, workspaceID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", true, false
	}
	if err != nil || wb == nil {
		return "", false, false
	}

	// Workspace OWNER and ADMIN always retain their workspace role.
	if wsRole == models.WorkspaceRoleOwner || wsRole == models.WorkspaceRoleAdmin {
		return wsRole, false, true
	}

	member, err := m.repo.GetWorkbookMember(ctx, workbookID, userID)
	if err != nil {
		m.logger.WithError(ctx, err).Warn("Failed to query workbook membership")
		return "", false, false
	}
	if member != nil {
		return member.Role, false, true
	}

	count, err := m.repo.CountWorkbookMembers(ctx, workbookID)
	if err != nil || count > 0 {
		return "", false, false
	}
	return wsRole, false, true
}

func abortWorkbookForbidden(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
		Success: false,
		Error:   msg,
		Code:    "FORBIDDEN",
	})
}
