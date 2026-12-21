package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// WorkspaceMember validates workspace membership and enforces role-based access
type WorkspaceMember struct {
	repo   data.RepositoryManager
	logger *clients.Logger
}

// NewWorkspaceMember creates a new workspace member middleware
func NewWorkspaceMember(repo data.RepositoryManager, logger *clients.Logger) *WorkspaceMember {
	return &WorkspaceMember{
		repo:   repo,
		logger: logger,
	}
}

// Repo returns the underlying RepositoryManager for sibling RBAC middlewares.
func (m *WorkspaceMember) Repo() data.RepositoryManager {
	if m == nil {
		return nil
	}
	return m.repo
}

// HasRoleOrAbove checks if the user's role meets or exceeds the minimum required role
func HasRoleOrAbove(userRole, minRole models.WorkspaceRole) bool {
	return models.HasWorkspaceRoleOrAbove(userRole, minRole)
}

// Handler returns the Gin middleware handler with default VIEWER role
func (m *WorkspaceMember) Handler() gin.HandlerFunc {
	return m.RequireRole(models.WorkspaceRoleViewer)
}

// RequireRole returns a middleware handler that requires a specific minimum role
func (m *WorkspaceMember) RequireRole(minRole models.WorkspaceRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		pathWorkspaceID := c.Param("workspaceId")
		if strings.Contains(c.FullPath(), ":workspaceId") && strings.TrimSpace(pathWorkspaceID) == "" {
			c.AbortWithStatusJSON(http.StatusBadRequest, responses.ErrorResponse{
				Error: "Workspace ID is required",
				Code:  "BAD_REQUEST",
			})
			return
		}
		// Get workspace ID — priority: context override > URL param > headers.
		// Context override is set by innerWorkspaceIDFwd for routes where Gin's
		// wildcard naming constraint forces the real workspaceId into :innerWorkspaceId
		// (the :workspaceId param then holds the orgId instead).
		var workspaceID string
		if override, ok := c.Get("workspace_id_override"); ok {
			workspaceID = override.(string)
		} else {
			workspaceID = pathWorkspaceID
			if workspaceID == "" {
				// Prefer the canonical custom header name, but accept legacy header for backward compatibility
				if v := c.GetHeader("X-Workspace-Id"); v != "" {
					workspaceID = v
				} else if v := c.GetHeader("workspaceId"); v != "" {
					workspaceID = v
				}
			}
		}
		if workspaceID == "" {
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "Workspace ID is required",
				Code:    "FORBIDDEN",
			})
			return
		}

		// Get user ID from context (set by auth middleware)
		userID, exists := c.Get("user_id")
		if !exists || userID == "" {
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "Unauthorized",
				Code:    "FORBIDDEN",
			})
			return
		}

		// If WorkspaceReadOnly ran first it already fetched the workspace and stored orgID in context.
		// In that case only query the membership table (no JOIN needed).
		// On read-only routes where WorkspaceReadOnly is absent, fall back to the JOIN query
		// which validates workspace existence + membership in one round-trip.
		var membership *models.WorkspaceMember
		var orgID string
		if cachedOrgID, exists := c.Get("workspace_org_id"); exists {
			orgID = cachedOrgID.(string)
			var err error
			membership, err = m.repo.GetWorkspaceMember(c.Request.Context(), workspaceID, userID.(string))
			if err != nil || membership == nil {
				m.logger.WithContext(c.Request.Context()).Warn("Workspace not found, deleted, or user is not a member")
				c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
					Success: false,
					Error:   "You’re not a member of this workspace, so you can’t perform this action.",
					Code:    "FORBIDDEN",
				})
				return
			}
		} else {
			// WorkspaceReadOnly did not run (read-only routes) — fall back to the JOIN query
			var err error
			membership, orgID, err = m.repo.GetWorkspaceMemberWithWorkspace(c.Request.Context(), workspaceID, userID.(string))
			if err != nil || membership == nil {
				m.logger.WithContext(c.Request.Context()).Warn("Workspace not found, deleted, or user is not a member")
				c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
					Success: false,
					Error:   "You’re not a member of this workspace, so you can’t perform this action.",
					Code:    "FORBIDDEN",
				})
				return
			}
		}

		// Enforce minimum role
		if !HasRoleOrAbove(membership.Role, minRole) {
			m.logger.WithContext(c.Request.Context()).Warn("User has insufficient role")
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "You don’t have permission to perform this action in this workspace.",
				Code:    "FORBIDDEN",
			})
			return
		}

		// Attach workspace and membership to context for handlers/services if needed
		c.Set("workspace_id", workspaceID)
		c.Set("organization_id", orgID)
		c.Set("membership_id", membership.ID)
		c.Set("membership_role", string(membership.Role))

		c.Next()
	}
}
