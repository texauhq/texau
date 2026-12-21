# Backend Service - TexAu V3 Workflows

> Main HTTP API service for the TexAu V3 Workflows platform - handles all client-facing operations, workflow management, user authentication, and business logic orchestration.

## Quick Start

### Prerequisites
- Go 1.26+
- PostgreSQL 15+
- Redis 7+
- RabbitMQ 3.12+
- AWS account (for S3, optional for local dev)
- Clerk account for authentication

### Environment Setup

Copy `.env.example` to `.env` and configure:

```bash
cp .env.example .env
```

**Essential Configuration:**

```bash
# Database
DB_HOST=localhost
DB_PORT=5432
DB_NAME=texau_backend
DB_USER=postgres
DB_PASSWORD=postgres

# Redis
REDIS_HOST=localhost
REDIS_PORT=6379

# RabbitMQ
RABBITMQ_URL=amqp://guest:guest@localhost:5672/

# Application
APP_ENV=development
LOG_LEVEL=info
SERVER_PORT=8080
GRPC_PORT=5050

# Clerk Authentication
CLERK_SECRET_KEY=sk_test_your_key_here
CLERK_WEBHOOK_SECRET=whsec_your_secret_here
CLERK_ISSUER=https://your-instance.clerk.accounts.dev

# Agent gRPC service
AGENT_GRPC_ADDRESS=localhost:5051

# OpenAI (for AI features)
OPENAI_MODEL=gpt-4o
OPENAI_MODEL_ADMIN=gpt-4o

# GrowthBook (Feature Flags)
GROWTHBOOK_CLIENT_KEY=sdk_your_key_here
GROWTHBOOK_ENV=dev

# AWS (for file uploads - optional for local dev)
AWS_REGION=us-east-1
AWS_S3_BUCKET=texau-uploads-dev
```

### Running the Service

**Development Mode:**
```bash
# Install dependencies
go mod download

# Run the service
make run
# OR
go run .
```

**With Hot Reload (Air):**
```bash
# Install air (first time only)
go install github.com/cosmtrek/air@latest

# Run with hot reload
make dev
```

**Docker:**
```bash
# Build image
make docker-build

# Run container
make docker-run
```

## Service Overview

### Ports
- **HTTP**: 8080 (main API)
- **gRPC**: 5050 (internal service communication)

### Scale
- **130+ API routes** organized by domain
- **225+ service methods** for business logic
- **270+ repository methods** for data access
- **~140k lines of code** across all layers

### Key Responsibilities

1. **User & Organization Management**
   - User authentication and authorization (Clerk integration)
   - Organization and workspace management
   - Team member invitations and roles
   - User preferences and settings

2. **Workflow Operations**
   - Workflow CRUD (create, read, update, delete)
   - Template management (upload, validate, clone)
   - Column configuration and schema management
   - Workflow execution triggering

3. **Billing Integration**
   - Subscription management (via billing service gRPC)
   - Credit balance checks and usage recording
   - Plan limits enforcement
   - Payment method management

4. **AI Provider Management**
   - OpenAI, Anthropic, Gemini integrations
   - API key management per organization
   - Usage tracking and rate limiting
   - Model selection and configuration

5. **Data Import/Export**
   - CSV import with schema detection
   - Excel import/export
   - Bulk data operations
   - Export job scheduling (Asynq)

6. **Formula Engine**
   - Custom formula language (lexer → parser → AST → validator → evaluator)
   - Function library (string, math, date, conditional)
   - Variable binding and evaluation
   - Syntax validation and error reporting

7. **Real-time Updates**
   - Server-Sent Events (SSE) for workflow progress
   - Live notifications for user actions
   - Multi-client connection management

8. **File Management**
   - S3 file uploads/downloads
   - Presigned URL generation
   - File metadata storage
   - Asset management

9. **Feature Flags**
   - GrowthBook integration
   - A/B testing support
   - Feature rollout management

