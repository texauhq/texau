package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

// countingRouteQuota honors the limit the router passes in. HARD is the only denying type.
type countingRouteQuota struct {
	mu     sync.Mutex
	counts map[string]int
}

func (f *countingRouteQuota) CheckQuota(_ context.Context, key string, limit, _, windowSec int, quotaType interfaces.QuotaType) (*interfaces.QuotaCheckResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.counts == nil {
		f.counts = map[string]int{}
	}
	f.counts[key]++
	used := f.counts[key]
	reset := windowSec
	if reset < 1 {
		reset = 1
	}
	return &interfaces.QuotaCheckResult{
		Allowed:   quotaType != interfaces.QuotaTypeHard || used <= limit,
		QuotaUsed: interfaces.QuotaUsage{Used: used},
		ResetSec:  reset,
	}, nil
}

const runRateLimitTableID = "11111111-1111-4111-8111-111111111111"

// estimateOnlyService answers EstimateRun and panics on every other call.
type estimateOnlyService struct {
	services.Service
}

func (s *estimateOnlyService) EstimateRun(context.Context, string, string, *requests.RunEstimateRequest) (*responses.RunEstimateResponse, error) {
	return &responses.RunEstimateResponse{WillRun: 1}, nil
}

func newRunRateLimitRouter(t *testing.T, limit int) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	now := time.Now()
	user := &models.User{ID: "user-1", Email: "editor@example.com", Role: "user", EmailVerifiedAt: &now}
	config := &entities.Config{
		AppEnv:          "production",
		LogLevel:        "error",
		JWTSecret:       adminRouteTestSecret,
		Features:        edition.Defaults(edition.OSS),
		WorkspaceRunRPM: limit,
	}
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}

	repo := &mocks.RepositoryManager{}
	repo.On("GetUserByID", mock.Anything, user.ID).Return(user, nil)
	repo.On("GetWorkspaceFields", mock.Anything, "ws-1", "id", "orgId", "isReadOnly").
		Return(&models.Workspace{ID: "ws-1", OrgID: "org-1", IsReadOnly: false}, nil)
	repo.On("GetWorkspaceMember", mock.Anything, "ws-1", user.ID).
		Return(&models.WorkspaceMember{ID: "mem-1", Role: models.WorkspaceRoleEditor}, nil)
	repo.On("GetTableByID", mock.Anything, runRateLimitTableID, "ws-1").
		Return(&models.TableInstance{ID: runRateLimitTableID, WorkspaceID: "ws-1"}, nil)

	authSvc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, emptyRevocationRedis{}, nil, nil, nil)
	sseManager := sse.NewSSEManager(logger)
	notifManager := notifsse.NewManager(logger)
	handler := handlers.NewHandler(repo, &estimateOnlyService{}, nil, nil, nil, logger, config, nil, nil, nil, sseManager)

	return SetupRouter(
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
		&countingRouteQuota{},
		logger,
	)
}

func postRunEstimate(t *testing.T, engine *gin.Engine) *httptest.ResponseRecorder {
	t.Helper()
	token, _, err := localauth.IssueToken(adminRouteTestSecret, "user-1", time.Now())
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tables/"+runRateLimitTableID+"/run-estimate", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Workspace-Id", "ws-1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestRunRoutes_HaveWorkspaceRateLimit(t *testing.T) {
	engine := newRunRateLimitRouter(t, 1)

	first := postRunEstimate(t, engine)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())

	second := postRunEstimate(t, engine)
	require.Equal(t, http.StatusTooManyRequests, second.Code, second.Body.String())
}

// restoreOnlyService records the restore call and panics on every other call.
type restoreOnlyService struct {
	services.Service
	called bool
}

func (s *restoreOnlyService) RestoreTableInWorkspace(_ context.Context, workspaceID, tableID string) (*models.TableInstance, error) {
	s.called = true
	return &models.TableInstance{ID: tableID, WorkspaceID: workspaceID}, nil
}

func (s *restoreOnlyService) CheckTableQuota(context.Context, string) error { return nil }

const restoreWorkspaceID = "22222222-2222-4222-8222-222222222222"

func TestRestoreTableRoute_WorkspaceRoles(t *testing.T) {
	for role, status := range map[models.WorkspaceRole]int{
		models.WorkspaceRoleOwner:  http.StatusOK,
		models.WorkspaceRoleAdmin:  http.StatusOK,
		models.WorkspaceRoleEditor: http.StatusForbidden,
		models.WorkspaceRoleViewer: http.StatusForbidden,
	} {
		t.Run(string(role), func(t *testing.T) { checkRestoreTableRoute(t, role, status) })
	}
}

func checkRestoreTableRoute(t *testing.T, role models.WorkspaceRole, status int) {
	gin.SetMode(gin.TestMode)

	now := time.Now()
	user := &models.User{ID: "user-1", Email: "admin@example.com", Role: "user", EmailVerifiedAt: &now}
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
	repo.On("GetUserByID", mock.Anything, user.ID).Return(user, nil)
	repo.On("GetWorkspaceFields", mock.Anything, restoreWorkspaceID, "id", "orgId", "isReadOnly").
		Return(&models.Workspace{ID: restoreWorkspaceID, OrgID: "org-1", IsReadOnly: false}, nil)
	repo.On("GetWorkspaceMember", mock.Anything, restoreWorkspaceID, user.ID).
		Return(&models.WorkspaceMember{ID: "mem-1", Role: role}, nil)
	// The table is in Trash, so the soft-delete-filtered lookup misses.
	repo.On("GetTableByID", mock.Anything, runRateLimitTableID, restoreWorkspaceID).Return(nil, data.ErrTableNotFound)
	repo.On("GetWorkspaceEntitlement", mock.Anything, mock.Anything).Return(&models.WorkspaceEntitlement{}, nil).Maybe()

	svc := &restoreOnlyService{}
	authSvc := services.NewService(config, repo, logger, nil,
		nil, nil, nil, nil, nil, emptyRevocationRedis{}, nil, nil, nil)
	sseManager := sse.NewSSEManager(logger)
	notifManager := notifsse.NewManager(logger)
	handler := handlers.NewHandler(repo, svc, nil, nil, nil, logger, config, nil, nil, nil, sseManager)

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
		middleware.NewWorkspaceEntitlement(repo, logger, svc),
		middleware.NewBackpressure(config, logger),
		sse.NewHandler(sseManager, logger, nil),
		notifsse.NewHandler(notifManager, logger),
		nil,
		&countingRouteQuota{},
		logger,
	)

	token, _, err := localauth.IssueToken(adminRouteTestSecret, "user-1", time.Now())
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+restoreWorkspaceID+"/tables/restore/"+runRateLimitTableID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Workspace-Id", restoreWorkspaceID)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, status, rec.Code, rec.Body.String())
	require.Equal(t, status == http.StatusOK, svc.called)
}
