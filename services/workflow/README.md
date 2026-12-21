# Texau V3 Workflows Engine

A production-grade, event-driven workflow execution engine built in Go that orchestrates complex data processing pipelines with multi-provider waterfall patterns, concurrent execution, and comprehensive caching strategies.

## Overview

**Texau V3 Workflows** is a distributed microservice that processes workflow requests from RabbitMQ, executing multi-step data enrichment pipelines with:

- DAG-based workflow execution with dependency management
- Multi-provider waterfall patterns with automatic failover
- Concurrent row and column processing
- Multi-layer caching (LRU + Redis + PostgreSQL)
- Template-based workflow creation and cloning
- OAuth2 authentication with token refresh
- Comprehensive execution tracking and logging

## Key Use Cases

- **Lead Enrichment Pipelines**: Email → Contact Info → Company Data → Social Profiles
- **Multi-Provider Orchestration**: Try providers in priority order with automatic failover
- **Concurrent Data Processing**: Process thousands of records with credit/rate-limit management
- **Template-Based Workflows**: Create reusable workflow templates and clone instances

## Architecture

### Event-Driven Microservice Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                  DEPENDENCY INJECTION (Uber FX)                 │
└─────────────────────────────────────────────────────────────────┘
                                 ↓
┌──────────────┐     ┌──────────────┐     ┌──────────────┐
│ RabbitMQ     │     │ PostgreSQL    │     │ Redis        │
│ Consumer     │     │ Repository    │     │ Cache        │
└──────────────┘     └──────────────┘     └──────────────┘
        ↓                    ↓                     ↓
┌──────────────────────────────────────────────────────────┐
│         Message Dispatcher & Worker Pool                │
│  (Routes to Workflow or Template processor)             │
└──────────────────────────────────────────────────────────┘
        ↓                                        ↓
┌──────────────────────────┐      ┌──────────────────────────┐
│  WorkflowExecutor        │      │  TemplateProcessor       │
│  (DAG-based execution)   │      │  (YAML parsing & clone)  │
└──────────────────────────┘      └──────────────────────────┘
        ↓
┌──────────────────────────┐
│  Row Executor            │
│  (Per-row processing)    │
└──────────────────────────┘
        ↓
┌──────────────────────────┐
│  Column Executor         │
│  (Per-column logic)      │
└──────────────────────────┘
        ↓
┌──────────────────────────────────────────────────────────┐
│           Engine Factory & Specialized Engines           │
│  Static | Datasource | Processor | Derived | Output      │
└──────────────────────────────────────────────────────────┘
```

### Core Design Patterns

| Pattern | Implementation | Purpose |
|---------|----------------|---------|
| **Dependency Injection** | Uber FX | Decoupled components, testability, lifecycle management |
| **Repository** | `data.Manager` interface | Abstract database operations |
| **Factory** | `EngineFactory` | Create appropriate execution engine based on column type |
| **Strategy** | Engine interfaces | Different execution strategies per column type |
| **Chain of Responsibility** | Row → Column → Engine execution | Sequential processing with delegated logic |
| **Observer** | RabbitMQ consumer | Event-driven message processing |
| **Decorator** | LRU + Redis caching | Multi-layer caching with fallback |

## File Structure

```
texau-v3-workflows/
├── main.go                     # Application entry point with Uber FX setup
├── go.mod / go.sum             # Go module dependencies
├── Dockerfile                  # Multi-stage Docker build
├── docker-compose.yml          # Local dev services
├── Makefile                    # Build and deployment automation
├── .env.example                # Environment configuration template
│
├── clients/                    # External service clients
│   ├── config.go              # Load configuration from environment
│   ├── logger.go              # Structured logging with logrus
│   ├── postgres.go            # PostgreSQL connection & GORM setup
│   ├── rabbitmq.go            # RabbitMQ with auto-reconnect
│   ├── redis.go               # Redis client for distributed caching
│   ├── http_service.go        # HTTP server for health checks
│   └── lru_cache.go           # LRU cache client wrapper
│
├── consumer/                   # RabbitMQ message consumption
│   ├── consumer.go            # Worker pool & message dispatcher
│   └── validation.go          # Message validation logic
│
├── workflow/                   # Core workflow execution engine
│   ├── interface.go           # Executor interface
│   ├── executor.go            # Main workflow orchestration
│   ├── row_executor.go        # Per-row processing with dependencies
│   ├── column_executor.go     # Per-column execution with retries
│   └── enginefactory.go       # Engine factory pattern
│   │
│   └── engines/               # Specialized execution engines
│       ├── static/            # Static data retrieval
│       ├── datasource/        # External database/API data fetching
│       ├── processor/         # HTTP API calls with OAuth2
│       ├── derived/           # Formula evaluation (COALESCE, arithmetic)
│       └── output/            # Output formatting
│
├── template/                   # Template processing
│   ├── processor.go           # Template event processor
│   └── internal/
│       ├── handlers/          # New & clone request handlers
│       └── generator/         # YAML parsing & SQL generation
│
├── data/                       # Data persistence layer (Repository pattern)
│   ├── interface.go           # Manager interface definition
│   ├── template_repository.go # Template CRUD operations
│   ├── cell_data_repository.go # Cell data operations
│   └── clone_sql_generator.go # SQL generation for cloning
│
├── entities/                   # Domain models & data structures
│   ├── config.go              # Application configuration
│   ├── postgres.go            # Database entity models
│   ├── event.go               # Event/message models
│   ├── execution_context.go   # JobCache, RowCache, APICache
│   ├── cache.go               # Cache-related models
│   └── yaml_config.go         # YAML parsing models
│
├── lru/                        # In-memory LRU cache
│   ├── interface.go           # LRU cache interface
│   └── cache.go               # Thread-safe LRU implementation
│
├── redis/                      # Redis distributed cache
│   ├── interface.go           # Redis cache interface
│   └── cache.go               # Redis caching for configs
│
├── secrets/                    # Secrets management
│   └── interface.go           # Secrets manager interface
│
├── internal/                   # Internal utilities
│   └── lifecycle.go           # Application lifecycle management
│
└── utils/                      # Shared utilities
    ├── constants.go           # Error messages, status strings
    └── helpers.go             # Utility functions
