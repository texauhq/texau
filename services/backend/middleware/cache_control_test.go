package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCacheControl_Sensitive_SetsStrictHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cacheControl := NewCacheControl()
	router := gin.New()
	router.Use(cacheControl.Sensitive())
	router.GET("/sensitive", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/sensitive", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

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

func TestCacheControl_Stream_OverridesSensitiveHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cacheControl := NewCacheControl()
	router := gin.New()
	router.Use(cacheControl.Sensitive())
	router.GET("/stream", cacheControl.Stream(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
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
}

func TestCacheControl_Public_ClearsStrictHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cacheControl := NewCacheControl()
	router := gin.New()
	router.Use(cacheControl.Sensitive())
	router.GET("/public", cacheControl.Public(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/public", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if got := rec.Header().Get("Cache-Control"); got != "" {
		t.Fatalf("Cache-Control should be cleared, got %q", got)
	}
	if got := rec.Header().Get("Pragma"); got != "" {
		t.Fatalf("Pragma should be cleared, got %q", got)
	}
	if got := rec.Header().Get("Expires"); got != "" {
		t.Fatalf("Expires should be cleared, got %q", got)
	}
}
