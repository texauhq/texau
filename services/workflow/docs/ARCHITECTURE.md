# Texau V3 Workflow Service - Architecture Documentation

## Table of Contents
1. [Overview](#overview)
2. [Service Architecture](#service-architecture)
3. [Core Components](#core-components)
4. [Execution Flow](#execution-flow)
5. [Engine System](#engine-system)
6. [Data Models](#data-models)
7. [Database Schema](#database-schema)
8. [Integration Points](#integration-points)
9. [Configuration & Initialization](#configuration--initialization)
10. [Advanced Features](#advanced-features)
11. [Scalability & Performance](#scalability--performance)
12. [Development Guide](#development-guide)
13. [Directory Structure](#directory-structure)

---

## Overview

The Texau V3 Workflow Service is a **production-grade, event-driven microservice** built in Go that orchestrates the execution of complex data workflows. It processes jobs by executing rows through a **Directed Acyclic Graph (DAG)** of column operations, where each column represents a distinct data transformation or API call.

### Key Characteristics
- **Language**: Go 1.26
- **Architecture**: Event-driven microservice with RabbitMQ integration
- **Dependency Injection**: Uber FX framework
- **Database**: PostgreSQL with GORM ORM
- **Caching**: Three-layer (LRU → Redis → PostgreSQL)
- **Messaging**: RabbitMQ with auto-reconnect
- **Secrets Management**: AWS Secrets Manager
- **Analytics**: PostHog event tracking

### Core Capabilities
- **Parallel Row Processing**: Execute multiple rows concurrently
- **DAG-Based Execution**: Dependency-aware column execution
- **Waterfall Pattern**: Multi-provider failover with automatic selection
- **Credential Management**: OAuth2 token handling and refresh
- **Type System**: Dynamic column types with type-specific configurations
- **Resilience**: Retries, timeouts, circuit breakers

---

## Service Architecture

### High-Level Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        External Systems                          │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐       │
│  │ RabbitMQ │  │PostgreSQL│  │  Redis   │  │   AWS    │       │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘  │ Secrets  │       │
└───────┼─────────────┼─────────────┼─────────┴────┬─────────────┘
        │             │             │              │
┌───────▼─────────────▼─────────────▼──────────────▼──────────────┐
│                    Workflow Service                              │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │                     Consumer Layer                        │   │
│  │         (RabbitMQ Message Handler)                        │   │
│  └────────────────────────┬─────────────────────────────────┘   │
│                           │                                      │
│  ┌────────────────────────▼─────────────────────────────────┐   │
│  │              Workflow Executor (Job Level)                │   │
│  │  • Job Validation                                         │   │
│  │  • Parallel/Sequential Row Processing                     │   │
│  │  • Job Cache Management                                   │   │
│  └────────────────────────┬─────────────────────────────────┘   │
│                           │                                      │
│  ┌────────────────────────▼─────────────────────────────────┐   │
│  │               Row Executor (Row Level)                    │   │
│  │  • DAG Construction                                       │   │
│  │  • Dependency Resolution                                  │   │
│  │  • Column Execution Orchestration                         │   │
│  └────────────────────────┬─────────────────────────────────┘   │
│                           │                                      │
│  ┌────────────────────────▼─────────────────────────────────┐   │
│  │            Column Executor (Column Level)                 │   │
│  │  • Retry Logic                                            │   │
│  │  • Error Handling                                         │   │
│  │  • Engine Invocation                                      │   │
│  └────────────────────────┬─────────────────────────────────┘   │
│                           │                                      │
│  ┌────────────────────────▼─────────────────────────────────┐   │
│  │                   Engine Layer                            │   │
│  │  ┌────────┐ ┌────────┐ ┌────────┐ ┌────────┐ ┌────────┐│   │
│  │  │ Static │ │Datasrc │ │Process │ │Derived │ │ Output ││   │
│  │  │ Engine │ │ Engine │ │ Engine │ │ Engine │ │ Engine ││   │
│  │  └────────┘ └────────┘ └────────┘ └────────┘ └────────┘│   │
│  └──────────────────────────────────────────────────────────┘   │
│                                                                  │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │                   Data Layer                              │   │
│  │  • Repositories (Manager Interface)                       │   │
│  │  • GORM Models                                            │   │
│  │  • Cache Abstraction                                      │   │
│  └──────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────┘
```

### Request Flow

```
RabbitMQ Message → Consumer → WorkflowExecutor → RowExecutor
                                                      ↓
                              ColumnExecutor ← DAG Resolution
                                     ↓
                            Engine (Static/Datasource/Processor/Derived/Output)
                                     ↓
                              CellData Storage
```

---

## Core Components

### 1. WorkflowExecutor
**Location**: [processor/executor.go](../processor/executor.go)

**Responsibilities**:
- Job-level orchestration
- Row parallelization control
- Job cache management
- Job status updates
- Milestone award checks
- Final event publishing

**Key Features**:
- Configurable row parallelization (default: 4 concurrent rows)
- Job cache creation (shared across all rows)
- Deferred waterfall parent execution
- Job cancellation handling
- PostHog event tracking

**Complexity**: 600+ lines

---

### 2. RowExecutor
**Location**: [processor/row_executor.go](../processor/row_executor.go)

**Responsibilities**:
- DAG construction from column dependencies
- Topological sorting
- Per-row cache management
- Column execution in dependency order
- Error propagation

**Key Algorithms**:
- **DAG Construction**: Build dependency graph from `RunSettings.Dependencies`
- **Topological Sort**: Ensure columns execute in correct order
- **Circular Dependency Detection**: Prevent infinite loops
- **Deferred Execution**: Handle waterfall parent columns separately

**Complexity**: 1,100+ lines

**Example DAG**:
```
Input → Extract Email → Validate Email → Send Email
  ↓                                          ↑
  └──────────────────────────────────────────┘
         (dependency chain)
```

---

### 3. ColumnExecutor
**Location**: [processor/column_executor.go](../processor/column_executor.go)

**Responsibilities**:
- Single column execution
- Retry logic (up to 3 attempts)
- Error handling and logging
- Cell data persistence
- Credit tracking

**Retry Strategy**:
- Max retries: 3
- Retry on transient errors
- Exponential backoff (configurable)

**Complexity**: 200+ lines

---

### 4. Consumer
**Location**: [consumer/consumer.go](../consumer/consumer.go)

**Responsibilities**:
- RabbitMQ connection management
- Message consumption and routing
- Auto-reconnect on connection loss
- Message acknowledgment
- Graceful shutdown

**Message Types**:
- `execute_job`: Trigger workflow execution
- `cancel_job`: Stop running job

**Key Features**:
- Automatic reconnection with backoff
- Prefetch count: 1 (process one job at a time)
- Manual acknowledgment (only after successful processing)

---

## Execution Flow

### Complete Job Execution Flow

```
1. Message Arrives
   ├─ Consumer receives from RabbitMQ
   └─ Validates message schema

2. Job Initialization
   ├─ WorkflowExecutor.ExecuteJob() called
   ├─ Fetch TableInstance (job metadata)
   ├─ Fetch TableColumns (workflow definition)
   ├─ Create JobCache (shared state)
   └─ Load API definitions, sequences, configs

3. Row Processing (Parallel/Sequential)
   ├─ For each row in parallel (worker pool):
   │   ├─ Create RowCache (row-specific state)
   │   ├─ RowExecutor.ExecuteRow() called
   │   ├─ Build DAG from column dependencies
   │   ├─ Topological sort
   │   └─ Execute columns in order:
   │       ├─ ColumnExecutor.ExecuteColumn()
   │       ├─ Determine engine by column type
   │       ├─ Execute engine with retries
   │       ├─ Store CellData (result)
   │       └─ Update RowCache
   └─ Wait for all rows to complete

4. Deferred Execution
   └─ Execute waterfall parent columns (if any)

5. Job Finalization
   ├─ Update JobQueue status (completed/failed)
   ├─ Check and award milestones
   ├─ Publish job completion event
   └─ Track PostHog analytics

6. Cleanup
   └─ Release resources
```

### Column Execution Details

```
ColumnExecutor.ExecuteColumn(column, row, jobCache, rowCache)
   │
   ├─ Check execution conditions (RunSettings.Condition)
   ├─ Resolve dependencies from RowCache
   ├─ Create ExecutionRequest
   │
   ├─ Select Engine by column type:
   │   ├─ STATIC → StaticEngine
   │   ├─ DATASOURCE → DatasourceEngine
   │   ├─ PROCESSOR → ProcessorEngine
   │   ├─ DERIVED → DerivedEngine
   │   └─ OUTPUT → OutputEngine
   │
   ├─ Execute with retry (up to 3 attempts)
   │   └─ Engine.Execute(request) → ExecutionResult
   │
   ├─ Store CellData:
   │   ├─ job_id, row_number, column_id
   │   ├─ value (JSONB)
   │   ├─ status (success/failed)
   │   ├─ credits_used
   │   └─ error_message (if failed)
   │
   └─ Update RowCache with result
```

---

## Engine System

The workflow service uses a **Factory Pattern** to dynamically create engines based on column types. Each engine implements the `Engine` interface.

### Engine Interface

Implement [ColumnEngine](../processor/engines/interface.go). `Validate` checks the node configuration, `GetType` identifies the engine and `Execute` processes a cell. See the [static engine](../processor/engines/static/engine.go) and [its tests](../processor/engines/static/engine_test.go).

### 1. Static Engine
**Location**: [processor/engines/static/engine.go](../processor/engines/static/engine.go)

**Purpose**: Retrieve input data from the row's initial payload.

**Config Schema**:
```json
{
  "field_path": "user.email"  // JSONPath to extract from row data
}
```

**Example**:
- Row Data: `{"user": {"email": "test@example.com"}}`
- Field Path: `"user.email"`
- Result: `"test@example.com"`

**Complexity**: 100 lines

---

### 2. Datasource Engine
**Location**: [processor/engines/datasource/engine.go](../processor/engines/datasource/engine.go)

**Purpose**: Fetch data from external APIs and populate table rows with results. Datasource columns act as "data providers" — a single API call returns an array of results, and each result becomes a row in the table.

**Execution Modes**:
- **Column-Level (Primary)**: Single API call, results distributed across rows via dynamic row expansion
- **Row-Level**: Skipped entirely — datasource columns and their children are not executed during row-level runs

**Config Schema**:
```json
{
  "action_id": "linkedin_search",
  "action_config_id": "search_config_123",
  "output_mapping": {
    "full_name": "child-column-uuid-1",
    "email": "child-column-uuid-2"
  }
}
```

**Features**:
- Single API execution per column (not per row)
- Dynamic row expansion when API returns more results than existing rows
- Child column auto-population from API response via OutputParameterSchema JSONPaths
- Position-preserving extraction (`utils.ExtractWithPositionPreservation`)
- Plan-limit enforcement for new row creation
- Transaction support (rows + cells created atomically)

**Key Files**:
- [processor/engines/datasource/engine.go](../processor/engines/datasource/engine.go) — API call execution, response processing, row-level child cell extraction
- [processor/datasource_executor.go](../processor/datasource_executor.go) — Column-level orchestration: execute-once logic, row expansion, bulk cell creation

**Complexity**: 1,100+ lines (engine) + 600 lines (executor)

#### Datasource Column-Level Execution Flow

```
executeDatasourceColumnOnce()
   │
   ├─ 1. Execute datasource API call (single call via engine)
   ├─ 2. Pre-extract child column values from full API response
   │      └─ For each output param in OutputParameterSchema:
   │            └─ ExtractWithPositionPreservation(fullResponse, outputPath)
   │            └─ Result: values[i] = value for row i
   │
   ├─ 3. reserveDatasourcePageRows, per API page: ReserveExpansionRowsWithCells picks
   │      blank rows, creates overflow rows and writes cells in one transaction under
   │      the table advisory lock (concurrent runs never fill the same blank rows):
   │      ├─ fewer blank rows than results → APPEND MODE
   │      └─ enough blank rows → UPDATE MODE
   │
   ├─ APPEND MODE:
   │   ├─ Fill existing empty rows with first N results
   │   ├─ Create new TableRow entities for remaining results
   │   ├─ For each row: save parent cell + child cells
   │   │   └─ buildChildCellsForRow(rowID, resultIndex, extractions)
   │   └─ New rows + cells created in single DB transaction
   │
   └─ UPDATE MODE:
       ├─ Update min(apiResults, emptyRows) rows
       ├─ For each row: save parent cell + child cells
       │   └─ buildChildCellsForRow(rowID, resultIndex, extractions)
       └─ Existing filled rows are never modified
```

#### Child Column Value Extraction

Child columns get their values from the parent datasource column's API response. The extraction uses the `outputPath` JSONPath from the `OutputParameterSchema` in `ActionRegistry`.

```
API Response (full):  { "results": [{"email": "a@b.com"}, {"email": "c@d.com"}] }
OutputParameterSchema: [{ "name": "email", "outputPath": "$.results[*].email" }]
OutputMapping:         { "email": "child-column-uuid" }

preExtractChildColumns() runs:
  ExtractWithPositionPreservation(fullResponse, "$.results[*].email")
  → ["a@b.com", "c@d.com"]

buildChildCellsForRow(row0, index=0, ...) → CellData{value: "a@b.com"}
buildChildCellsForRow(row1, index=1, ...) → CellData{value: "c@d.com"}
```

#### Row-Level Execution Skip

Datasource columns and their children are skipped during row-level execution (see [processor/row_executor.go](../processor/row_executor.go)):
- If `column.ColumnType == "data_source"` → skip, load existing cell into cache
- If `column.ParentColumnID` points to a datasource column → skip, load existing cell into cache
- This ensures downstream non-datasource columns can still reference cached values

---

### 3. Processor Engine
**Location**: [processor/engines/processor/engine.go](../processor/engines/processor/engine.go)

**Purpose**: Execute HTTP API calls with comprehensive error handling, OAuth2, and retries.

**Config Schema**:
```json
{
  "action_id": "find_email",
  "action_config_id": "linkedin_enrichment",
  "input_mapping": {
    "linkedin_url": "{{dependency.profile_url}}"
  },
  "credential_id": "cred_123",
  "timeout": 60,
  "retry_config": {
    "max_retries": 3,
    "backoff_multiplier": 2
  }
}
```

**Key Features**:
- **OAuth2 Token Management**: Automatic refresh via AWS Secrets Manager
- **API Call Caching**: LRU cache to avoid redundant calls
- **Waterfall Execution**: Try multiple providers in priority order
- **Async Polling**: Handle long-running async actions
- **Rate Limiting**: Respect API rate limits
- **Retry Logic**: Exponential backoff with jitter
- **Credit Tracking**: Track API call costs

**API Action Registry**:
Actions are defined in the `ActionRegistry` table with JSON schemas:
- Input schema (what data is required)
- Output schema (what data is returned)
- HTTP method, endpoint, headers
- Authentication requirements

**Waterfall Execution**:
```
Column Type: PROCESSOR_WATERFALL
  ├─ Provider 1 (Priority: 1) → Execute → Success? Done!
  ├─ Provider 2 (Priority: 2) → Execute → Failed? Try next
  └─ Provider 3 (Priority: 3) → Execute → Last attempt
```

**Complexity**: 1,000+ lines (most complex engine)

---

### 4. Derived Engine
**Location**: [processor/engines/derived/engine.go](../processor/engines/derived/engine.go)

**Purpose**: Execute formulas and transformations on dependency values.

**Supported Operations**:
- **COALESCE**: Return first non-null value
- **Arithmetic**: Add, subtract, multiply, divide
- **String Operations**: Concatenate, substring, upper, lower
- **Conditional Logic**: If-then-else

**Config Schema**:
```json
{
  "formula_type": "COALESCE",
  "formula": "COALESCE({{dep1}}, {{dep2}}, 'default')"
}
```

**Example**:
```javascript
// COALESCE example
Dependencies: {
  "email1": null,
  "email2": "found@example.com",
  "email3": "backup@example.com"
}
Formula: "COALESCE({{email1}}, {{email2}}, {{email3}})"
Result: "found@example.com"
```

**Complexity**: 80 lines

---

### 5. Output Engine
**Location**: [processor/engines/output/engine.go](../processor/engines/output/engine.go)

**Purpose**: Format and prepare final output values with semantic validation.

**Config Schema**:
```json
{
  "output_format": "json",
  "semantic_type": "email",
  "validation": true,
  "transformations": ["trim", "lowercase"]
}
```

**Semantic Types**:
- `email`: Email validation and normalization
- `phone`: Phone number formatting
- `url`: URL validation
- `date`: Date parsing and formatting
- `currency`: Currency formatting

**Features**:
- Type validation
- Format transformation
- Default value handling
- Error sanitization

**Complexity**: 200 lines

---

## Data Models

### Core Entities

[postgres.go](../entities/postgres.go) defines `TableInstanceData`, `TableColumn`, `CellData`, `JobQueue`, `ActionRegistry` and `WaterfallTemplate`. The [cache definitions](../entities/cache.go) distinguish state shared across the job (`JobCache`) from state for a single row (`RowCache`).

## Database Schema

### Key Tables

| Table | Purpose | Key Columns |
|-------|---------|-------------|
| `table_instances` | Job instances | `id`, `status`, `row_count`, `settings` |
| `table_columns` | Column definitions | `id`, `table_template_id`, `type`, `config`, `run_settings` |
| `cell_data` | Cell execution results | `job_id`, `row_number`, `column_id`, `value`, `status` |
| `job_queue` | Job execution tracking | `job_id`, `status`, `started_at`, `completed_at` |
| `action_registry` | API action definitions | `id`, `name`, `provider`, `input_schema`, `output_schema` |
| `organization_api_keys` | Credentials | `id`, `organization_id`, `provider`, `encrypted_value` |
| `waterfall_templates` | Multi-provider configs | `id`, `name`, `provider_configs` |

### Relationships

```
table_instances (1) ←→ (N) cell_data
table_columns (1) ←→ (N) cell_data
action_registry (1) ←→ (N) table_columns (via config.action_id)
waterfall_templates (1) ←→ (N) table_columns (via config.waterfall_id)
organization_api_keys (1) ←→ (N) table_columns (via config.credential_id)
```

---

## Integration Points

### 1. RabbitMQ
**Purpose**: Job queue and event messaging

**Exchanges & Queues**:
- Exchange: `workflow_exchange`
- Queue: `workflow_queue`
- Routing Key: `execute_job`, `cancel_job`

**Message Schema**:
```json
{
  "type": "execute_job",
  "payload": {
    "job_id": "abc123",
    "table_instance_id": "def456",
    "organization_id": "org789"
  }
}
```

**Configuration**:
- Connection: `amqp://localhost:5672`
- Prefetch: 1 (process one message at a time)
- Auto-reconnect: Yes
- Acknowledgment: Manual (after successful processing)

---

### 2. PostgreSQL
**Purpose**: Primary data store

**Connection**:
- GORM ORM
- Connection pooling (max 25 connections)
- Auto-migration on startup
- Repository pattern for abstraction

**Key Operations**:
- Fetch job metadata
- Fetch column definitions
- Store cell results
- Update job status
- Credential retrieval

---

### 3. Redis
**Purpose**: Distributed caching

**Cached Data**:
- Column configurations (TTL: 1 hour)
- Action registry (TTL: 1 hour)
- Organization settings (TTL: 30 minutes)

**Cache Strategy**:
```
Request → Check LRU → Check Redis → Check PostgreSQL
                ↓          ↓             ↓
            Cache Hit  Cache Hit    Cache Miss → Store in Redis & LRU
```

---

### 4. AWS Secrets Manager
**Purpose**: Secure credential and OAuth2 token storage

**Stored Data**:
- API keys
- OAuth2 access tokens
- OAuth2 refresh tokens
- Database credentials

**Key Operations**:
- Retrieve credentials by ID
- Store/update OAuth2 tokens
- Automatic token refresh

---

### 5. Backend gRPC Service
**Purpose**: Business logic integration

**Location**: [clients/grpc_client.go](../clients/grpc_client.go)

**RPC Methods**:
- `CheckMilestones(organizationID, jobID)`: Award milestones after job completion
- `ValidatePermissions(organizationID, actionID)`: Check if org can use action
- `TrackUsage(organizationID, credits)`: Track credit consumption

---

### 6. PostHog Analytics
**Purpose**: Event tracking and analytics

**Tracked Events**:
- `job_started`
- `job_completed`
- `job_failed`
- `row_executed`
- `api_call_made`
- `credits_consumed`

**Event Properties**:
- Organization ID
- Job ID
- Duration
- Status
- Error details (if failed)

---

## Configuration & Initialization

### Environment Variables
**Location**: [clients/config.go](../clients/config.go)

```bash
# Database
DB_HOST=localhost
DB_PORT=5432
DB_NAME=texau_workflows
DB_USER=postgres
DB_PASSWORD=secret

# Redis
REDIS_HOST=localhost
REDIS_PORT=6379

# RabbitMQ
RABBITMQ_URL=amqp://guest:guest@localhost:5672/

# AWS
AWS_REGION=us-east-1
AWS_SECRETS_MANAGER_ENABLED=true

# Backend Service
BACKEND_GRPC_URL=localhost:50051

# PostHog
POSTHOG_API_KEY=phc_xxx
POSTHOG_HOST=https://app.posthog.com

# Performance
MAX_ROW_PARALLELISM=4
MAX_RETRIES=3
DEFAULT_TIMEOUT=60
```

---

### Initialization Flow
**Location**: [main.go](../main.go)

```go
1. Load configuration from environment
2. Initialize Uber FX app
3. Register dependencies:
   ├─ Database connection
   ├─ Redis client
   ├─ RabbitMQ connection
   ├─ AWS Secrets Manager client
   ├─ Backend gRPC client
   ├─ PostHog client
   ├─ Repositories (Manager)
   ├─ Engines (Factory)
   ├─ Executors (Workflow, Row, Column)
   └─ Consumer
4. Start HTTP server (health check)
5. Start RabbitMQ consumer
6. Register signal handlers (SIGINT, SIGTERM)
7. Wait for shutdown signal
8. Graceful shutdown:
   ├─ Stop accepting new messages
   ├─ Wait for in-flight jobs to complete (timeout: 30s)
   ├─ Close connections
   └─ Exit
```

---

## Advanced Features

### 1. Waterfall Execution
**Purpose**: Try multiple providers in priority order until one succeeds.

**Use Case**: Email enrichment with fallback providers
```
LinkedIn Email Finder (Priority 1)
  ↓ Failed
Provider B (Priority 2)
  ↓ Failed
Provider C (Priority 3)
  ↓ Success → Return result
```

**Implementation**:
- Defined in `WaterfallTemplate`
- Each provider has priority, timeout, retry config
- Parent column deferred until all child columns execute
- Result = first successful provider or combined failure

---

### 2. Job Cancellation
**Message**: `cancel_job`

**Behavior**:
- Set job status to `cancelled`
- Stop processing new rows
- In-flight rows complete (graceful stop)
- Store partial results

---

### 3. Optimistic Locking
**Table**: `cell_data`

**Field**: `version` (integer)

**Purpose**: Prevent concurrent updates to the same cell

**Algorithm**:
```sql
UPDATE cell_data
SET value = $1, version = version + 1
WHERE job_id = $2 AND row_number = $3 AND column_id = $4 AND version = $5
```
If `affected_rows = 0`, retry or fail.

---

### 4. Mock Mode
**Purpose**: Test workflows without making real API calls

**Configuration**: Set `MOCK_MODE=true` in column config

**Behavior**:
- Processor Engine returns mock data instead of calling APIs
- Mock data defined in `ActionRegistry.mock_response`
- Credit consumption: 0

**See**: [MOCK_MODE_GUIDE.md](MOCK_MODE_GUIDE.md)

---

### 5. Async Polling
**Purpose**: Handle long-running API actions

**Flow**:
1. Action returns `status: "processing"` with `poll_url`
2. Store job in `async_poll_queue`
3. Background poller checks `poll_url` every N seconds
4. On completion, update `cell_data` and continue

**Configuration**:
```json
{
  "async_polling": {
    "enabled": true,
    "poll_interval": 5,
    "max_wait": 300
  }
}
```

---

### 6. Credit Tracking
**Purpose**: Track API call costs per cell

**Fields**:
- `cell_data.credits_used`: Credits consumed by this cell
- `action_registry.credit_cost`: Cost per action

**Aggregation**:
- Job-level: Sum of all `credits_used` for job
- Organization-level: Track via Backend gRPC service

---

### 7. Milestone Awards
**Purpose**: Reward users for completing workflows

**Trigger**: After job completion (status = `completed`)

**Flow**:
1. Call `BackendClient.CheckMilestones(orgID, jobID)`
2. Backend checks if job qualifies for milestone
3. Award credits/features if milestone unlocked

---

### 8. Semantic Validation
**Purpose**: Validate and format cell values by data type

**Example**:
```javascript
// Email validation
Input: "  JOHN@EXAMPLE.COM  "
Semantic Type: "email"
Transformations: ["trim", "lowercase"]
Output: "john@example.com"
Validated: true
```

**Supported Types**: email, phone, url, date, currency, custom regex

---

## Scalability & Performance

### Horizontal Scaling
- **Stateless Service**: No local state (all state in PostgreSQL/Redis)
- **Multiple Instances**: Run multiple consumers on different machines
- **RabbitMQ Load Balancing**: Messages distributed across consumers

**Deployment**:
```
RabbitMQ Queue → Consumer 1 (Instance A)
              ↘ Consumer 2 (Instance B)
              ↘ Consumer 3 (Instance C)
```

---

### Row Parallelization
**Configuration**: `MAX_ROW_PARALLELISM=4`

**Worker Pool**:
- Fixed number of worker goroutines
- Each worker processes one row at a time
- Rows queued in channel
- No shared mutable state between workers

**Trade-off**:
- More parallelism = faster completion, higher memory/CPU
- Less parallelism = slower completion, lower resource usage

---

### Caching Strategy

#### Three-Layer Cache
```
Layer 1: LRU (In-Memory)
  ├─ Size: 1000 entries
  ├─ Eviction: Least Recently Used
  └─ Scope: Per-process

Layer 2: Redis (Distributed)
  ├─ TTL: 1 hour
  ├─ Eviction: TTL-based
  └─ Scope: Cross-process

Layer 3: PostgreSQL (Persistent)
  ├─ TTL: None
  ├─ Eviction: Manual
  └─ Scope: Permanent
```

**Cached Data**:
- Column configurations
- Action registry
- API call responses (deduplicated)
- Organization settings

---

### Database Optimization
- **Connection Pooling**: Max 25 connections
- **Indexes**: On `(job_id, row_number, column_id)`, `job_id`, `column_id`
- **Batch Inserts**: Insert multiple `cell_data` rows in single transaction
- **Prepared Statements**: Reuse query plans

---

### API Call Deduplication
**Purpose**: Avoid redundant API calls within same job

**Example**:
```
Row 1: Find email for linkedin.com/in/john
Row 2: Find email for linkedin.com/in/john  (cached)
Row 3: Find email for linkedin.com/in/jane
```

**Key**: Hash of `(action_id, input_params)`

**Cache**: LRU cache in `JobCache.APICache`

---

## Development Guide

### Local setup

Follow the [quick start](../../../README.md#quick-start) to clone the public repository and start the stack. From the repository root, check service health and follow the workflow logs.

```sh
docker compose ps
docker compose logs -f workflow
```

### Running Tests

```bash
# Unit tests
go test ./... -v

# Integration tests (requires Docker)
docker-compose up -d
go test ./... -tags=integration -v

# Test coverage
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

---

### Adding a New Engine

1. Implement [ColumnEngine](../processor/engines/interface.go) under `processor/engines/`.
2. Register the node type in [EngineFactory](../processor/enginefactory.go).
3. Test the mapping in [enginefactory_test.go](../processor/enginefactory_test.go) and cover valid and invalid nodes in the engine package.
4. Run `go test ./processor/...` from `services/workflow`.

### Debugging Tips

**Enable Debug Logging**:
```bash
LOG_LEVEL=debug go run main.go
```

**Inspect Job State**:
```sql
-- Check job status
SELECT * FROM table_instances WHERE id = 'job_id';

-- Check cell results
SELECT * FROM cell_data WHERE job_id = 'job_id' ORDER BY row_number, sequence;

-- Check job queue
SELECT * FROM job_queue WHERE job_id = 'job_id';
```

**Monitor RabbitMQ**:
- Management UI: http://localhost:15672
- Check queue depth, message rates, consumers

**Monitor Redis**:
```bash
redis-cli
> KEYS workflow:*
> GET workflow:column:abc123
```

---

## Directory Structure

See [consumer](../consumer/) for job dispatch, [processor](../processor/) for execution, [entities](../entities/) for data types and [clients](../clients/) for configuration and service connections.

## Architectural Constraints & Assumptions

### Constraints
1. **PostgreSQL as single source of truth**: All persistent state in PostgreSQL
2. **RabbitMQ for job queuing**: Jobs must be queued via RabbitMQ
3. **Stateless service**: No local state (enables horizontal scaling)
4. **DAG execution**: Columns must form a valid DAG (no cycles)
5. **Row isolation**: Rows cannot depend on each other (enables parallelization)

### Assumptions
1. **Columns are database-driven**: Workflow definitions stored in database, not code
2. **Eventual consistency**: Redis cache may be stale (TTL-based)
3. **At-least-once delivery**: Jobs may be processed multiple times (idempotency required)
4. **Finite row count**: Jobs have bounded row count (< 1M rows)
5. **Finite column count**: Workflows have bounded column count (< 100 columns)

---

## Error Handling & Resilience

### Retry Strategy
- **Transient Errors**: Retry up to 3 times with exponential backoff
- **Permanent Errors**: Fail immediately (e.g., invalid credentials)
- **Timeout Errors**: Retry with increased timeout

### Circuit Breaker
- **Purpose**: Prevent cascading failures
- **Threshold**: 5 consecutive failures
- **Reset**: After 60 seconds

### Graceful Degradation
- **Cache Miss**: Fall back to database
- **Redis Down**: Skip caching, query database directly
- **Backend gRPC Down**: Skip milestone checks, continue execution

---

## Performance Metrics

### Key Metrics
- **Job Throughput**: Jobs completed per minute
- **Row Throughput**: Rows processed per second
- **API Call Latency**: P50, P95, P99 latency
- **Cache Hit Rate**: LRU, Redis cache hit percentage
- **Error Rate**: Failed cells / total cells

### Monitoring
- **PostHog**: Business metrics (jobs, credits, errors)
- **Prometheus**: System metrics (CPU, memory, goroutines)
- **Grafana**: Dashboard for visualization
- **Logs**: Structured JSON logs (stdout)

---

## Security Considerations

### Credential Management
- **AWS Secrets Manager**: All credentials encrypted at rest
- **OAuth2 Tokens**: Stored in Secrets Manager, never in database
- **API Keys**: Encrypted before storage
- **Token Refresh**: Automatic refresh before expiration

### Input Validation
- **SQL Injection**: Use prepared statements (GORM)
- **Command Injection**: Sanitize all external inputs
- **JSON Schema Validation**: Validate API inputs against schemas
- **Rate Limiting**: Prevent abuse (per-organization limits)

### Network Security
- **TLS**: All external API calls use HTTPS
- **VPC**: Database and Redis in private network
- **IAM Roles**: AWS credentials via IAM roles (no hardcoded keys)

---

## Future Enhancements

### Planned Features
1. **Real-time Streaming**: Process rows as they arrive (vs. batch)
2. **Custom Engines**: Allow users to define custom engines (code upload)
3. **Workflow Versioning**: Version workflows, roll back to previous versions
4. **Sub-workflows**: Call other workflows from within a workflow
5. **Conditional Branching**: If-then-else logic at workflow level
6. **Human-in-the-Loop**: Pause workflow for manual approval
7. **Scheduled Workflows**: Cron-based execution
8. **Incremental Processing**: Process only new rows (delta)

### Performance Improvements
1. **Column Parallelization**: Execute independent columns in parallel within a row
2. **Batch API Calls**: Group multiple API calls into single request
3. **Streaming Results**: Return results as they complete (vs. wait for all rows)
4. **Distributed Tracing**: OpenTelemetry integration
5. **Query Optimization**: Optimize database queries with better indexes

---

## Conclusion

The Texau V3 Workflow Service is a robust, scalable, and extensible platform for orchestrating complex data workflows. Its DAG-based execution model, engine system, and waterfall pattern enable sophisticated data processing pipelines while maintaining simplicity and performance.

**Key Strengths**:
- Flexible workflow definition (database-driven)
- Parallel row processing for scalability
- Multi-provider failover (waterfall)
- Comprehensive error handling and retries
- Three-layer caching for performance
- Clean separation of concerns (engines, executors, repositories)

**Best Practices**:
- Always define column dependencies explicitly
- Use mock mode for testing
- Monitor cache hit rates
- Set appropriate timeouts
- Use waterfall for high availability
- Track credit consumption
- Validate inputs against schemas

For questions or contributions, please contact the Texau engineering team.

---

**Document Version**: 1.1
**Last Updated**: 2026-02-07
**Maintained By**: Texau Engineering Team
