package metrics

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.4.0"
	"google.golang.org/grpc/credentials"
)

// OTLPConfig represents OTLP metrics exporter configuration for Signoz
type OTLPConfig struct {
	Enabled        bool              // Enable OTLP metrics export
	Endpoint       string            // OTLP endpoint (e.g., ingest.signoz.cloud:443)
	Insecure       bool              // Use insecure connection (no TLS)
	Headers        map[string]string // Headers (e.g., signoz-ingestion-key)
	ServiceName    string            // Service name
	ServiceVersion string            // Service version
	Environment    string            // Deployment environment
}

// InitOTLPMetrics initializes OTLP metrics exporter and sets global MeterProvider
// Returns a shutdown function that should be called on application exit
func InitOTLPMetrics(ctx context.Context, cfg OTLPConfig) (func(context.Context) error, error) {
	if !cfg.Enabled {
		return func(context.Context) error { return nil }, nil
	}

	// Configure OTLP gRPC exporter options
	opts := []otlpmetricgrpc.Option{
		otlpmetricgrpc.WithEndpoint(cfg.Endpoint),
	}

	// Add headers if provided (e.g., signoz-ingestion-key)
	if len(cfg.Headers) > 0 {
		opts = append(opts, otlpmetricgrpc.WithHeaders(cfg.Headers))
	}

	// Configure TLS
	if cfg.Insecure {
		opts = append(opts, otlpmetricgrpc.WithInsecure())
	} else {
		opts = append(opts, otlpmetricgrpc.WithTLSCredentials(credentials.NewClientTLSFromCert(nil, "")))
	}

	// Create OTLP gRPC metrics exporter
	exporter, err := otlpmetricgrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP metrics exporter: %w", err)
	}

	// Create resource with service name, version, and environment
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String(cfg.ServiceName),
			semconv.ServiceVersionKey.String(cfg.ServiceVersion),
			semconv.DeploymentEnvironmentKey.String(cfg.Environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create MeterProvider with periodic reader (exports every 10 seconds for testing)
	meterProvider := metric.NewMeterProvider(
		metric.WithResource(res),
		metric.WithReader(metric.NewPeriodicReader(exporter,
			metric.WithInterval(10*time.Second), // Export metrics every 10 seconds (testing)
		)),
	)

	// Set global MeterProvider
	otel.SetMeterProvider(meterProvider)

	// Return shutdown function
	return meterProvider.Shutdown, nil
}
