package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// WorkspaceReadOnly validates that a workspace is not in read-only mode before allowing write operations
type WorkspaceReadOnly struct {
	repo   data.RepositoryManager
	logger *clients.Logger
}

// NewWorkspaceReadOnly creates a new workspace read-only middleware
func NewWorkspaceReadOnly(repo data.RepositoryManager, logger *clients.Logger) *WorkspaceReadOnly {
	return &WorkspaceReadOnly{
		repo:   repo,
		logger: logger,
	}
}

// Handler returns the Gin middleware handler that blocks writes on read-only workspaces
func (w *WorkspaceReadOnly) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get workspace ID from URL params, fallback to headers if missing
		workspaceID := c.Param("workspaceId")
		if workspaceID == "" {
			if v := c.GetHeader("X-Workspace-Id"); v != "" {
				workspaceID = v
			} else if v := c.GetHeader("workspaceId"); v != "" {
				workspaceID = v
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

		// Fetch only the fields needed — avoids loading full workspace row
		workspace, err := w.repo.GetWorkspaceFields(c.Request.Context(), workspaceID, "id", "orgId", "isReadOnly")
		if err != nil || workspace == nil {
			w.logger.WithContext(c.Request.Context()).Warn("Workspace not found")
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "Workspace not found",
				Code:    "FORBIDDEN",
			})
			return
		}

		// Store workspace data in context so WorkspaceMember (which runs after) can skip its JOIN query
		c.Set("workspace_org_id", workspace.OrgID)

		// Check if workspace is read-only
		if workspace.IsReadOnly {
			w.logger.WithContext(c.Request.Context()).Warn("Attempted write operation on read-only workspace")
			c.AbortWithStatusJSON(http.StatusForbidden, responses.ErrorResponse{
				Success: false,
				Error:   "This workspace is read-only. Write operations are not allowed.",
				Code:    "WORKSPACE_READ_ONLY",
			})
			return
		}

		c.Next()
	}
}
