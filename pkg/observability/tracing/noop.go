package tracing

import (
	"context"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// noopClient is a no-op tracing client
type noopClient struct {
	tracer trace.Tracer
}

// noopTracer is stateless, so one shared instance is safe for concurrent use. Lazily assigning
// n.tracer per call raced when many workers started spans at once.
var noopTracer = noop.NewTracerProvider().Tracer("noop")

func (n *noopClient) StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return n.GetTracer().Start(ctx, name, opts...)
}

func (n *noopClient) EndSpan(span trace.Span)                                           {}
func (n *noopClient) SetSpanAttribute(span trace.Span, key string, value interface{})  {}
func (n *noopClient) SetSpanError(span trace.Span, err error)                          {}
func (n *noopClient) AddSpanEvent(span trace.Span, name string, attrs map[string]interface{}) {}
func (n *noopClient) SpanFromContext(ctx context.Context) trace.Span                   { return trace.SpanFromContext(ctx) }
func (n *noopClient) GetTracer() trace.Tracer {
	if n.tracer != nil {
		return n.tracer
	}
	return noopTracer
}
func (n *noopClient) Shutdown(ctx context.Context) error { return nil }
