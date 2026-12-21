package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

const adminRouteTestSecret = "0123456789abcdef0123456789abcdef"

// adminRouteService counts the admin account-recovery calls that reach the service.
// The embedded interface is nil: any other method panics.
type adminRouteService struct {
	services.Service
	resetCalls int
	emailCalls int
	auditCalls int
	linkCalls  int
}

func (s *adminRouteService) AdminResetUserPassword(ctx context.Context, userID, password string) (*responses.AdminResetPasswordResponse, error) {
	s.resetCalls++
	return &responses.AdminResetPasswordResponse{UserID: userID, Method: responses.AdminPasswordResetSet}, nil
}

func (s *adminRouteService) AdminChangeUserEmail(ctx context.Context, userID, email string) (*responses.AdminChangeEmailResponse, error) {
	s.emailCalls++
	return &responses.AdminChangeEmailResponse{UserID: userID, Email: email, EmailVerified: true}, nil
}

// newAdminUserRouteRouter builds the real router in local-auth mode, so a test can sign in as
// a chosen user with a backend-issued token and the real Auth and RequireAdmin middleware run.
func newAdminUserRouteRouter(t *testing.T, users ...*models.User) (*gin.Engine, *adminRouteService) {
	t.Helper()
	engine, svc, _ := newAdminUserRouteRouterWithRepo(t, users...)
	return engine, svc
}

// newAdminUserRouteRouterWithRepo is newAdminUserRouteRouter that also returns the repository
// mock, for tests that stub workspace membership.
func newAdminUserRouteRouterWithRepo(t *testing.T, users ...*models.User) (*gin.Engine, *adminRouteService, *mocks.RepositoryManager) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	config := &entities.Config{
		AppEnv:    "production",
		LogLevel:  "error",
		JWTSecret: adminRouteTestSecret,
		Features:  edition.Defaults(edition.OSS),
	}
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}

	repo := &mocks.RepositoryManager{}
	for _, u := range users {
		repo.On("GetUserByID", mock.Anything, u.ID).Return(u, nil).Maybe()
	}

	// Auth verifies tokens with the real service; the handler talks to the recording fake.
	authSvc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, emptyRevocationRedis{}, nil, nil, nil)
	handlerSvc := &adminRouteService{}

	sseManager := sse.NewSSEManager(logger)
	notifManager := notifsse.NewManager(logger)
	handler := handlers.NewHandler(repo, handlerSvc, nil, nil, nil, logger, config, nil, nil, nil, sseManager)

	engine := SetupRouter(
		config,
		handler,
		middleware.NewRecovery(logger),
		middleware.NewRequestID(),
		middleware.NewTracing(nil, logger),
		middleware.NewLogging(logger),
		middleware.NewCORS(config),
		middleware.NewCacheControl(),
		middleware.NewAuth(authSvc, repo, logger, config),
		middleware.NewAPIGateway(config, logger),
		middleware.NewWorkspaceMember(repo, logger),
		middleware.NewWorkspaceReadOnly(repo, logger),
		middleware.NewWorkspaceEntitlement(repo, logger, nil),
		middleware.NewBackpressure(config, logger),
		sse.NewHandler(sseManager, logger, nil),
		notifsse.NewHandler(notifManager, logger),
		nil,
		nil,
		logger,
	)
	return engine, handlerSvc, repo
}

func tokenFor(t *testing.T, userID string) string {
	t.Helper()
	token, _, err := localauth.IssueToken(adminRouteTestSecret, userID, time.Now())
	require.NoError(t, err)
	return token
}

type adminUserRouteCase struct {
	name   string
	method string
	path   string
	body   string
}

var adminUserRouteCases = []adminUserRouteCase{
	{"reset password", http.MethodPost, "/api/v1/admin/users/target-1/reset-password", `{"password":"new-password-123"}`},
	{"change email", http.MethodPatch, "/api/v1/admin/users/target-1/email", `{"email":"new@example.com"}`},
}

func serveAdminUserRoute(engine *gin.Engine, c adminUserRouteCase, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAdminUserRoutes_RegisteredInBothEditions(t *testing.T) {
	for _, features := range []edition.Features{edition.Defaults(edition.Hosted), edition.Defaults(edition.OSS)} {
		engine := newAsynqmonTestRouter(t, &entities.Config{AppEnv: "local", Features: features})
		routes := routeSet(engine)
		assert.True(t, routes["POST /api/v1/admin/users/:userId/reset-password"], "auth provider %s", features.AuthProvider)
		assert.True(t, routes["PATCH /api/v1/admin/users/:userId/email"], "auth provider %s", features.AuthProvider)
	}
}

func (s *adminRouteService) GetAuditLogs(ctx context.Context, filters map[string]interface{}, limit, offset int) ([]models.AuditLog, int, error) {
	s.auditCalls++
	return nil, 0, nil
}

func TestAdminAuditLogsRoute_AdminOnly(t *testing.T) {
	now := time.Now()
	member := &models.User{ID: "member-1", Email: "member@example.com", Role: "user", EmailVerifiedAt: &now}
	admin := &models.User{ID: "admin-1", Email: "admin@example.com", Role: "admin", EmailVerifiedAt: &now}
	engine, svc := newAdminUserRouteRouter(t, member, admin)
	route := adminUserRouteCase{name: "audit logs", method: http.MethodGet, path: "/api/v1/admin/audit-logs"}

	assert.Equal(t, http.StatusUnauthorized, serveAdminUserRoute(engine, route, "").Code)
	assert.Equal(t, http.StatusForbidden, serveAdminUserRoute(engine, route, tokenFor(t, member.ID)).Code)
	assert.Zero(t, svc.auditCalls, "service must not run for a normal user")

	rec := serveAdminUserRoute(engine, route, tokenFor(t, admin.ID))
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, 1, svc.auditCalls)
}

