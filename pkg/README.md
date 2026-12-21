# Shared Packages

Common packages for Texau V3 Workflows services.

## Packages

### [clients](./clients/) - Infrastructure Clients (v0.1.0)
Common infrastructure clients with consistent interfaces.

**Included:**
- RabbitMQ (with auto-reconnection)
- Redis Cache (with graceful degradation)
- LRU Cache (thread-safe, in-memory)
- PostgreSQL (GORM)
- AWS SSM (with caching)
- AWS S3

### [observability](./observability/) - Observability Tools (v0.1.0)
Logging, metrics, and tracing for all services.

**Included:**
- Logger with stack trace support
- Prometheus metrics client
- OpenTelemetry distributed tracing

### [semantic_formatter](./semantic_formatter/) - Semantic Formatting (existing)
Data type detection and formatting using Cohere embeddings.

## Local setup

The services use the modules in this checkout. From the repository root, run the tests with Go 1.26 or later.

```sh
go -C pkg/clients test ./...
go -C pkg/observability test ./...
```

## Quick Start

```go
import (
    "github.com/texauhq/texau-v3-workflows/pkg/clients/rabbitmq"
    "github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

logger := logging.NewLogger(logging.Config{Level: logrus.InfoLevel})
rmqClient, _ := rabbitmq.NewClient(cfg, logger)
```
