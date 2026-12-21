package workflow

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

// startWorkflowSpan creates a span for workflow execution
func (we *WorkflowExecutor) startWorkflowSpan(ctx context.Context, jobID, tableInstanceID string) (context.Context, trace.Span) {
	// Return original context and nil span if tracing client is not initialized
	if we.tracingClient == nil {
		return ctx, nil
	}

	spanCtx, span := we.tracingClient.StartSpan(ctx, "workflow.execute",
		trace.WithSpanKind(trace.SpanKindInternal),
	)

	we.tracingClient.SetSpanAttribute(span, "workflow.job_id", jobID)
	we.tracingClient.SetSpanAttribute(span, "workflow.table_instance_id", tableInstanceID)

	return spanCtx, span
}

// startRowExecutionSpan creates a span for row execution
func (we *WorkflowExecutor) startRowExecutionSpan(ctx context.Context, rowID string, rowIndex int, columnCount int) (context.Context, trace.Span) {
	// Return original context and nil span if tracing client is not initialized
	if we.tracingClient == nil {
		return ctx, nil
	}

	spanCtx, span := we.tracingClient.StartSpan(ctx, "workflow.execute_row",
		trace.WithSpanKind(trace.SpanKindInternal),
	)

	we.tracingClient.SetSpanAttribute(span, "workflow.row_id", rowID)
	we.tracingClient.SetSpanAttribute(span, "workflow.row_index", rowIndex)
	we.tracingClient.SetSpanAttribute(span, "workflow.column_count", columnCount)

	return spanCtx, span
}

// startColumnExecutionSpan creates a span for column execution
func (we *WorkflowExecutor) startColumnExecutionSpan(ctx context.Context, columnID, columnType string, rowID string) (context.Context, trace.Span) {
	// Return original context and nil span if tracing client is not initialized
	if we.tracingClient == nil {
		return ctx, nil
	}

	spanCtx, span := we.tracingClient.StartSpan(ctx, "workflow.execute_column",
		trace.WithSpanKind(trace.SpanKindInternal),
	)

	we.tracingClient.SetSpanAttribute(span, "workflow.column_id", columnID)
	we.tracingClient.SetSpanAttribute(span, "workflow.column_type", columnType)
	we.tracingClient.SetSpanAttribute(span, "workflow.row_id", rowID)

	return spanCtx, span
}

// startEngineExecutionSpan creates a span for engine execution
func (we *WorkflowExecutor) startEngineExecutionSpan(ctx context.Context, engineType, actionID string) (context.Context, trace.Span) {
	// Return original context and nil span if tracing client is not initialized
	if we.tracingClient == nil {
		return ctx, nil
	}

	spanName := "workflow.engine." + engineType
	spanCtx, span := we.tracingClient.StartSpan(ctx, spanName,
		trace.WithSpanKind(trace.SpanKindInternal),
	)

	we.tracingClient.SetSpanAttribute(span, "workflow.engine_type", engineType)
	we.tracingClient.SetSpanAttribute(span, "workflow.action_id", actionID)

	return spanCtx, span
}

// setSpanError marks the span as error
func (we *WorkflowExecutor) setSpanError(span trace.Span, err error) {
	// Skip if tracing client is not initialized or span is nil
	if we.tracingClient == nil || span == nil {
		return
	}

	we.tracingClient.SetSpanError(span, err)
	we.tracingClient.SetSpanAttribute(span, "error", true)
}

// endSpan ends the span
func (we *WorkflowExecutor) endSpan(span trace.Span) {
	// Skip if tracing client is not initialized or span is nil
	if we.tracingClient == nil || span == nil {
		return
	}

	we.tracingClient.EndSpan(span)
}