func TestAdminUserRoutes_RejectAnonymousCaller(t *testing.T) {
	engine, svc := newAdminUserRouteRouter(t)
	for _, c := range adminUserRouteCases {
		t.Run(c.name, func(t *testing.T) {
			rec := serveAdminUserRoute(engine, c, "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
		})
	}
	assert.Zero(t, svc.resetCalls)
	assert.Zero(t, svc.emailCalls)
}

func TestAdminUserRoutes_RejectNormalUser(t *testing.T) {
	now := time.Now()
	member := &models.User{ID: "member-1", Email: "member@example.com", Role: "user", EmailVerifiedAt: &now}
	engine, svc := newAdminUserRouteRouter(t, member)

	for _, c := range adminUserRouteCases {
		t.Run(c.name, func(t *testing.T) {
			rec := serveAdminUserRoute(engine, c, tokenFor(t, member.ID))
			assert.Equal(t, http.StatusForbidden, rec.Code, "a normal user must not reach an admin route")
		})
	}
	assert.Zero(t, svc.resetCalls, "service must not run for a normal user")
	assert.Zero(t, svc.emailCalls, "service must not run for a normal user")
}

func TestAdminUserRoutes_AllowAdmin(t *testing.T) {
	now := time.Now()
	admin := &models.User{ID: "admin-1", Email: "admin@example.com", Role: "admin", EmailVerifiedAt: &now}
	engine, svc := newAdminUserRouteRouter(t, admin)

	for _, c := range adminUserRouteCases {
		t.Run(c.name, func(t *testing.T) {
			rec := serveAdminUserRoute(engine, c, tokenFor(t, admin.ID))
			assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		})
	}
	assert.Equal(t, 1, svc.resetCalls)
	assert.Equal(t, 1, svc.emailCalls)
}

func (s *adminRouteService) RegenerateInviteLink(ctx context.Context, workspaceID, inviteID, userID string) (*responses.InviteCreatedResponse, error) {
	s.linkCalls++
	return &responses.InviteCreatedResponse{InviteLink: "https://app.example.com/invite?inviteId=abc"}, nil
}

func TestInviteLinkRoute_RequiresWorkspaceAdmin(t *testing.T) {
	const path = "/api/v1/workspaces/7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22/invites/2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11/link"
	now := time.Now()
	editor := &models.User{ID: "editor-1", Email: "editor@example.com", Role: "user", EmailVerifiedAt: &now}
	admin := &models.User{ID: "admin-1", Email: "admin@example.com", Role: "user", EmailVerifiedAt: &now}
	engine, svc, repo := newAdminUserRouteRouterWithRepo(t, editor, admin)
	repo.On("GetWorkspaceEntitlement", mock.Anything, mock.Anything).Return(&models.WorkspaceEntitlement{}, nil)
	repo.On("GetWorkspaceFields", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&models.Workspace{ID: "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22", OrgID: "org-1", IsReadOnly: false}, nil)
	repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, "editor-1").
		Return(&models.WorkspaceMember{ID: "m1", UserID: "editor-1", Role: models.WorkspaceRoleEditor}, nil)
	repo.On("GetWorkspaceMember", mock.Anything, mock.Anything, "admin-1").
		Return(&models.WorkspaceMember{ID: "m2", UserID: "admin-1", Role: models.WorkspaceRoleAdmin}, nil)
	repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, mock.Anything, "editor-1").
		Return(&models.WorkspaceMember{ID: "m1", UserID: "editor-1", Role: models.WorkspaceRoleEditor}, "org-1", nil).Maybe()
	repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, mock.Anything, "admin-1").
		Return(&models.WorkspaceMember{ID: "m2", UserID: "admin-1", Role: models.WorkspaceRoleAdmin}, "org-1", nil).Maybe()
	route := adminUserRouteCase{name: "invite link", method: http.MethodPost, path: path}

	assert.Equal(t, http.StatusForbidden, serveAdminUserRoute(engine, route, tokenFor(t, editor.ID)).Code)
	assert.Zero(t, svc.linkCalls, "service must not run for a lower role")

	rec := serveAdminUserRoute(engine, route, tokenFor(t, admin.ID))
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"inviteLink":"https://app.example.com/invite?inviteId=abc"}`, rec.Body.String())
	assert.Equal(t, 1, svc.linkCalls)
}

// emptyRevocationRedis is a healthy revocation store with nothing revoked; token checks fail
// closed without one.
type emptyRevocationRedis struct{ clients.RedisClient }

func (emptyRevocationRedis) Exists(context.Context, ...string) (int64, error) { return 0, nil }

func (emptyRevocationRedis) Get(context.Context, string) (string, error) { return "", nil }
