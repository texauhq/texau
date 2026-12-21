package middleware

import (
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// Logging middleware
type Logging struct {
	logger *clients.Logger
}

// NewLogging creates a new logging middleware
func NewLogging(logger *clients.Logger) *Logging {
	return &Logging{logger: logger}
}

// Handler returns the Gin logging middleware handler
func (l *Logging) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := redactQuery(c.Request.URL.RawQuery)

		// Get request ID from context
		requestID := c.GetString("request_id")

		// Process request
		c.Next()

		// Calculate latency
		duration := time.Since(start)

		// Log request
		l.logger.WithFields(c.Request.Context(), map[string]interface{}{
			"method":      c.Request.Method,
			"path":        path,
			"query":       query,
			"remote_addr": c.ClientIP(),
			"status":      c.Writer.Status(),
			"size":        c.Writer.Size(),
			"duration_ms": duration.Milliseconds(),
			"request_id":  requestID,
			"user_agent":  c.Request.UserAgent(),
		}).Info("HTTP request")

		// Log errors if any
		if len(c.Errors) > 0 {
			for _, err := range c.Errors {
				l.logger.WithFields(c.Request.Context(), map[string]interface{}{
					"error":      err.Error(),
					"request_id": requestID,
				}).Error("Request error")
			}
		}
	}
}

// safeQueryKeys are the only query parameters whose values are logged. Every
// other value is redacted because OAuth codes, webhook signatures and tokens
// travel in the query string.
var safeQueryKeys = map[string]bool{"page": true, "limit": true, "offset": true, "page_size": true, "sort": true, "order": true}

// redactQuery keeps parameter names and masks the values of all but safeQueryKeys.
func redactQuery(raw string) string {
	if raw == "" {
		return ""
	}
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return "[REDACTED]"
	}
	for k := range vals {
		if !safeQueryKeys[strings.ToLower(k)] {
			vals[k] = []string{"[REDACTED]"}
		}
	}
	return vals.Encode()
}
