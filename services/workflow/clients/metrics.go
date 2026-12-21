package clients

import (
	"context"
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
)

// MetricsShutdownFunc is a function that shuts down the metrics provider
type MetricsShutdownFunc func(context.Context) error

// MetricsClient contains all metrics components including custom Prometheus metrics
type MetricsClient struct {
	ShutdownFunc MetricsShutdownFunc

	// Job metrics
	TotalJobs      prometheus.Counter
	CompletedJobs  prometheus.Counter
	FailedJobs     prometheus.Counter
	JobDuration    prometheus.Histogram
	JobsInProgress prometheus.Gauge

	// Processor column metrics
	TotalProcessorColumns     prometheus.Counter
	CompletedProcessorColumns prometheus.Counter
	FailedProcessorColumns    prometheus.Counter
	ProcessorColumnDuration   prometheus.Histogram

	// Row processing metrics
	TotalRowsProcessed    prometheus.Counter
	RowProcessingDuration prometheus.Histogram

	// Column execution metrics by type
	ColumnExecutionTotal    *prometheus.CounterVec
	ColumnExecutionDuration *prometheus.HistogramVec
	ColumnExecutionErrors   *prometheus.CounterVec
}

// NewMetricsClient initializes all metrics (OTLP export, runtime metrics, custom Prometheus metrics)
// Returns a MetricsClient with shutdown function and custom metrics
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

	// Initialize custom Prometheus metrics
	client := &MetricsClient{
		ShutdownFunc: shutdownFunc,

		// Job metrics
		TotalJobs: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_jobs_total",
			Help: "Total number of workflow jobs started",
		}),
		CompletedJobs: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_jobs_completed_total",
			Help: "Total number of workflow jobs completed successfully",
		}),
		FailedJobs: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_jobs_failed_total",
			Help: "Total number of workflow jobs that failed",
		}),
		JobDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "workflow_job_duration_seconds",
			Help:    "Duration of workflow job execution in seconds",
			Buckets: prometheus.ExponentialBuckets(0.1, 2, 10), // 0.1s to ~100s
		}),
		JobsInProgress: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "workflow_jobs_in_progress",
			Help: "Number of workflow jobs currently in progress",
		}),

		// Processor column metrics
		TotalProcessorColumns: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_processor_columns_total",
			Help: "Total number of processor columns executed",
		}),
		CompletedProcessorColumns: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_processor_columns_completed_total",
			Help: "Total number of processor columns completed successfully",
		}),
		FailedProcessorColumns: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_processor_columns_failed_total",
			Help: "Total number of processor columns that failed",
		}),
		ProcessorColumnDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "workflow_processor_column_duration_seconds",
			Help:    "Duration of processor column execution in seconds",
			Buckets: prometheus.ExponentialBuckets(0.01, 2, 10), // 0.01s to ~10s
		}),

		// Row processing metrics
		TotalRowsProcessed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "workflow_rows_processed_total",
			Help: "Total number of workflow rows processed",
		}),
		RowProcessingDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "workflow_row_processing_duration_seconds",
			Help:    "Duration of row processing in seconds",
			Buckets: prometheus.ExponentialBuckets(0.05, 2, 10), // 0.05s to ~50s
		}),

		// Column execution metrics by type
		ColumnExecutionTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "workflow_column_executions_total",
				Help: "Total number of column executions by type",
			},
			[]string{"column_type", "status"}, // status: success, failed
		),
		ColumnExecutionDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "workflow_column_execution_duration_seconds",
				Help:    "Duration of column execution by type in seconds",
				Buckets: prometheus.ExponentialBuckets(0.01, 2, 10),
			},
			[]string{"column_type"},
		),
		ColumnExecutionErrors: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "workflow_column_execution_errors_total",
				Help: "Total number of column execution errors by type and error reason",
			},
			[]string{"column_type", "error_type"},
		),
	}

	logger.Logger.Info("Custom Prometheus metrics initialized successfully")

	return client, nil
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

// RecordJobStarted increments total jobs and jobs in progress
func (m *MetricsClient) RecordJobStarted() {
	m.TotalJobs.Inc()
	m.JobsInProgress.Inc()
}

// RecordJobCompleted increments completed jobs and decrements jobs in progress
func (m *MetricsClient) RecordJobCompleted(durationSeconds float64) {
	m.CompletedJobs.Inc()
	m.JobsInProgress.Dec()
	m.JobDuration.Observe(durationSeconds)
}

// RecordJobFailed increments failed jobs and decrements jobs in progress
func (m *MetricsClient) RecordJobFailed(durationSeconds float64) {
	m.FailedJobs.Inc()
	m.JobsInProgress.Dec()
	m.JobDuration.Observe(durationSeconds)
}

// RecordProcessorColumnStarted increments total processor columns
func (m *MetricsClient) RecordProcessorColumnStarted() {
	m.TotalProcessorColumns.Inc()
}

// RecordProcessorColumnCompleted increments completed processor columns
func (m *MetricsClient) RecordProcessorColumnCompleted(durationSeconds float64) {
	m.CompletedProcessorColumns.Inc()
	m.ProcessorColumnDuration.Observe(durationSeconds)
}

// RecordProcessorColumnFailed increments failed processor columns
func (m *MetricsClient) RecordProcessorColumnFailed(durationSeconds float64) {
	m.FailedProcessorColumns.Inc()
	m.ProcessorColumnDuration.Observe(durationSeconds)
}

// RecordRowProcessed increments total rows processed
func (m *MetricsClient) RecordRowProcessed(durationSeconds float64) {
	m.TotalRowsProcessed.Inc()
	m.RowProcessingDuration.Observe(durationSeconds)
}

// RecordColumnExecution records column execution metrics by type
func (m *MetricsClient) RecordColumnExecution(columnType string, success bool, durationSeconds float64) {
	status := "success"
	if !success {
		status = "failed"
	}
	m.ColumnExecutionTotal.WithLabelValues(columnType, status).Inc()
	m.ColumnExecutionDuration.WithLabelValues(columnType).Observe(durationSeconds)
}

// RecordColumnError records column execution error by type
func (m *MetricsClient) RecordColumnError(columnType string, errorType string) {
	m.ColumnExecutionErrors.WithLabelValues(columnType, errorType).Inc()
}
