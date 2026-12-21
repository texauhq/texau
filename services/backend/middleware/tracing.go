package middleware

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

// Tracing middleware for HTTP requests and handlers
type Tracing struct {
	tracingClient tracing.Client
	tracingHelper *utils.TracingHelper
}

// NewTracing creates a new tracing middleware
// Note: metricsClient parameter is kept for FX dependency injection compatibility
func NewTracing(tracingClient tracing.Client, logger *clients.Logger) *Tracing {
	return &Tracing{
		tracingClient: tracingClient,
		tracingHelper: utils.NewTracingHelper(tracingClient, logger.Logger),
	}
}

// Handler returns a Gin middleware that creates spans for HTTP requests and handlers
func (t *Tracing) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		if t.tracingClient == nil {
			c.Next()
			return
		}

		// 1. Create HTTP-level span (parent span)
		httpSpanName := fmt.Sprintf("%s %s", c.Request.Method, c.FullPath())
		httpCtx, httpSpan := t.tracingClient.StartSpan(c.Request.Context(), httpSpanName,
			trace.WithSpanKind(trace.SpanKindServer),
		)
		defer t.tracingClient.EndSpan(httpSpan)

		// Add HTTP attributes
		t.tracingClient.SetSpanAttribute(httpSpan, "http.method", c.Request.Method)
		t.tracingClient.SetSpanAttribute(httpSpan, "http.url", c.Request.URL.String())
		t.tracingClient.SetSpanAttribute(httpSpan, "http.route", c.FullPath())
		t.tracingClient.SetSpanAttribute(httpSpan, "http.scheme", c.Request.URL.Scheme)
		t.tracingClient.SetSpanAttribute(httpSpan, "http.host", c.Request.Host)
		t.tracingClient.SetSpanAttribute(httpSpan, "http.user_agent", c.Request.UserAgent())
		t.tracingClient.SetSpanAttribute(httpSpan, "http.client_ip", c.ClientIP())

		// Add request ID if available
		if requestID := c.GetString("request_id"); requestID != "" {
			t.tracingClient.SetSpanAttribute(httpSpan, "request.id", requestID)
		}

		// Add user ID if available (from auth middleware)
		if userID := c.GetString("user_id"); userID != "" {
			t.tracingClient.SetSpanAttribute(httpSpan, "user.id", userID)
		}

		// Add workspace ID if available
		if workspaceID := c.GetString("workspace_id"); workspaceID != "" {
			t.tracingClient.SetSpanAttribute(httpSpan, "workspace.id", workspaceID)
		}

		// 2. Create handler-level span (child span)
		domain, operation := extractDomainAndOperation(c.FullPath())
		handlerCtx, handlerSpan := t.tracingHelper.StartSpan(
			httpCtx,
			utils.SpanTypeHandler,
			domain,
			operation,
		)
		defer t.tracingHelper.EndSpan(handlerSpan)

		// Extract and set common attributes on handler span
		var attrs []attribute.KeyValue
		if userID := c.GetString("user_id"); userID != "" {
			attrs = append(attrs, utils.StringAttr(utils.AttrKeyUserID, userID))
		}
		if workspaceID := c.GetString("workspace_id"); workspaceID != "" {
			attrs = append(attrs, utils.StringAttr(utils.AttrKeyWorkspaceID, workspaceID))
		} else if workspaceID := c.GetHeader("X-Workspace-Id"); workspaceID != "" {
			attrs = append(attrs, utils.StringAttr(utils.AttrKeyWorkspaceID, workspaceID))
		}
		if requestID := c.GetString("request_id"); requestID != "" {
			attrs = append(attrs, utils.StringAttr(utils.AttrKeyRequestID, requestID))
		}
		if len(attrs) > 0 {
			t.tracingHelper.SetSpanAttributes(handlerSpan, attrs...)
		}

		// Store context with both spans in Gin context
		c.Request = c.Request.WithContext(handlerCtx)

		// Process request
		c.Next()

		// Add response attributes to HTTP span
		statusCode := c.Writer.Status()
		responseSize := int64(c.Writer.Size())

		t.tracingClient.SetSpanAttribute(httpSpan, "http.status_code", statusCode)
		t.tracingClient.SetSpanAttribute(httpSpan, "http.response_size", responseSize)

		// Mark spans as success or error based on response status
		if statusCode >= 400 {
			t.tracingClient.SetSpanAttribute(httpSpan, "error", true)
			t.tracingClient.SetSpanAttribute(httpSpan, "http.status_class", fmt.Sprintf("%dxx", statusCode/100))

			// Add error details if available
			if len(c.Errors) > 0 {
				t.tracingClient.SetSpanError(httpSpan, c.Errors.Last().Err)
				t.tracingClient.SetSpanAttribute(httpSpan, "error.message", c.Errors.Last().Error())
				t.tracingHelper.SetSpanError(handlerSpan, c.Errors.Last().Err)
			} else if err, exists := c.Get("error"); exists {
				if e, ok := err.(error); ok {
					t.tracingHelper.SetSpanError(handlerSpan, e)
				}
			}
		} else {
			t.tracingHelper.SetSpanSuccess(handlerSpan)
		}
	}
}

// extractDomainAndOperation extracts domain and operation from Gin route path
// Examples:
//
//	/api/v1/tables/:tableId/data -> domain: "table", operation: "get_data"
//	/api/v1/workflows/:workflowId -> domain: "workflow", operation: "get"
//	/api/v1/users/profile -> domain: "user", operation: "get_profile"
func extractDomainAndOperation(fullPath string) (domain, operation string) {
	// Remove /api/v1 prefix
	path := strings.TrimPrefix(fullPath, "/api/v1/")
	path = strings.TrimPrefix(path, "/api/")

	// Split by /
	parts := strings.Split(path, "/")

	if len(parts) == 0 {
		return "unknown", "unknown"
	}

	// First part is the domain (e.g., "tables", "workflows", "users")
	// Convert to singular form for consistency
	domain = strings.TrimSuffix(parts[0], "s")

	// Determine operation based on remaining parts
	if len(parts) == 1 {
		// /api/v1/workflows -> "list" or "create" (depends on HTTP method, default to "list")
		operation = "list"
	} else if len(parts) == 2 {
		// /api/v1/workflows/:workflowId -> "get"
		if strings.HasPrefix(parts[1], ":") {
			operation = "get"
		} else {
			// /api/v1/users/profile -> "get_profile"
			operation = "get_" + parts[1]
		}
	} else if len(parts) >= 3 {
		// /api/v1/tables/:tableId/data -> "get_data"
		// /api/v1/workflows/:workflowId/execute -> "execute"
		operation = strings.Join(parts[2:], "_")
	}

	return domain, operation
}