10. **Observability**
    - Structured logging (logrus + OpenTelemetry)
    - Prometheus metrics
    - Distributed tracing (Signoz)
    - PostHog analytics

## Project Structure

```
services/backend/
├── main.go                     # Entry point with Uber FX
├── Dockerfile                  # Docker image definition
├── Makefile                    # Build commands
├── go.mod / go.sum             # Go dependencies
├── .env.example                # Environment variable template
│
├── handlers/                   # HTTP handlers (130+ routes)
│   ├── actions.go              # Action registry handlers
│   ├── audit_log_handlers.go  # Audit log endpoints
│   ├── billing.go              # Billing proxy handlers
│   ├── copilot.go              # AI copilot handlers
│   ├── custom_functions.go    # Custom function handlers
│   ├── exports.go              # Export handlers
│   ├── favorites.go            # Favorites handlers
│   ├── feature_flag.go         # Feature flag handlers
│   ├── formula_handler.go      # Formula validation handlers
│   ├── imports.go              # Import handlers
│   ├── integration_handlers.go # Integration management
│   ├── organization_handlers.go # Organization CRUD
│   ├── provider_handlers.go    # AI provider management
│   ├── table_handlers.go       # Table operations
│   ├── template_handlers.go    # Template management
│   ├── user_handlers.go        # User management
│   ├── webhook_handlers.go     # Webhook configuration
│   ├── workflow_handlers.go    # Workflow CRUD
│   └── workspace_handlers.go   # Workspace management
│
├── services/                   # Business logic layer (225+ methods)
│   ├── action_service.go       # Action registry logic
│   ├── audit_log_service.go    # Audit logging
│   ├── billing_service.go      # Billing integration (gRPC client)
│   ├── copilot_service.go      # AI copilot logic
│   ├── custom_function_service.go # Custom functions
│   ├── export_service.go       # Export logic
│   ├── formula_service.go      # Formula validation
│   ├── import_service.go       # Import logic
│   ├── integration_service.go  # Integration management
│   ├── organization_service.go # Organization logic
│   ├── provider_service.go     # AI provider logic
│   ├── table_service.go        # Table operations
│   ├── template_service.go     # Template logic
│   ├── user_service.go         # User logic
│   ├── webhook_service.go      # Webhook logic
│   ├── workflow_service.go     # Workflow logic
│   └── workspace_service.go    # Workspace logic
│
├── data/                       # Repository layer (270+ methods)
│   ├── action_registry_repo.go # Action registry queries
│   ├── audit_log_repo.go       # Audit log queries
│   ├── custom_function_repo.go # Custom function queries
│   ├── export_repo.go          # Export queries
│   ├── import_repo.go          # Import queries
│   ├── integration_repo.go     # Integration queries
│   ├── organization_repo.go    # Organization queries
│   ├── provider_repo.go        # AI provider queries
│   ├── table_repo.go           # Table queries
│   ├── template_repo.go        # Template queries
│   ├── user_repo.go            # User queries
│   ├── webhook_repo.go         # Webhook queries
│   ├── workflow_repo.go        # Workflow queries
│   └── workspace_repo.go       # Workspace queries
│
├── entities/                   # Domain models
│   ├── models/                 # Database models
│   ├── requests/               # Request DTOs
│   └── responses/              # Response DTOs
│
├── router/                     # HTTP routing
│   └── router.go               # Gin router setup with 130+ routes
│
├── middleware/                 # HTTP middleware
│   ├── auth.go                 # Authentication (Clerk JWT)
│   ├── cors.go                 # CORS configuration
│   ├── logging.go              # Request logging
│   ├── rate_limit.go           # Rate limiting
│   └── recovery.go             # Panic recovery
│
├── formula/                    # Formula engine
│   ├── lexer.go                # Tokenization
│   ├── parser.go               # AST building
│   ├── ast.go                  # AST node definitions
│   ├── validator.go            # Semantic validation
│   └── evaluator.go            # Expression evaluation
│
├── sse/                        # Server-Sent Events
│   ├── manager.go              # SSE connection manager
│   └── events.go               # Event types
│
├── scheduler/                  # Asynq task scheduling
│   ├── scheduler.go            # Task scheduler
│   ├── export_job.go           # Export job handler
│   └── cleanup_job.go          # Cleanup job handler
│
├── producer/                   # RabbitMQ producers
│   ├── workflow_producer.go    # Workflow execution events
│   └── webhook_producer.go     # Webhook delivery events
│
├── consumer/                   # RabbitMQ consumers
│   ├── workflow_consumer.go    # Workflow status updates
│   └── clerk_consumer.go       # Clerk webhook events
│
├── clients/                    # External client wrappers
│   ├── clerk.go                # Clerk authentication client
│   ├── openai.go               # OpenAI client
│   ├── anthropic.go            # Anthropic client
│   ├── gemini.go               # Google Gemini client
│   ├── s3.go                   # AWS S3 client
│   ├── growthbook.go           # GrowthBook client
│   └── billing_grpc.go         # Billing service gRPC client
│
├── cache/                      # Caching layer
│   ├── lru.go                  # LRU in-memory cache
│   └── redis.go                # Redis cache wrapper
│
└── ai/                         # AI integrations
    ├── openai/                 # OpenAI integration
    ├── anthropic/              # Anthropic integration
    └── gemini/                 # Gemini integration
```

