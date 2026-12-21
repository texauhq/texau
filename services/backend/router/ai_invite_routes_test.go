package router

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// The platform-key AI routes and the invite route need an Editor (Admin for invites) and are
// rate limited per user.
func TestAIAndInviteRoutes_RoleAndRateLimit(t *testing.T) {
	const ws = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"
	now := time.Now()
	viewer := &models.User{ID: "viewer-1", Email: "v@example.com", Role: "user", EmailVerifiedAt: &now}
	editor := &models.User{ID: "editor-1", Email: "e@example.com", Role: "user", EmailVerifiedAt: &now}
	engine, _, repo := newAdminUserRouteRouterWithRepo(t, viewer, editor)
	repo.On("GetWorkspaceEntitlement", mock.Anything, mock.Anything).Return(&models.WorkspaceEntitlement{}, nil)
	repo.On("GetWorkspaceFields", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&models.Workspace{ID: ws, OrgID: "org-1"}, nil)
	for id, role := range map[string]models.WorkspaceRole{"viewer-1": models.WorkspaceRoleViewer, "editor-1": models.WorkspaceRoleEditor} {
		m := &models.WorkspaceMember{ID: "m-" + id, UserID: id, Role: role}
		repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, id).Return(m, nil)
		repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, mock.Anything, id).Return(m, "org-1", nil).Maybe()
	}

	routes := []adminUserRouteCase{
		{"formula", http.MethodPost, "/api/v1/formulas/generate?workspaceId=" + ws, `{}`},
		{"test-ai", http.MethodPost, "/api/v1/workspaces/test-ai", `{}`},
		{"prompt", http.MethodPost, "/api/v1/workspaces/" + ws + "/prompts/generate", `{}`},
		{"invite", http.MethodPost, "/api/v1/workspaces/" + ws + "/invites", `{}`},
	}
	for _, r := range routes {
		assert.Equal(t, http.StatusForbidden, serveAdminUserRoute(engine, r, tokenFor(t, "viewer-1")).Code, r.name+" must refuse a viewer")
	}
	for _, r := range routes {
		var last int
		for i := 0; i < 11; i++ {
			last = serveAdminUserRoute(engine, r, tokenFor(t, "editor-1")).Code
		}
		assert.Equal(t, http.StatusTooManyRequests, last, r.name+" must be rate limited after the burst")
	}
}