```

## Workflow Execution Flow

### 1. Request to Execution

```
RabbitMQ Message → Dispatcher → WorkflowExecutor
  ↓
ExecuteWorkflow(jobID, tableInstanceID)
  ↓
Fetch TableColumns (workflow DAG definition)
  ↓
Create JobCache (shared across all rows)
  ├─ Column mapping (UUID → normalized key)
  ├─ Column sequence (execution order)
  └─ API response cache
  ↓
For each row:
  ↓
  Create RowCache (cell results for this row)
  ↓
  For each column in sequence:
    ↓
    Check: already completed? → skip
    Check: waterfall parent? → defer to end
    Check: waterfall provider with successful peer? → skip
    Check: dependencies met? (depends_on columns completed)
    Check: run conditions true? (formula evaluation)
    ↓
    ExecuteColumn → Get engine by type → Execute
    ↓
    Save result to CellData table
    Update RowCache
    ↓
    If waterfall provider succeeded → mark group successful
  ↓
  Execute deferred waterfall parents (COALESCE formulas)
  ↓
  Delete RowCache
  ↓
Delete JobCache
```

### 2. Waterfall Pattern Example

**Scenario:** Email enrichment with multiple providers

```
Column Structure:
  email_parent (waterfall parent)
    ├─ apollo_email (priority 1, waterfall_group: email_group)
    ├─ hunter_email (priority 2, waterfall_group: email_group)
    └─ clearbit_email (priority 3, waterfall_group: email_group)

