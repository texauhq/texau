package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	csvUploadRoute     = "/api/v1/workspaces/:workspaceId/imports/upload"
	webhookIngestRoute = "/webhooks/:endpoint_id"
	csvParityRoute     = "/api/v1/workspaces/:workspaceId/imports/csv-parity"

	// defaultMaxBodyBytes caps JSON bodies on every route that has no larger cap of its own.
	defaultMaxBodyBytes int64 = 2 << 20
	// largeMaxBodyBytes caps the routes that carry rows, cells and column configs.
	largeMaxBodyBytes int64 = 10 << 20
)

// MaxBody caps request bodies. The CSV upload and webhook ingestion handlers enforce
// their own limits. Row, cell and column routes get a larger cap.
func MaxBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && c.Request.Body != http.NoBody {
			if limit := maxBodyFor(c.Request, c.FullPath()); limit > 0 {
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
			}
		}
		c.Next()
	}
}

func maxBodyFor(r *http.Request, route string) int64 {
	if r.Method == http.MethodPost {
		switch route {
		case csvUploadRoute, webhookIngestRoute:
			return 0
		case csvParityRoute:
			return 22 << 20
		}
	}
	path := r.URL.Path
	for _, seg := range []string{"/columns", "/waterfall-groups", "/rows", "/cell", "/imports", "/templates", "/save-as-template", "/admin/", "/prompts", "/views", "/chats"} {
		if strings.Contains(path, seg) {
			return largeMaxBodyBytes
		}
	}
	return defaultMaxBodyBytes
}
