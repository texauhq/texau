package router

import (
	"errors"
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

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

// Routes whose handler takes the workspace from the request must sit behind the workspace
// membership guard. A caller who is not a member of the workspace named in the header gets
// 403 and the service is never reached (the fake service panics on any call).
func TestWorkspaceScopedRoutes_RequireMembership(t *testing.T) {
	const outsiderWorkspace = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"
	const tableID = "2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11"
	now := time.Now()
	outsider := &models.User{ID: "outsider-1", Email: "outsider@example.com", Role: "user", EmailVerifiedAt: &now}
	engine, _, repo := newAdminUserRouteRouterWithRepo(t, outsider)
	repo.On("GetWorkspaceEntitlement", mock.Anything, mock.Anything).Return(&models.WorkspaceEntitlement{}, nil).Maybe()
	repo.On("GetWorkspaceMemberWithWorkspace", mock.Anything, outsiderWorkspace, outsider.ID).
		Return(nil, "", errors.New("not a member"))

	cases := []struct{ name, method, path, body string }{
		{"recommend columns", http.MethodPost, "/api/v1/actions/a1/recommend-columns", `{}`},
		{"dynamic choices", http.MethodGet, "/api/v1/actions/a1/input-parameters/p1/choices?accountId=acct", ""},
		{"generate formula", http.MethodPost, "/api/v1/formulas/generate", `{}`},
		{"validate formula", http.MethodPost, "/api/v1/formulas/validate", `{}`},
		{"validate table formula", http.MethodPost, "/api/v1/tables/" + tableID + "/formula/validate", `{}`},
		{"milestone progress", http.MethodGet, "/api/v1/workspaces/milestone-progress", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tokenFor(t, outsider.ID))
			req.Header.Set("X-Workspace-Id", outsiderWorkspace)
			rec := httptest.NewRecorder()

			engine.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		})
	}
}

func TestDuplicateTableRoute_RequiresMembership(t *testing.T) {
	const outsiderWorkspace = "7d9a6a52-1c31-4d52-8a58-3b3e1f1f2c22"
	const tableID = "2f1f0b1e-8c52-4b25-9a1d-1f6a0c9f8a11"
	gin.SetMode(gin.TestMode)

	now := time.Now()
	outsider := &models.User{ID: "outsider-1", Email: "outsider@example.com", Role: "user", EmailVerifiedAt: &now}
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
	repo.On("GetUserByID", mock.Anything, outsider.ID).Return(outsider, nil)
	repo.On("GetWorkspaceFields", mock.Anything, outsiderWorkspace, "id", "orgId", "isReadOnly").
		Return(&models.Workspace{ID: outsiderWorkspace, OrgID: "org-1", IsReadOnly: false}, nil)
	repo.On("GetWorkspaceMember", mock.Anything, outsiderWorkspace, outsider.ID).
		Return(nil, errors.New("not a member"))

	authSvc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, emptyRevocationRedis{}, nil, nil, nil)
	sseManager := sse.NewSSEManager(logger)
	notifManager := notifsse.NewManager(logger)
	handler := handlers.NewHandler(repo, &adminRouteService{}, nil, nil, nil, logger, config, nil, nil, nil, sseManager)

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

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tables/"+tableID+"/duplicate", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenFor(t, outsider.ID))
	req.Header.Set("X-Workspace-Id", outsiderWorkspace)
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
}