Execution:
  1. Defer email_parent (has waterfall_group but no parent)
  2. Execute apollo_email
     └─ Success → mark email_group as successful
  3. Execute hunter_email
     └─ Check: email_group already successful? → SKIP
  4. Execute clearbit_email (skipped)
  5. Execute email_parent (deferred)
     └─ COALESCE({{apollo_email}}, {{hunter_email}}, {{clearbit_email}})
     └─ Returns first non-null value (the first provider's result)
```

## Specialized Engines

### Static Engine
- **Column Type:** `static`
- **Purpose:** Retrieve input/immutable data
- **Example:** Email field, company name

### Datasource Engine
- **Column Type:** `data_source`
- **Purpose:** Fetch data from external databases/APIs
- **Status:** Implementation pending

### Processor Engine (Most Complex)
- **Column Type:** `processor`
- **Purpose:** Execute HTTP API calls with full orchestration
- **Features:**
  - Action registry lookup (from Redis/DB)
  - OAuth2 token generation & refresh
  - Template variable substitution (URL, headers, body)
  - Retry logic with exponential backoff
  - LRU cache for API responses (avoid duplicate calls)
  - JSONPath extraction from responses
  - Credit consumption tracking
  - Waterfall provider support

**Authentication Types:**
- `none` - No authentication
- `api_key` - Static API keys (query, header, or body)
- `bearer_token` - Bearer token injection
- `oauth2` - OAuth2 with token refresh flow

### Derived Engine
- **Column Type:** `derived`
- **Purpose:** Compute values from other columns using formulas
- **Formula Types:**
  - `COALESCE({{col1}}, {{col2}}, {{col3}})` - First non-null value
  - Arithmetic: `{{price}} * {{quantity}}`
  - String operations: `CONCAT({{first}}, ' ', {{last}})`
  - Conditional: `IF({{status}} == 'active', 'yes', 'no')`

### Output Engine
- **Column Type:** `out`
- **Purpose:** Format final output results
- **Status:** Implementation pending

## Caching Strategy

### Multi-Layer Caching

| Layer | Scope | Speed | Lifetime | Use Case |
|-------|-------|-------|----------|----------|
| **LRU Cache** | In-process | Sub-millisecond | Job/row lifetime | Cell results, API responses |
| **Redis Cache** | Distributed | ~1-5ms | TTL (1 hour default) | ActionRegistry, ActionPackage, WaterfallTemplate |
| **PostgreSQL** | Persistent | ~10-50ms | Permanent | Authoritative data source |

### LRU Cache Structure

**Job-Level Cache** (shared across all rows):
```go
JobCache {
  Columns: map[columnID]*TableColumn
  ColumnSequence: []string
  ColumnMapping: map[normalizedKey]UUID
  APICache: map[actionID]*APIResponseCacheEntry
}
```

**Row-Level Cache** (per-row execution):
```go
RowCache {
  Columns: map[columnID]*ColumnCacheEntry
  APICache: map[actionID]*APIResponseCacheEntry
}
```

### Cache Benefits
- Avoid re-executing same column for same row
- Avoid repeat API calls within a job
- Faster than Redis for frequently accessed data
- No network latency for in-process cache

## Database Schema

### Core Tables

#### CellData
```sql
CREATE TABLE public."CellData" (
  id UUID PRIMARY KEY,
  rowId UUID NOT NULL,
  columnId UUID NOT NULL,
  jobId UUID,
  value VARCHAR,                          -- Generic value
  valueText TEXT,                         -- Text storage
  valueNumber DECIMAL,                    -- Numeric storage
  valueBoolean BOOLEAN,                   -- Boolean storage
  valueDate TIMESTAMPTZ,                  -- Date storage
  valueJson JSONB,                        -- JSON storage
  processingStatus VARCHAR(50),           -- idle|pending|processing|completed|failed|condition_not_met|skipped
  errorMessage TEXT,
  rowResponse JSONB,                      -- Full API response
  creditsConsumed INT DEFAULT 0,
  waterfallSuccessfulProviderId UUID,
  waterfallExecutionLog JSONB DEFAULT '[]',
  createdAt TIMESTAMPTZ,
  updatedAt TIMESTAMPTZ,
  INDEX idx_cell_row_col (rowId, columnId)
);
```

#### TableTemplate
```sql
CREATE TABLE public."TableTemplate" (
  id UUID PRIMARY KEY,
  templateKey VARCHAR(100) UNIQUE,
  templateName VARCHAR(255),
  nodes JSONB NOT NULL,                   -- Column definitions (DAG)
  metadata JSONB NOT NULL,
  graphStructure JSONB DEFAULT '{}',      -- DAG edge structure
  isSystemTemplate BOOLEAN DEFAULT false,
  isPublic BOOLEAN DEFAULT false,
  tags TEXT[],
  usageCount INT DEFAULT 0,
  createdAt TIMESTAMPTZ,
  updatedAt TIMESTAMPTZ
);
```

## Configuration

### Environment Variables

```bash
# Database
DB_HOST=localhost
DB_PORT=5432
DB_NAME=temporal_workflows
DB_USER=postgres
DB_PASSWORD=postgres

# Redis
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=""
REDIS_DB=0

# RabbitMQ
RABBITMQ_URL=amqp://guest:guest@localhost:5672/
# Canonical default:
RABBITMQ_QUEUE=table.run.queue
# Note: The queue will be auto-created on startup if it doesn't exist (durable, non-auto-delete).

# Application
APP_ENV=development
LOG_LEVEL=info
SERVER_PORT=8080
WORKER_POOL_SIZE=10

# Provider APIs
APOLLO_API_KEY=your_key
HUNTER_API_KEY=your_key
ACCOUNT_ACTION1={"api_key":"value"}
```

## Getting Started

### Local setup

Follow the [quick start](../../README.md#quick-start) to clone the public repository and start the stack. From the repository root, check service health and follow the workflow logs.

```sh
docker compose ps
docker compose logs -f workflow
```

## Create the RabbitMQ queue (required)

```bash
# Using rabbitmqadmin (inside the container)
docker exec -it texau-rabbitmq rabbitmqadmin declare queue name=${RABBITMQ_QUEUE:-workflow_triggers} durable=true

# Or via HTTP API
curl -u guest:guest -H "content-type: application/json" \
  -X PUT "http://localhost:15672/api/queues/%2F/${RABBITMQ_QUEUE:-workflow_triggers}" \
  -d '{"durable":true}'
```

## Publish a test message (RabbitMQ HTTP API)

```bash
# Workflow event example (compact JSON, one line)
docker exec -it texau-rabbitmq rabbitmqadmin publish routing_key=${RABBITMQ_QUEUE:-workflow_triggers} payload='{"event_type":"workflow","table_instance_id":"ti-uuid","job_id":"job-uuid","user_id":"user-uuid","organization_id":"org-uuid","row_ids":["row-uuid-1","row-uuid-2"],"timestamp":"2025-01-01T00:00:00Z"}'

# Template clone example
docker exec -it texau-rabbitmq rabbitmqadmin publish routing_key=${RABBITMQ_QUEUE:-workflow_triggers} payload='{"event_type":"template","user_id":"user-uuid","organization_id":"org-uuid","row_ids":[],"template_event":{"request_type":"clone","template_id":"template-uuid","table_instance_id":"table-instance-uuid","workspace_id":"workspace-uuid"}}'
```

## Key Technologies

| Technology | Version | Purpose |
|------------|---------|---------|
| **Go** | 1.23+ | Modern language with generics |
| **Uber FX** | v1.20.0 | Dependency injection framework |
| **PostgreSQL** | Latest | Primary data store |
| **GORM** | v1.25.5 | ORM for type-safe queries |
| **RabbitMQ** | 3.x | Message queue (AMQP) |
| **Redis** | Latest | Distributed cache |
| **Logrus** | v1.9.3 | Structured JSON logging |
| **Docker** | Latest | Containerization |
| **OJG** | v1.27.0 | JSONPath extraction |

## Error Handling & Resilience

| Scenario | Handling |
|----------|----------|
| **API call fails** | Retry up to 3x with exponential backoff |
| **Dependency not met** | Skip column (status: condition_not_met) |
| **Waterfall provider fails** | Try next provider in sequence |
| **RabbitMQ disconnects** | Auto-reconnect with exponential backoff |
| **Database error** | Log error, fail the cell |
| **Cache miss** | Fallback to database query |

## Development

### Available Make Commands

```bash
make help           # Show all available commands
make build          # Build the application binary
make run            # Run application locally
make test           # Run all tests
make services       # Start external services
make stop           # Stop all services
make status         # Check service status
make clean          # Clean build artifacts
```

## Production Deployment

### Docker Build

```bash
# Build production image
docker build -t texau-workflow-engine:latest .

# Run container
docker run -d \
  --name texau-workflow-engine \
  -p 8080:8080 \
  --env-file .env \
  texau-workflow-engine:latest
```

### Horizontal Scaling

```bash
# Scale with Docker Compose
docker-compose up -d --scale workflow-engine=3

# Check status
docker-compose ps

# View logs
docker-compose logs -f workflow-engine
```

### Monitoring

- **Health Check**: `GET /health`
- **Logs**: Structured JSON logging (logrus)
- **Metrics**: Database execution logs, step/provider stats
- **Graceful Shutdown**: Handles SIGTERM/SIGINT

## Key Benefits

- **Production-Ready**: Built with Uber FX, GORM, comprehensive error handling
- **Scalable**: Worker pool, concurrent processing, horizontal scaling
- **Comprehensive Caching**: Multi-layer caching (LRU + Redis + DB)
- **Provider Waterfall**: Automatic failover with priority-based selection
- **Clean Architecture**: Repository pattern, dependency injection, interfaces
- **Observable**: Structured logging, health checks, execution tracking
- **Configurable**: All settings via environment variables
- **Database-Driven**: Workflow configs in PostgreSQL, no code changes needed
- **Template-Based**: Reusable workflow templates with cloning support

## License

[Add license information]

## Contributing

[Add contribution guidelines]

---
**Built for Texau V3 Platform - A production-ready, scalable workflow execution engine**
 