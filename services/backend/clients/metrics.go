package clients

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
)

// MetricsShutdownFunc is a function that shuts down the metrics provider
type MetricsShutdownFunc func(context.Context) error

// MetricsClient contains all metrics components
type MetricsClient struct {
	ShutdownFunc MetricsShutdownFunc
}

// NewMetricsClient initializes all metrics (OTLP export, runtime metrics)
// Returns a MetricsClient with shutdown function
func NewMetricsClient(config *entities.Config, logger *Logger) (*MetricsClient, error) {
	// Initialize OTLP metrics exporter
	shutdownFunc, err := initOTLPMetrics(config, logger)
	if err != nil {
		return nil, err
	}

	// Initialize automatic runtime metrics
	if err := InitRuntimeMetrics(logger); err != nil {
		return nil, fmt.Errorf("failed to initialize runtime metrics: %w", err)
	}

	return &MetricsClient{
		ShutdownFunc: shutdownFunc,
	}, nil
}

// initOTLPMetrics initializes OTLP metrics export
// Returns a shutdown function that should be called on application exit
func initOTLPMetrics(config *entities.Config, logger *Logger) (MetricsShutdownFunc, error) {
	// OTLP metrics export is disabled
	logger.Logger.Info("OTLP metrics export is disabled")
	return func(context.Context) error { return nil }, nil
}

// ShutdownMetrics gracefully shuts down the metrics exporter
func ShutdownMetrics(ctx context.Context, metricsClient *MetricsClient, logger *Logger) error {
	if metricsClient == nil || metricsClient.ShutdownFunc == nil {
		return nil
	}

	logger.Logger.Info("Shutting down metrics exporter...")
	if err := metricsClient.ShutdownFunc(ctx); err != nil {
		logger.Logger.WithError(err).Error("Failed to shutdown metrics exporter")
		return err
	}

	logger.Logger.Info("Metrics exporter shutdown successfully")
	return nil
}

// InitRuntimeMetrics initializes automatic Go runtime metrics collection
// This uses OpenTelemetry's built-in runtime instrumentation which automatically collects:
// - Runtime memory stats (heap, stack, gc)
// - Goroutine counts
// - CPU stats
// - GC stats
func InitRuntimeMetrics(logger *Logger) error {
	// Start automatic runtime metrics collection
	if err := runtime.Start(runtime.WithMinimumReadMemStatsInterval(runtime.DefaultMinimumReadMemStatsInterval)); err != nil {
		return err
	}

	logger.Logger.Info("Automatic Go runtime metrics collection started")
	return nil
}
