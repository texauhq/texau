package middleware

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type adminRepoStub struct {
	data.RepositoryManager
	user *models.User
}

func (r *adminRepoStub) GetUserByID(_ context.Context, _ string) (*models.User, error) {
	return r.user, nil
}

func newAdminRouteHarness(t *testing.T, user *models.User, scopes ...models.AgentScope) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	cfg := &entities.Config{
		AgentAccessEnabled: true,
		Features:           edition.Defaults(edition.OSS),
	}
	principal := &services.AgentPrincipal{
		GrantID:        "grant-admin-1",
		TokenID:        "token-admin-1",
		Name:           "cli-admin",
		UserID:         user.ID,
		WorkspaceID:    agentWS,
		OrganizationID: "org-1",
		MembershipID:   "m-1",
		Role:           models.WorkspaceRoleEditor,
		Scopes:         scopes,
		ExpiresAt:      time.Now().Add(time.Hour),
		User:           user,
	}
	agent := &fakeAgentAccess{principal: principal}
	repo := &adminRepoStub{user: user}
	authMW := NewAuthWithAgentAccess(&spyService{}, repo, logger, cfg, agent)

	engine := gin.New()
	admin := engine.Group("/api/v1/admin")
	admin.Use(authMW.Handler())
	admin.Use(authMW.RequireAdmin())
	okHandler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
	admin.GET("/packages", okHandler)
	admin.GET("/packages/:id", okHandler)
	admin.POST("/packages", okHandler)
	admin.PATCH("/packages/:id", okHandler)
	admin.GET("/actions", okHandler)
	admin.GET("/actions/:id", okHandler)
	admin.PATCH("/actions/:id", okHandler)
	admin.POST("/action-generator/validate", okHandler)
	admin.POST("/action-generator/test", okHandler)
	admin.POST("/action-generator/execute-curl", okHandler)
	admin.POST("/action-generator/save", okHandler)
	admin.POST("/waterfall-templates", okHandler)
	admin.PATCH("/waterfall-templates/:id", okHandler)
	admin.GET("/users/list", okHandler)
	return engine
}

func callAdminPAT(engine *gin.Engine, method, path string) *httptest.ResponseRecorder {
	body := ""
	if method == http.MethodPost || method == http.MethodPatch {
		body = "{}"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+validAgentToken)
	req.RemoteAddr = "127.0.0.1:41000"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func decodeAgentErrCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body responses.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body.Code
}

func TestAgentRoutes_AdminIntegrationsScopeAllowlist(t *testing.T) {
	platformAdmin := &models.User{ID: "admin-1", Email: "admin@example.com", Role: models.PlatformAdminRole}
	nonPlatformAdmin := &models.User{ID: "user-1", Email: "user@example.com", Role: ""}

	t.Run("read scope allows read endpoints and blocks write and non-allowlisted admin endpoints", func(t *testing.T) {
		engine := newAdminRouteHarness(t, platformAdmin, models.AgentScopeAdminIntegrationsRead)

		allowedRead := []struct{ method, path string }{
			{http.MethodGet, "/api/v1/admin/packages"},
			{http.MethodGet, "/api/v1/admin/packages/00000000-0000-0000-0000-000000000001"},
			{http.MethodGet, "/api/v1/admin/actions"},
			{http.MethodGet, "/api/v1/admin/actions/00000000-0000-0000-0000-000000000001"},
			{http.MethodPost, "/api/v1/admin/action-generator/validate"},
		}
		for _, tc := range allowedRead {
			rec := callAdminPAT(engine, tc.method, tc.path)
			assert.Equal(t, http.StatusOK, rec.Code, "%s %s: %s", tc.method, tc.path, rec.Body.String())
		}

		deniedWrite := []struct{ method, path string }{
			{http.MethodPost, "/api/v1/admin/packages"},
			{http.MethodPatch, "/api/v1/admin/packages/00000000-0000-0000-0000-000000000001"},
			{http.MethodPost, "/api/v1/admin/action-generator/test"},
			{http.MethodPost, "/api/v1/admin/action-generator/execute-curl"},
			{http.MethodPost, "/api/v1/admin/action-generator/save"},
			{http.MethodPatch, "/api/v1/admin/actions/00000000-0000-0000-0000-000000000001"},
			{http.MethodPost, "/api/v1/admin/waterfall-templates"},
			{http.MethodPatch, "/api/v1/admin/waterfall-templates/00000000-0000-0000-0000-000000000001"},
		}
		for _, tc := range deniedWrite {
			rec := callAdminPAT(engine, tc.method, tc.path)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s", tc.method, tc.path)
			assert.Equal(t, "insufficient_scope", decodeAgentErrCode(t, rec), "%s %s", tc.method, tc.path)
		}

		rec := callAdminPAT(engine, http.MethodGet, "/api/v1/admin/users/list")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "agent_route_not_allowed", decodeAgentErrCode(t, rec))
	})

	t.Run("write scope allows write and waterfall CRUD endpoints but blocks non-allowlisted admin routes", func(t *testing.T) {
		engine := newAdminRouteHarness(t, platformAdmin, models.AgentScopeAdminIntegrationsWrite)

		allowedWrite := []struct{ method, path string }{
			{http.MethodPost, "/api/v1/admin/packages"},
			{http.MethodPatch, "/api/v1/admin/packages/00000000-0000-0000-0000-000000000001"},
			{http.MethodPost, "/api/v1/admin/action-generator/test"},
			{http.MethodPost, "/api/v1/admin/action-generator/execute-curl"},
			{http.MethodPost, "/api/v1/admin/action-generator/save"},
			{http.MethodPatch, "/api/v1/admin/actions/00000000-0000-0000-0000-000000000001"},
			{http.MethodPost, "/api/v1/admin/waterfall-templates"},
			{http.MethodPatch, "/api/v1/admin/waterfall-templates/00000000-0000-0000-0000-000000000001"},
		}
		for _, tc := range allowedWrite {
			rec := callAdminPAT(engine, tc.method, tc.path)
			assert.Equal(t, http.StatusOK, rec.Code, "%s %s: %s", tc.method, tc.path, rec.Body.String())
		}

		rec := callAdminPAT(engine, http.MethodGet, "/api/v1/admin/users/list")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "agent_route_not_allowed", decodeAgentErrCode(t, rec))
	})

	t.Run("non-platform-admin PAT is rejected with 403 even if token holds admin scopes", func(t *testing.T) {
		engine := newAdminRouteHarness(t, nonPlatformAdmin,
			models.AgentScopeAdminIntegrationsRead,
			models.AgentScopeAdminIntegrationsWrite,
		)
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/api/v1/admin/packages"},
			{http.MethodPost, "/api/v1/admin/waterfall-templates"},
		} {
			rec := callAdminPAT(engine, tc.method, tc.path)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s", tc.method, tc.path)
		}
	})
}
