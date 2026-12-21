package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"go.opentelemetry.io/otel/trace"
)

// TracingMiddleware wraps HTTP handlers with tracing
type TracingMiddleware struct {
	tracingClient tracing.Client
}

// NewTracingMiddleware creates a new tracing middleware
func NewTracingMiddleware(tracingClient tracing.Client) *TracingMiddleware {
	return &TracingMiddleware{
		tracingClient: tracingClient,
	}
}

// Wrap returns an http.Handler that wraps h with tracing
func (tm *TracingMiddleware) Wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()

		// Create span for the HTTP request
		spanName := fmt.Sprintf("%s %s", r.Method, r.URL.Path)
		ctx, span := tm.tracingClient.StartSpan(r.Context(), spanName,
			trace.WithSpanKind(trace.SpanKindServer),
		)
		defer tm.tracingClient.EndSpan(span)

		// Add HTTP attributes
		tm.tracingClient.SetSpanAttribute(span, "http.method", r.Method)
		tm.tracingClient.SetSpanAttribute(span, "http.url", r.URL.String())
		tm.tracingClient.SetSpanAttribute(span, "http.route", r.URL.Path)
		tm.tracingClient.SetSpanAttribute(span, "http.scheme", r.URL.Scheme)
		tm.tracingClient.SetSpanAttribute(span, "http.host", r.Host)
		tm.tracingClient.SetSpanAttribute(span, "http.user_agent", r.UserAgent())
		tm.tracingClient.SetSpanAttribute(span, "http.client_ip", r.RemoteAddr)

		// Create response writer wrapper to capture status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		// Store context with span in request
		r = r.WithContext(ctx)

		// Process request
		h.ServeHTTP(rw, r)

		// Calculate duration
		duration := time.Since(startTime)

		// Add response attributes
		tm.tracingClient.SetSpanAttribute(span, "http.status_code", rw.statusCode)
		tm.tracingClient.SetSpanAttribute(span, "http.response_size", rw.bytesWritten)
		tm.tracingClient.SetSpanAttribute(span, "http.duration_ms", duration.Milliseconds())

		// Mark span as error if status >= 400
		if rw.statusCode >= 400 {
			tm.tracingClient.SetSpanAttribute(span, "error", true)
			tm.tracingClient.SetSpanAttribute(span, "http.status_class", fmt.Sprintf("%dxx", rw.statusCode/100))
		}
	})
}

// WrapFunc wraps an http.HandlerFunc with tracing
func (tm *TracingMiddleware) WrapFunc(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tm.Wrap(h).ServeHTTP(w, r)
	}
}

// StartConsumerSpan starts a span for RabbitMQ consumer message processing
func (tm *TracingMiddleware) StartConsumerSpan(ctx context.Context, queueName, messageID string) (context.Context, trace.Span) {
	spanName := fmt.Sprintf("rabbitmq.consume %s", queueName)
	newCtx, span := tm.tracingClient.StartSpan(ctx, spanName,
		trace.WithSpanKind(trace.SpanKindConsumer),
	)

	// Add messaging attributes
	tm.tracingClient.SetSpanAttribute(span, "messaging.system", "rabbitmq")
	tm.tracingClient.SetSpanAttribute(span, "messaging.destination", queueName)
	tm.tracingClient.SetSpanAttribute(span, "messaging.message_id", messageID)
	tm.tracingClient.SetSpanAttribute(span, "messaging.operation", "process")

	return newCtx, span
}

// responseWriter wraps http.ResponseWriter to capture status code and bytes written
type responseWriter struct {
	http.ResponseWriter
	statusCode   int
	bytesWritten int64
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	n, err := rw.ResponseWriter.Write(b)
	rw.bytesWritten += int64(n)
	return n, err
}
