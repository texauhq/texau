# pkg/observability

Observability tools for Texau V3 Workflows services - logging, metrics, and distributed tracing.

## Version

Current: v0.1.0

## Packages

- **logging** - Enhanced logger with stack trace support
- **metrics** - Prometheus metrics client
- **tracing** - OpenTelemetry distributed tracing client

## Local setup

The services use the modules in this checkout. From the repository root, run the tests with Go 1.26 or later.

```sh
go -C pkg/observability test ./...
```

## Usage

### Logging with Stack Trace

```go
import "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"

logger := logging.NewLogger(logging.Config{
    Level: logrus.InfoLevel,
    StackTrace: logging.StackTraceConfig{
        Enabled:  true,
        MinLevel: logrus.ErrorLevel,
    },
})

// Regular logging
logger.Info(ctx, "Processing workflow")

// Error with stack trace (automatic)
logger.Error(ctx, "Failed to process workflow")

// Manual stack trace
logger.WithStack(2).Error("Critical error occurred")
```

### Prometheus Metrics

```go
import "github.com/texauhq/texau-v3-workflows/pkg/observability/metrics"

metricsClient := metrics.NewClient(metrics.Config{
    Namespace: "texau",
    Subsystem: "backend",
    Enabled:   true,
})

// Counter
metricsClient.IncrementCounter("api_requests_total", map[string]string{
    "method": "GET",
    "status": "200",
})

// Histogram
metricsClient.ObserveHistogram("request_duration_seconds", duration.Seconds(), nil)

// Gauge
metricsClient.SetGauge("active_workflows", float64(count), nil)
```

### Distributed Tracing

```go
import "github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"

tracingClient := tracing.NewClient(tracing.Config{
    ServiceName:  "texau-backend",
    Enabled:      true,
    SamplingRate: 1.0,
    Exporter: tracing.ExporterConfig{
        Type:     tracing.ExporterJaeger,
        Endpoint: "http://localhost:14268/api/traces",
    },
})

// Start span
ctx, span := tracingClient.StartSpan(ctx, "ProcessWorkflow")
defer span.End()

// Add attributes
tracingClient.SetSpanAttribute(span, "workflow.id", workflowID)

// Record error
if err != nil {
    tracingClient.SetSpanError(span, err)
}
```

## Features

### Logging
- ✅ Structured JSON logging
- ✅ Automatic stack trace for errors
- ✅ Context-aware logging
- ✅ Configurable log levels
- ✅ Custom formatter support

### Metrics
- ✅ Prometheus integration
- ✅ Counters, Gauges, Histograms, Summaries
- ✅ Label support
- ✅ HTTP metrics endpoint
- ✅ Custom collectors

### Tracing
- ✅ OpenTelemetry integration
- ✅ Jaeger/Zipkin export
- ✅ Automatic span propagation
- ✅ Context-based tracing
- ✅ Configurable sampling

## License

MIT
