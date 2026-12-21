package data

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

// startDataOperationSpan creates a span for data layer operations
func (m *PostgresManager) startDataOperationSpan(ctx context.Context, operation string) (context.Context, trace.Span) {
	// Return original context and nil span if tracing client is not initialized
	if m.TracingClient == nil {
		return ctx, nil
	}

	spanName := "workflow.data." + operation
	spanCtx, span := m.TracingClient.StartSpan(ctx, spanName,
		trace.WithSpanKind(trace.SpanKindInternal),
	)

	m.TracingClient.SetSpanAttribute(span, "db.operation", operation)

	return spanCtx, span
}

// setSpanError marks the span as error
func (m *PostgresManager) setSpanError(span trace.Span, err error) {
	// Skip if tracing client is not initialized or span is nil
	if m.TracingClient == nil || span == nil {
		return
	}

	m.TracingClient.SetSpanError(span, err)
	m.TracingClient.SetSpanAttribute(span, "error", true)
}

// endSpan ends the span
func (m *PostgresManager) endSpan(span trace.Span) {
	// Skip if tracing client is not initialized or span is nil
	if m.TracingClient == nil || span == nil {
		return
	}

	m.TracingClient.EndSpan(span)
}

// setSpanAttribute safely sets a span attribute (handles nil tracing client and span)
func (m *PostgresManager) setSpanAttribute(span trace.Span, key string, value interface{}) {
	// Skip if tracing client is not initialized or span is nil
	if m.TracingClient == nil || span == nil {
		return
	}

	m.TracingClient.SetSpanAttribute(span, key, value)
}
