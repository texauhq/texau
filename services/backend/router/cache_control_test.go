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
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
)

func TestRouterCacheControl_ProtectedRoute_ReturnsStrictHeaders(t *testing.T) {
	router := newProtectedRouter(t, true)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assertStrictCacheHeaders(t, rec)
	if got, want := rec.Code, http.StatusOK; got != want {
		t.Fatalf("status mismatch: got %d, want %d", got, want)
	}
}

func TestRouterCacheControl_ProtectedRouteAuthFailure_ReturnsStrictHeaders(t *testing.T) {
	router := newProtectedRouter(t, false)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assertStrictCacheHeaders(t, rec)
	if got, want := rec.Code, http.StatusUnauthorized; got != want {
		t.Fatalf("status mismatch: got %d, want %d", got, want)
	}
}

func TestRouterCacheControl_AuthWithClerk_ReturnsStrictHeaders(t *testing.T) {
	cacheControl := middleware.NewCacheControl()
	router := newV1Router()
	auth := router.Group("/api/v1/auth")
	auth.POST("/clerk", cacheControl.Sensitive(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/clerk", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assertStrictCacheHeaders(t, rec)
	if got, want := rec.Code, http.StatusOK; got != want {
		t.Fatalf("status mismatch: got %d, want %d", got, want)
	}
}

func TestRouterCacheControl_ClerkWebhook_DoesNotReturnStrictHeaders(t *testing.T) {
	router := newV1Router()
	auth := router.Group("/api/v1/auth")
	auth.POST("/clerk/webhook", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/clerk/webhook", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assertNoStrictCacheHeaders(t, rec)
	if got, want := rec.Code, http.StatusOK; got != want {
		t.Fatalf("status mismatch: got %d, want %d", got, want)
	}
}

func TestRouterCacheControl_HealthCheck_DoesNotReturnStrictHeaders(t *testing.T) {
	router := newV1Router()
	v1 := router.Group("/api/v1")
	v1.GET("", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	assertNoStrictCacheHeaders(t, rec)
	if got, want := rec.Code, http.StatusOK; got != want {
		t.Fatalf("status mismatch: got %d, want %d", got, want)
	}
}

func TestRouterCacheControl_SSESubscribe_UsesStreamPolicy(t *testing.T) {
	cacheControl := middleware.NewCacheControl()
	auth := newTestAuth(t, true)
	router := newV1Router()

	tables := router.Group("/api/v1/tables")
	tables.Use(cacheControl.Sensitive())
	tables.Use(auth)
	tables.GET("/:tableId/subscribe", cacheControl.Stream(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tables/table-123/subscribe", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if got, want := rec.Header().Get("Cache-Control"), "no-cache"; got != want {
		t.Fatalf("Cache-Control mismatch: got %q, want %q", got, want)
	}
	if got := rec.Header().Get("Pragma"); got != "" {
		t.Fatalf("Pragma should be cleared, got %q", got)
	}
	if got := rec.Header().Get("Expires"); got != "" {
		t.Fatalf("Expires should be cleared, got %q", got)
	}
	if got, want := rec.Code, http.StatusOK; got != want {
		t.Fatalf("status mismatch: got %d, want %d", got, want)
	}
}

func newProtectedRouter(t *testing.T, allowAuth bool) *gin.Engine {
	t.Helper()

	cacheControl := middleware.NewCacheControl()
	auth := newTestAuth(t, allowAuth)
	router := newV1Router()

	users := router.Group("/api/v1/users")
	users.Use(cacheControl.Sensitive())
	users.Use(auth)
	users.GET("/me", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	return router
}

func newV1Router() *gin.Engine {
	gin.SetMode(gin.TestMode)

	return gin.New()
}

// newTestAuth returns an auth handler that lets every request through when allow is set, and
// otherwise the real middleware, which rejects a request without an Authorization header.
func newTestAuth(t *testing.T, allow bool) gin.HandlerFunc {
	t.Helper()

	if allow {
		return func(c *gin.Context) { c.Next() }
	}

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	return middleware.NewAuth(nil, nil, &clients.Logger{Logger: logger}, &entities.Config{AppEnv: "production"}).Handler()
}

func assertStrictCacheHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if got, want := rec.Header().Get("Cache-Control"), "no-store, no-cache, must-revalidate, private"; got != want {
		t.Fatalf("Cache-Control mismatch: got %q, want %q", got, want)
	}
	if got, want := rec.Header().Get("Pragma"), "no-cache"; got != want {
		t.Fatalf("Pragma mismatch: got %q, want %q", got, want)
	}
	if got, want := rec.Header().Get("Expires"), "0"; got != want {
		t.Fatalf("Expires mismatch: got %q, want %q", got, want)
	}
}

func assertNoStrictCacheHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if got := rec.Header().Get("Cache-Control"); got != "" {
		t.Fatalf("Cache-Control should be empty, got %q", got)
	}
	if got := rec.Header().Get("Pragma"); got != "" {
		t.Fatalf("Pragma should be empty, got %q", got)
	}
	if got := rec.Header().Get("Expires"); got != "" {
		t.Fatalf("Expires should be empty, got %q", got)
	}
}