## Development Commands

### Build
```bash
make build              # Build binary to bin/backend
```

### Test
```bash
make test               # Run all tests
make coverage           # Run tests with coverage report
```

### Code Quality
```bash
make lint               # Run golangci-lint
make fmt                # Format code with gofmt + goimports
```

### Clean
```bash
make clean              # Remove build artifacts
```

## Key Features

### 1. Authentication & Authorization

**Clerk Integration:**
- JWT token validation on protected routes
- User creation and synchronization
- Webhook handling for user events
- Multi-tenancy support (organizations)

**Middleware:**
```go
// Protected route example
router.GET("/api/workflows", middleware.Auth(), handlers.ListWorkflows)
```

### 2. Formula Engine

Custom formula language for data transformation:

**Example Formula:**
```
CONCATENATE(UPPER({first_name}), " ", LOWER({last_name}))
```

**Execution Flow:**
1. **Lexer**: Tokenize formula string → `[CONCATENATE, (, UPPER, (, {first_name}, ), ...]`
2. **Parser**: Build AST → `FunctionCall(CONCATENATE, [FunctionCall(UPPER, [Variable(first_name)]), ...])`
3. **Validator**: Check variable references, type compatibility
4. **Evaluator**: Execute with variable bindings → result

**Supported Functions:**
- String: `CONCATENATE`, `UPPER`, `LOWER`, `TRIM`, `SUBSTRING`, `REPLACE`, `SPLIT`
- Math: `ADD`, `SUBTRACT`, `MULTIPLY`, `DIVIDE`, `ROUND`, `ABS`, `MAX`, `MIN`
- Date: `NOW`, `DATE_FORMAT`, `DATE_ADD`, `DATE_DIFF`
- Conditional: `IF`, `SWITCH`, `COALESCE`
- Aggregation: `SUM`, `AVERAGE`, `COUNT`

### 3. Server-Sent Events (SSE)

Real-time updates for workflow progress:

**Endpoint:** `GET /api/events`

**Client Connection:**
```javascript
const eventSource = new EventSource('/api/events', {
  headers: { Authorization: 'Bearer <token>' }
});

eventSource.addEventListener('workflow.progress', (event) => {
  const data = JSON.parse(event.data);
  console.log(`Workflow ${data.workflow_id}: ${data.progress}%`);
});
```

**Server Push:**
```go
sseManager.Broadcast("workflow.progress", map[string]interface{}{
    "workflow_id": workflowID,
    "progress": 75,
    "message": "Processing row 75/100",
})
```

### 4. Billing Integration

