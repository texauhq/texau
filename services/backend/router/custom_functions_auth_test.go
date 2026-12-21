package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

type customFuncStubService struct {
	services.Service
}

func (customFuncStubService) CleanDomain(_ context.Context, _ *requests.CleanDomainRequest) (*responses.CleanDomainResponse, error) {
	return &responses.CleanDomainResponse{}, nil
}

func newCustomFunctionsTestRouter(t *testing.T, config *entities.Config) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	gin.DefaultWriter = io.Discard
	gin.DefaultErrorWriter = io.Discard
	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}
	sseManager := sse.NewSSEManager(logger)
	notifManager := notifsse.NewManager(logger)
	h := handlers.NewHandler(nil, customFuncStubService{}, nil, nil, nil, logger, config, nil, nil, nil, sseManager)
	return SetupRouter(
		config,
		h,
		middleware.NewRecovery(logger),
		middleware.NewRequestID(),
		middleware.NewTracing(nil, logger),
		middleware.NewLogging(logger),
		middleware.NewCORS(config),
		middleware.NewCacheControl(),
		middleware.NewAuth(nil, nil, logger, config),
		middleware.NewAPIGateway(config, logger),
		middleware.NewWorkspaceMember(nil, logger),
		middleware.NewWorkspaceReadOnly(nil, logger),
		middleware.NewWorkspaceEntitlement(nil, logger, nil),
		middleware.NewBackpressure(config, logger),
		sse.NewHandler(sseManager, logger, nil),
		notifsse.NewHandler(notifManager, logger),
		nil,
		nil,
		logger,
	)
}

func TestCustomFunctions_RejectsUnauthenticatedRequestsInOSS(t *testing.T) {
	cfg := &entities.Config{
		AppEnv:           "local",
		RedisHost:        "localhost",
		RedisPort:        "6379",
		GRPCSharedSecret: "super-secret-internal-key-32-chars",
		Features:         edition.Defaults(edition.OSS),
	}
	engine := newCustomFunctionsTestRouter(t, cfg)

	for _, path := range []string{
		"/api/v1/custom-functions/clean-domain",
		"/api/v1/custom-functions/find-sitemap-urls",
		"/api/v1/custom-functions/find-redirect-page",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"messy_url":"https://example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "unauthenticated call to %s must return 401", path)
	}
}

func TestCustomFunctions_ValidatesInternalSecretConstantTime(t *testing.T) {
	cfg := &entities.Config{
		AppEnv:           "local",
		RedisHost:        "localhost",
		RedisPort:        "6379",
		GRPCSharedSecret: "super-secret-internal-key-32-chars",
		Features:         edition.Defaults(edition.OSS),
	}
	engine := newCustomFunctionsTestRouter(t, cfg)

	t.Run("wrong_secret_rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/custom-functions/clean-domain", strings.NewReader(`{"messy_url":"https://example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-TexAu-Internal-Secret", "wrong-secret")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("matching_secret_accepted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/custom-functions/clean-domain", strings.NewReader(`{"messy_url":"https://example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-TexAu-Internal-Secret", "super-secret-internal-key-32-chars")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("oversized_body_rejected", func(t *testing.T) {
		huge := `{"messy_url":"https://example.com/` + strings.Repeat("a", (1<<20)+1024) + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/custom-functions/clean-domain", strings.NewReader(huge))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-TexAu-Internal-Secret", "super-secret-internal-key-32-chars")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		assert.Contains(t, []int{http.StatusBadRequest, http.StatusRequestEntityTooLarge}, rec.Code)
	})
}
