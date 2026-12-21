package utils

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	observability_tracing "github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
)

// SpanType represents different types of spans
type SpanType string

const (
	SpanTypeHandler  SpanType = "handler"
	SpanTypeService  SpanType = "service"
	SpanTypeData     SpanType = "data"
	SpanTypeExternal SpanType = "external"
)

// spanKindMap maps span types to OpenTelemetry span kinds
var spanKindMap = map[SpanType]trace.SpanKind{
	SpanTypeHandler:  trace.SpanKindInternal,
	SpanTypeService:  trace.SpanKindInternal,
	SpanTypeData:     trace.SpanKindInternal,
	SpanTypeExternal: trace.SpanKindClient,
}

// TracingHelper provides convenient methods for creating and managing spans
type TracingHelper struct {
	client observability_tracing.Client
	logger *logrus.Logger
}

// NewTracingHelper creates a new tracing helper
func NewTracingHelper(client observability_tracing.Client, logger *logrus.Logger) *TracingHelper {
	return &TracingHelper{
		client: client,
		logger: logger,
	}
}

// StartSpan starts a new span with the given type, domain, and operation
// Naming convention: {type}.{domain}.{operation}
// Returns the new context and span (span may be nil if tracing is disabled)
func (h *TracingHelper) StartSpan(ctx context.Context, spanType SpanType, domain, operation string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	if h.client == nil {
		return ctx, nil
	}

	spanName := fmt.Sprintf("%s.%s.%s", spanType, domain, operation)
	kind, ok := spanKindMap[spanType]
	if !ok {
		kind = trace.SpanKindInternal
	}

	spanCtx, span := h.client.StartSpan(ctx, spanName,
		trace.WithSpanKind(kind),
		trace.WithAttributes(attrs...),
	)

	return spanCtx, span
}

// EndSpan safely ends a span (handles nil spans)
func (h *TracingHelper) EndSpan(span trace.Span) {
	if h.client == nil || span == nil {
		return
	}
	h.client.EndSpan(span)
}

// SetSpanAttributes sets multiple attributes on a span
func (h *TracingHelper) SetSpanAttributes(span trace.Span, attrs ...attribute.KeyValue) {
	if h.client == nil || span == nil {
		return
	}
	for _, attr := range attrs {
		h.client.SetSpanAttribute(span, string(attr.Key), attr.Value.AsInterface())
	}
}

// SetSpanError marks a span as failed and records the error
func (h *TracingHelper) SetSpanError(span trace.Span, err error) {
	if h.client == nil || span == nil || err == nil {
		return
	}
	h.client.SetSpanError(span, err)
}

// SetSpanSuccess marks a span as successful
func (h *TracingHelper) SetSpanSuccess(span trace.Span) {
	if h.client == nil || span == nil {
		return
	}
	span.SetStatus(codes.Ok, "")
}

// AddSpanEvent adds an event to a span with attributes
func (h *TracingHelper) AddSpanEvent(span trace.Span, name string, attrs map[string]interface{}) {
	if h.client == nil || span == nil {
		return
	}
	h.client.AddSpanEvent(span, name, attrs)
}

// Common attribute key constants
const (
	AttrKeyUserID      = "user.id"
	AttrKeyOrgID       = "organization.id"
	AttrKeyWorkspaceID = "workspace.id"
	AttrKeyWorkflowID  = "workflow.id"
	AttrKeyTableID     = "table.id"
	AttrKeyRequestID   = "request.id"
	AttrKeyDBOperation = "db.operation"
	AttrKeyDBTable     = "db.table"
	AttrKeyRowCount    = "row.count"
	AttrKeyErrorType   = "error.type"
	AttrKeyExternalSvc = "external.service"
	AttrKeyExternalEP  = "external.endpoint"
	AttrKeyStatusCode  = "status.code"
)

// StringAttr creates a string attribute
func StringAttr(key, value string) attribute.KeyValue {
	return attribute.String(key, value)
}

// IntAttr creates an int attribute
func IntAttr(key string, value int) attribute.KeyValue {
	return attribute.Int(key, value)
}

// ==================== HANDLER HELPERS ====================

// StartHandlerSpan creates a handler span and automatically extracts common attributes from Gin context
func StartHandlerSpan(helper *TracingHelper, ctx *gin.Context, domain, operation string) (trace.Span, func()) {
	spanCtx, span := helper.StartSpan(
		ctx.Request.Context(),
		SpanTypeHandler,
		domain,
		operation,
	)

	// Update Gin request context with the span context
	ctx.Request = ctx.Request.WithContext(spanCtx)

	// Extract common attributes from Gin context
	var attrs []attribute.KeyValue

	// User ID (from auth middleware)
	if userID := ctx.GetString("user_id"); userID != "" {
		attrs = append(attrs, StringAttr(AttrKeyUserID, userID))
	}

	// Workspace ID (from header or context)
	if workspaceID := ctx.GetString("workspace_id"); workspaceID != "" {
		attrs = append(attrs, StringAttr(AttrKeyWorkspaceID, workspaceID))
	} else if workspaceID := ctx.GetHeader("X-Workspace-Id"); workspaceID != "" {
		attrs = append(attrs, StringAttr(AttrKeyWorkspaceID, workspaceID))
	}

	// Request ID
	if requestID := ctx.GetString("request_id"); requestID != "" {
		attrs = append(attrs, StringAttr(AttrKeyRequestID, requestID))
	}

	// Set all attributes at once
	if len(attrs) > 0 {
		helper.SetSpanAttributes(span, attrs...)
	}

	// Return span and a cleanup function
	cleanup := func() {
		helper.EndSpan(span)
	}

	return span, cleanup
}

// AddPaginationAttributes adds pagination attributes to a span
func AddPaginationAttributes(helper *TracingHelper, span trace.Span, page, limit int) {
	helper.SetSpanAttributes(span,
		IntAttr("pagination.page", page),
		IntAttr("pagination.limit", limit),
	)
}

// AddFilterAttributes adds filter attributes to a span
func AddFilterAttributes(helper *TracingHelper, span trace.Span, hasFilter bool) {
	if hasFilter {
		helper.SetSpanAttributes(span,
			StringAttr("filter.active", "true"),
		)
	}
}

// AddSearchAttributes adds search attributes to a span
func AddSearchAttributes(helper *TracingHelper, span trace.Span, hasSearch bool) {
	if hasSearch {
		helper.SetSpanAttributes(span,
			StringAttr("search.active", "true"),
		)
	}
}

// AddSortAttributes adds sort attributes to a span
func AddSortAttributes(helper *TracingHelper, span trace.Span, sortBy, sortOrder string) {
	if sortBy != "" {
		helper.SetSpanAttributes(span,
			StringAttr("sort.column", sortBy),
			StringAttr("sort.order", sortOrder),
		)
	}
}