Backend acts as a proxy to the billing service via gRPC:

**Flow:**
```
Frontend → Backend API → Billing gRPC → Billing Service
```

**Example:**
```go
// Check subscription status
resp, err := billingClient.GetSubscriptionDetails(ctx, &pb.WorkspaceRequest{
    WorkspaceId: workspaceID,
})
```

### 5. File Upload (S3)

**Upload Flow:**
1. Client requests presigned URL: `POST /api/files/upload-url`
2. Backend generates presigned URL from S3
3. Client uploads directly to S3 using presigned URL
4. Client confirms upload: `POST /api/files/confirm`
5. Backend stores file metadata in database

**Benefits:**
- Direct client-to-S3 upload (no backend bottleneck)
- Secure (presigned URLs expire)
- Progress tracking on client side

### 6. Import/Export

**CSV Import:**
- Schema auto-detection
- Column mapping
- Validation and error reporting
- Batch processing

**Excel Import:**
- Multi-sheet support
- Cell type detection
- Formula preservation (optional)

**Export Jobs:**
- Async export via Asynq
- Large dataset support (streaming)
- Multiple formats: CSV, Excel, JSON
- Email notification on completion

### 7. AI Copilot

AI-powered features:
- Auto-generate workflow columns based on user intent
- Suggest formulas for data transformation
- Column type detection
- Data validation suggestions

**Provider Support:**
- OpenAI (GPT-4, GPT-4o)
- Anthropic (Claude 3.5 Sonnet)
- Google Gemini

## API Endpoints

### Core Resources

| Resource | Endpoints | Methods |
|----------|-----------|---------|
| **Organizations** | `/api/organizations` | GET, POST, PUT, DELETE |
| **Workspaces** | `/api/workspaces` | GET, POST, PUT, DELETE |
| **Users** | `/api/users` | GET, POST, PUT, DELETE |
| **Workflows** | `/api/workflows` | GET, POST, PUT, DELETE, PATCH |
| **Templates** | `/api/templates` | GET, POST, PUT, DELETE |
| **Tables** | `/api/tables` | GET, POST, PUT, DELETE |
| **Actions** | `/api/actions` | GET, POST |
| **Integrations** | `/api/integrations` | GET, POST, PUT, DELETE |
| **Webhooks** | `/api/webhooks` | GET, POST, PUT, DELETE |
| **Providers** | `/api/providers` | GET, POST, PUT, DELETE |

### Special Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/events` | GET | SSE endpoint for real-time updates |
| `/health` | GET | Health check |
| `/api/formula/validate` | POST | Validate formula syntax |
| `/api/imports` | POST | Import CSV/Excel |
| `/api/exports` | POST | Export data |
| `/api/files/upload-url` | POST | Generate presigned S3 URL |
| `/api/copilot/generate` | POST | AI copilot generation |
| `/api/feature-flags` | GET | Feature flags for user |

See the [API Reference](../../docs/public/api/API_REFERENCE.md) for detailed endpoint reference.

## Common Operations

### 1. Create a Workflow

```bash
curl -X POST http://localhost:8080/api/workflows \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Workflow",
    "description": "Data enrichment workflow",
    "template_id": "template-123",
    "workspace_id": "workspace-456"
  }'
```

### 2. Validate a Formula

```bash
curl -X POST http://localhost:8080/api/formula/validate \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "formula": "CONCATENATE({first_name}, \" \", {last_name})",
    "variables": ["first_name", "last_name"]
  }'
```

### 3. Import CSV

```bash
curl -X POST http://localhost:8080/api/imports \
  -H "Authorization: Bearer <token>" \
  -F "file=@data.csv" \
  -F "table_id=table-789" \
  -F "mapping={\"name\":\"full_name\",\"email\":\"email_address\"}"
```

### 4. Connect to SSE

