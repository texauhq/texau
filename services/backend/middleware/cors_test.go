package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestCORS_ToolsAllowedOrigins(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newEngine := func(cfg *entities.Config) *gin.Engine {
		r := gin.New()
		r.Use(NewCORS(cfg).Handler())
		r.GET("/ping", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		return r
	}

	t.Run("fail_closed_when_tools_origins_unset", func(t *testing.T) {
		r := newEngine(&entities.Config{
			CORSEnabled:        true,
			FrontendURL:        "https://app.example.com",
			CORSAllowedMethods: []string{"GET", "POST", "OPTIONS"},
			CORSAllowedHeaders: []string{"Authorization", "Content-Type"},
		})

		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("Origin", "https://tools.texau.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("allows_opt_in_tools_origin_and_frontend_origin", func(t *testing.T) {
		r := newEngine(&entities.Config{
			CORSEnabled:         true,
			FrontendURL:         "https://app.example.com",
			ToolsAllowedOrigins: []string{"https://tools.texau.com"},
			CORSAllowedMethods:  []string{"GET", "POST", "OPTIONS"},
			CORSAllowedHeaders:  []string{"Authorization", "Content-Type"},
		})

		// Opt-in tools origin is allowed
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("Origin", "https://tools.texau.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assert.Equal(t, "https://tools.texau.com", rec.Header().Get("Access-Control-Allow-Origin"))

		// Frontend origin still allowed
		req2 := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req2.Header.Set("Origin", "https://app.example.com")
		rec2 := httptest.NewRecorder()
		r.ServeHTTP(rec2, req2)
		assert.Equal(t, "https://app.example.com", rec2.Header().Get("Access-Control-Allow-Origin"))

		// Unlisted origin still rejected
		req3 := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req3.Header.Set("Origin", "https://evil.example.com")
		rec3 := httptest.NewRecorder()
		r.ServeHTTP(rec3, req3)
		assert.Empty(t, rec3.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("ignores_wildcard_in_tools_allowed_origins", func(t *testing.T) {
		r := newEngine(&entities.Config{
			CORSEnabled:         true,
			FrontendURL:         "https://app.example.com",
			ToolsAllowedOrigins: []string{"*"},
			CORSAllowedMethods:  []string{"GET", "POST", "OPTIONS"},
			CORSAllowedHeaders:  []string{"Authorization", "Content-Type"},
		})

		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})
}

func TestCORS_TopLevelFormPostNotBlocked(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(NewCORS(&entities.Config{
		CORSEnabled:        true,
		FrontendURL:        "https://app.example.com",
		CORSAllowedMethods: []string{"GET", "POST", "OPTIONS"},
		CORSAllowedHeaders: []string{"Authorization", "Content-Type"},
	}).Handler())
	r.POST("/api/v1/integrations/oauth/start", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/v1/other", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/proxy/integrations/oauth/start", func(c *gin.Context) { c.Status(http.StatusOK) })

	do := func(method, path, mode string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", "https://other.example.com")
		if mode != "" {
			req.Header.Set("Sec-Fetch-Mode", mode)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	ok := do(http.MethodPost, "/api/v1/integrations/oauth/start", "navigate")
	assert.Equal(t, http.StatusOK, ok.Code)
	assert.Empty(t, ok.Header().Get("Access-Control-Allow-Origin"))

	for _, tc := range []struct{ method, path, mode string }{
		{http.MethodPost, "/api/v1/integrations/oauth/start", "cors"},
		{http.MethodPost, "/api/v1/integrations/oauth/start", "no-cors"},
		{http.MethodPost, "/api/v1/integrations/oauth/start", ""},
		{http.MethodOptions, "/api/v1/integrations/oauth/start", "navigate"},
		{http.MethodPost, "/api/v1/other", "navigate"},
		{http.MethodPost, "/api/v1/other?x=/integrations/oauth/start", "navigate"},
		{http.MethodPost, "/proxy/integrations/oauth/start", "navigate"},
	} {
		assert.Equal(t, http.StatusForbidden, do(tc.method, tc.path, tc.mode).Code, "%s %s mode=%q", tc.method, tc.path, tc.mode)
	}
}
