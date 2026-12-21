package tracing

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/jaeger"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.4.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/credentials"
)

// Client defines the tracing client interface
type Client interface {
	StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span)
	EndSpan(span trace.Span)
	SetSpanAttribute(span trace.Span, key string, value interface{})
	SetSpanError(span trace.Span, err error)
	AddSpanEvent(span trace.Span, name string, attrs map[string]interface{})
	SpanFromContext(ctx context.Context) trace.Span
	GetTracer() trace.Tracer
	Shutdown(ctx context.Context) error
}

// Config represents tracing configuration
type Config struct {
	ServiceName    string
	ServiceVersion string
	Enabled        bool
	SamplingRate   float64 // 0.0 to 1.0
	Exporter       ExporterConfig
	Attributes     map[string]string // Custom resource attributes
}

// ExporterType defines the type of trace exporter
type ExporterType string

const (
	ExporterJaeger ExporterType = "jaeger"
	ExporterOTLP   ExporterType = "otlp" // OTLP gRPC exporter (for Signoz, Tempo, etc.)
	ExporterNoop   ExporterType = "noop"
)

// ExporterConfig represents exporter configuration
type ExporterConfig struct {
	Type     ExporterType
	Endpoint string            // Jaeger or OTLP endpoint (e.g., ingest.signoz.cloud:443)
	Insecure bool              // Use insecure connection (no TLS)
	Headers  map[string]string // Headers for OTLP exporter (e.g., signoz-ingestion-key)
}

// client implements the Client interface
type client struct {
	tracer   trace.Tracer
	provider *sdktrace.TracerProvider
	config   Config
}

// NewClient creates a new tracing client
func NewClient(cfg Config) (Client, error) {
	if !cfg.Enabled {
		return &noopClient{}, nil
	}

	// Create exporter based on type
	var exporter sdktrace.SpanExporter
	var err error

	switch cfg.Exporter.Type {
	case ExporterJaeger:
		exporter, err = jaeger.New(
			jaeger.WithCollectorEndpoint(jaeger.WithEndpoint(cfg.Exporter.Endpoint)),
		)
		if err != nil {
			return nil, err
		}
	case ExporterOTLP:
		// OTLP gRPC exporter for Signoz, Tempo, etc.
		opts := []otlptracegrpc.Option{
			otlptracegrpc.WithEndpoint(cfg.Exporter.Endpoint),
		}

		// Add headers if provided (e.g., signoz-ingestion-key)
		if len(cfg.Exporter.Headers) > 0 {
			opts = append(opts, otlptracegrpc.WithHeaders(cfg.Exporter.Headers))
		}

		// Configure TLS
		if cfg.Exporter.Insecure {
			opts = append(opts, otlptracegrpc.WithInsecure())
		} else {
			opts = append(opts, otlptracegrpc.WithTLSCredentials(credentials.NewClientTLSFromCert(nil, "")))
		}

		exporter, err = otlptracegrpc.New(context.Background(), opts...)
		if err != nil {
			return nil, err
		}
	default:
		return &noopClient{}, nil
	}

	// Create resource with custom attributes
	attrs := []attribute.KeyValue{
		semconv.ServiceNameKey.String(cfg.ServiceName),
		semconv.ServiceVersionKey.String(cfg.ServiceVersion),
	}

	// Add custom attributes if provided
	for k, v := range cfg.Attributes {
		attrs = append(attrs, attribute.String(k, v))
	}

	res, err := resource.New(
		context.Background(),
		resource.WithAttributes(attrs...),
	)
	if err != nil {
		return nil, err
	}

	// Create sampler
	var sampler sdktrace.Sampler
	if cfg.SamplingRate >= 1.0 {
		sampler = sdktrace.AlwaysSample()
	} else if cfg.SamplingRate <= 0 {
		sampler = sdktrace.NeverSample()
	} else {
		sampler = sdktrace.TraceIDRatioBased(cfg.SamplingRate)
	}

	// Create trace provider
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sampler),
	)

	// Set global provider
	otel.SetTracerProvider(provider)

	// Set W3C trace context propagation for distributed tracing
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// Create tracer
	tracer := provider.Tracer(cfg.ServiceName)

	return &client{
		tracer:   tracer,
		provider: provider,
		config:   cfg,
	}, nil
}

// StartSpan starts a new span
func (c *client) StartSpan(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return c.tracer.Start(ctx, name, opts...)
}

// EndSpan ends a span
func (c *client) EndSpan(span trace.Span) {
	if span != nil {
		span.End()
	}
}

// SetSpanAttribute sets an attribute on a span
func (c *client) SetSpanAttribute(span trace.Span, key string, value interface{}) {
	if span == nil {
		return
	}

	switch v := value.(type) {
	case string:
		span.SetAttributes(attribute.String(key, v))
	case int:
		span.SetAttributes(attribute.Int(key, v))
	case int64:
		span.SetAttributes(attribute.Int64(key, v))
	case float64:
		span.SetAttributes(attribute.Float64(key, v))
	case bool:
		span.SetAttributes(attribute.Bool(key, v))
	default:
		span.SetAttributes(attribute.String(key, "unsupported_type"))
	}
}

// SetSpanError records an error on a span
func (c *client) SetSpanError(span trace.Span, err error) {
	if span != nil && err != nil {
		span.RecordError(err)
	}
}

// AddSpanEvent adds an event to a span
func (c *client) AddSpanEvent(span trace.Span, name string, attrs map[string]interface{}) {
	if span == nil {
		return
	}

	attributes := make([]attribute.KeyValue, 0, len(attrs))
	for k, v := range attrs {
		switch val := v.(type) {
		case string:
			attributes = append(attributes, attribute.String(k, val))
		case int:
			attributes = append(attributes, attribute.Int(k, val))
		case int64:
			attributes = append(attributes, attribute.Int64(k, val))
		case float64:
			attributes = append(attributes, attribute.Float64(k, val))
		case bool:
			attributes = append(attributes, attribute.Bool(k, val))
		}
	}

	span.AddEvent(name, trace.WithAttributes(attributes...))
}

// SpanFromContext extracts the span from context
func (c *client) SpanFromContext(ctx context.Context) trace.Span {
	return trace.SpanFromContext(ctx)
}

// GetTracer returns the tracer
func (c *client) GetTracer() trace.Tracer {
	return c.tracer
}

// Shutdown gracefully shuts down the trace provider
func (c *client) Shutdown(ctx context.Context) error {
	if c.provider != nil {
		return c.provider.Shutdown(ctx)
	}
	return nil
}