```javascript
const eventSource = new EventSource('http://localhost:8080/api/events', {
  headers: { Authorization: 'Bearer <token>' }
});

eventSource.onmessage = (event) => {
  console.log('Event:', JSON.parse(event.data));
};

eventSource.onerror = (error) => {
  console.error('SSE Error:', error);
  eventSource.close();
};
```

### 5. Check Subscription (Billing Proxy)

```bash
curl -X GET http://localhost:8080/api/billing/subscription \
  -H "Authorization: Bearer <token>" \
  -H "X-Workspace-ID: workspace-456"
```

## Database

### Key Tables
- `users` - User accounts
- `organizations` - Organizations
- `workspaces` - Workspaces (isolated environments)
- `workflows` - Workflow definitions
- `templates` - Workflow templates
- `table_instances` - Table instances
- `table_columns` - Column definitions
- `cell_data` - Table cell data
- `action_registry` - Available actions
- `integrations` - External integrations
- `webhooks` - Webhook configurations
- `ai_providers` - AI provider keys per organization
- `audit_logs` - Audit trail

See the [database README](../../db/README.md) and `db/migrations/` for the full schema.

## Monitoring

### Health Check
```bash
curl http://localhost:8080/health
```

**Response:**
```json
{
  "status": "ok",
  "service": "backend",
  "timestamp": "2025-05-21T10:30:00Z",
  "dependencies": {
    "database": "ok",
    "redis": "ok",
    "rabbitmq": "ok"
  }
}
```

### Logs
Structured JSON logs to stdout:
```bash
# View logs (Docker)
docker logs backend-container

# Filter by user
docker logs backend-container | grep '"user_id":"user-123"'

# Filter by endpoint
docker logs backend-container | grep '"/api/workflows"'
```

### Metrics
Prometheus metrics exposed on `/metrics` endpoint:
- `backend_http_requests_total`
- `backend_http_request_duration_seconds`
- `backend_db_query_duration_seconds`
- `backend_cache_hits_total`
- `backend_cache_misses_total`

## Testing

### Unit Tests
```bash
make test
```

### Integration Tests
```bash
# Start dependencies
docker-compose up -d postgres redis rabbitmq

# Run integration tests
go test -v -tags=integration ./...
```

### Test Coverage
```bash
make coverage
# Opens coverage report in browser
```

## Troubleshooting

### Common Issues

**Issue**: `gRPC connection to billing service failed`
- **Solution**: Ensure billing service is running on port 5052

**Issue**: `Clerk authentication failed`
- **Solution**: Check `CLERK_SECRET_KEY` environment variable, verify token format

**Issue**: `S3 upload failed`
- **Solution**: Verify AWS credentials, check bucket permissions and region

**Issue**: `Formula validation error: unknown variable`
- **Solution**: Ensure all variables referenced in formula exist in table columns

**Issue**: `SSE connection timeout`
- **Solution**: Check reverse proxy timeout settings (increase to 300s+)

**Issue**: `Database connection pool exhausted`
- **Solution**: Increase `DB_MAX_OPEN_CONNS` (default: 25)

### Debug Mode

Enable debug logging:
```bash
LOG_LEVEL=debug go run main.go
```

## Documentation

- **[System Architecture](../../docs/public/architecture/system-architecture.md)** - How the services fit together
- **[Database](../../db/README.md)** - Migrations, seeds and schema changes
- **[API Reference](../../docs/public/api/API_REFERENCE.md)** - API endpoints

## Contributing

### Before Committing
```bash
make lint           # Ensure code passes linter
make test           # Ensure tests pass
make fmt            # Format code
```

### Git Workflow
```bash
git checkout -b feature/your-feature
# Make changes
make lint && make test && make fmt
git add .
git commit -m "feat: your feature description"
git push origin feature/your-feature
```

## Support

For issues or questions:
- Check [Troubleshooting](#troubleshooting) section
- Review the [System Architecture](../../docs/public/architecture/system-architecture.md)
- Contact: TexAu Platform Team

---

**Version**: 1.0.0
**Go Version**: 1.25+
**Last Updated**: 2025-05-21
