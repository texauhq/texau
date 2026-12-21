package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMaxBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(MaxBody())
	h := func(c *gin.Context) {
		b := make([]byte, 0)
		buf := make([]byte, 4096)
		for {
			n, err := c.Request.Body.Read(buf)
			b = append(b, buf[:n]...)
			if err != nil {
				if len(b) > 0 && err.Error() != "EOF" {
					c.Status(http.StatusRequestEntityTooLarge)
					return
				}
				break
			}
		}
		c.Status(http.StatusOK)
	}
	r.POST("/api/v1/auth/login", h)
	r.POST("/api/v1/tables/:id/rows", h)
	r.POST("/webhooks/:endpoint_id", h)
	r.POST("/api/v1/workspaces/:workspaceId/imports/upload", h)
	for _, p := range []string{"/api/v1/tables/:id/cell", "/api/v1/templates", "/api/v1/admin/packages", "/api/v1/prompts"} {
		r.POST(p, h)
	}
	do := func(path string, n int) int {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("a", n))))
		return w.Code
	}
	if c := do("/api/v1/auth/login", 3<<20); c != http.StatusRequestEntityTooLarge {
		t.Fatalf("login 3MiB: got %d", c)
	}
	if c := do("/api/v1/auth/login", 1<<20); c != http.StatusOK {
		t.Fatalf("login 1MiB: got %d", c)
	}
	if c := do("/api/v1/tables/x/rows", 5<<20); c != http.StatusOK {
		t.Fatalf("rows 5MiB: got %d", c)
	}
	for _, p := range []string{"/api/v1/tables/x/cell", "/api/v1/templates", "/api/v1/admin/packages", "/api/v1/prompts"} {
		if c := do(p, 5<<20); c != http.StatusOK {
			t.Fatalf("%s 5MiB: got %d", p, c)
		}
	}
	if c := do("/api/v1/workspaces/x/imports/upload", 12<<20); c != http.StatusOK {
		t.Fatalf("CSV upload delegated to handler: got %d", c)
	}
	if c := do("/webhooks/x", 12<<20); c != http.StatusOK {
		t.Fatalf("webhook uncapped here: got %d", c)
	}
}

func TestMultipartMediaTypeKeepsJSONBodyPolicy(t *testing.T) {
	for _, tt := range []struct {
		method, path, route string
		want                int64
	}{
		{http.MethodPost, "/api/v1/auth/login", "/api/v1/auth/login", 2 << 20},
		{http.MethodPost, "/api/v1/workspaces/w/imports/upload", "/api/v1/workspaces/:workspaceId/imports/upload", 0},
		{http.MethodPut, "/api/v1/workspaces/w/imports/upload", "/api/v1/workspaces/:workspaceId/imports/upload", 10 << 20},
		{http.MethodPost, "/api/v1/workspaces/w/imports/upload/other", "/api/v1/workspaces/:workspaceId/imports/upload/other", 10 << 20},
		{http.MethodPost, "/api/v1/workspaces/w/imports/csv-parity", "/api/v1/workspaces/:workspaceId/imports/csv-parity", 22 << 20},
		{http.MethodPost, "/webhooks/x/other", "/webhooks/:endpoint_id/other", 2 << 20},
	} {
		req := httptest.NewRequest(tt.method, tt.path, nil)
		req.Header.Set("Content-Type", "multipart/form-data")
		if got := maxBodyFor(req, tt.route); got != tt.want {
			t.Errorf("%s %s body limit = %d, want %d", tt.method, tt.path, got, tt.want)
		}
	}
}
