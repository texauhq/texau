package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

// The queue monitoring UI exposes task payloads and queue controls, so it must
// never answer an unauthenticated caller.
func TestAsynqmon_ProductionDefaults_NotServedToAnonymousCaller(t *testing.T) {
	router := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:         "production",
		EnableAsynqmon: true,
		RedisHost:      "localhost",
		RedisPort:      "6379",
	})

	req := httptest.NewRequest(http.MethodGet, "/monitoring/asynq/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound && rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous request reached the queue UI: got status %d, want 404 or 401", rec.Code)
	}
}

func TestAsynqmon_WhenEnabled_RequiresAuthentication(t *testing.T) {
	router := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:         "local",
		EnableAsynqmon: true,
		RedisHost:      "localhost",
		RedisPort:      "6379",
	})

	req := httptest.NewRequest(http.MethodGet, "/monitoring/asynq/api/queues", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if got, want := rec.Code, http.StatusUnauthorized; got != want {
		t.Fatalf("status mismatch for unauthenticated queue listing: got %d, want %d", got, want)
	}
}

func TestAsynqmon_DisabledByFlag_RouteNotRegistered(t *testing.T) {
	router := newAsynqmonTestRouter(t, &entities.Config{
		AppEnv:         "local",
		EnableAsynqmon: false,
		RedisHost:      "localhost",
		RedisPort:      "6379",
	})

	req := httptest.NewRequest(http.MethodGet, "/monitoring/asynq/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if got, want := rec.Code, http.StatusNotFound; got != want {
		t.Fatalf("status mismatch for disabled queue UI: got %d, want %d", got, want)
	}
}

func newAsynqmonTestRouter(t *testing.T, config *entities.Config) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)

	base := logrus.New()
	base.SetOutput(io.Discard)
	logger := &clients.Logger{Logger: base}

	sseManager := sse.NewSSEManager(logger)
	notifManager := notifsse.NewManager(logger)

	handler := handlers.NewHandler(nil, nil, nil, nil, nil, logger, config, nil, nil, nil, sseManager)

	return SetupRouter(
		config,
		handler,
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
