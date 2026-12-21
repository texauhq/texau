# CSV Export Feature - Architecture Documentation

## Overview

The CSV Export feature enables users to asynchronously export table data to CSV format with secure, time-limited download URLs. The implementation follows a 2-API polling pattern, where users create an export job and poll for completion.

**Key Features:**
- **Selective Column Export:** Export specific columns or all visible columns
- **Selective Row Export:** Export via advanced filters or all rows
- **Advanced Filtering:** Same filter format as table data API (conditions, groups, operators)
- **Row Limit Protection:** Maximum 50,000 rows per export
- **Async Processing:** Non-blocking job creation with RabbitMQ queue
- **Optimized Data Fetching:** Only fetches cell data for requested columns, reducing memory and database load

## Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────────┐
│                         Client Application                           │
└───────────────────────┬─────────────────────────────────────────────┘
                        │
                        │ 1. POST /api/v1/tables/:tableId/export
                        │ Body: { columnIds?, filter? }
                        │ (X-Workspace-Id header required)
                        ▼
┌─────────────────────────────────────────────────────────────────────┐
│                         API Handler Layer                            │
│  handlers/exports.go:CreateExport                                    │
│  - Validates tableId, workspaceId, userId                           │
│  - Parses optional: columnIds, filter                               │
│  - Returns 200 with job { id, status: "PENDING" }                   │
└───────────────────────┬─────────────────────────────────────────────┘
                        │
                        │ calls
                        ▼
┌─────────────────────────────────────────────────────────────────────┐
│                         Service Layer                                │
│  services/exports.go:CreateExportCSVJob                             │
│  - Validates table exists and user has access                       │
│  - Counts rows based on selection:                                  │
│    • filter: evaluate filter using utils.EvaluateFilter             │
│    • default: all rows                                              │
│  - Validates row count ≤ 50,000                                     │
│  - Sanitizes table name for filename                                │
│  - Creates ExportCSVJob record (status: PENDING)                    │
│  - Publishes event to RabbitMQ with columnIds/filter                │
└───────────┬─────────────────────────────────┬───────────────────────┘
            │                                 │
            │ DB write                        │ Event publish
            ▼                                 ▼
┌─────────────────────────┐    ┌──────────────────────────────────────┐
│      PostgreSQL         │    │         RabbitMQ                      │
│  Table: ExportCSVJob    │    │  Exchange: texau.events               │
│  Status: PENDING        │    │  Routing: csv.export                 │
└─────────────────────────┘    │  Queue: csv.export.queue              │
                               └──────────────┬───────────────────────┘
                                              │
                                              │ consume
                                              ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    CSV Export Consumer                               │
│  consumer/csv_export_consumer.go                                     │
│  - Fetches export job (with workspace validation)                   │
│  - Determines columns to export:                                     │
│    • columnIds: fetch specified columns (preserves order)           │
│    • default: all visible columns (sorted by columnOrder)           │
│  - Determines rows to export:                                        │
│    • filter: evaluate filter using utils.EvaluateFilter             │
│    • default: all rows (max 50,000)                                 │
│  - Optimized data fetching:                                          │
│    • Fetches ONLY cells for requested columns (not all columns)     │
│    • Reduces memory usage and database load                          │
│  - Validates row count ≤ 50,000                                     │
│  - Generates CSV in-memory                                           │
│  - Uploads to S3                                                     │
│  - Updates job: status=COMPLETED, s3Path, expiresAt                 │
│  - Creates audit log (async)                                         │
└───────────────────────┬─────────────────────────────────────────────┘
                        │
                        │ Upload
                        ▼
┌─────────────────────────────────────────────────────────────────────┐
│                         AWS S3                                       │
│  Path: {workspaceId}/exports/{exportId}/{fileName}.csv              │
│  Example: abc123/exports/job123/My_Table.csv                        │
└─────────────────────────────────────────────────────────────────────┘
                        │
                        │ 2. GET /api/v1/exports/:exportId
                        │ (polling, X-Workspace-Id required)
                        ▼
┌─────────────────────────────────────────────────────────────────────┐
│                         API Handler Layer                            │
│  handlers/exports.go:GetExport                                       │
│  - Validates exportId, workspaceId                                  │
│  - Calls service to get job and generate presigned URL              │
│  - Returns job with downloadUrl (if COMPLETED)                      │
└───────────────────────┬─────────────────────────────────────────────┘
                        │
                        │ calls
                        ▼
┌─────────────────────────────────────────────────────────────────────┐
│                         Service Layer                                │
│  services/exports.go:GetExportCSVJob                                │
│  - Checks the workspace and the user who created the job            │
│  - Checks current access before signing a five-minute URL           │
│  - Returns job with downloadUrl field                                │
└─────────────────────────────────────────────────────────────────────┘
```

## Data Flow

### 1. Export Job Creation Flow

```
Client → Handler → Service → Repository → PostgreSQL
                        ↓
                   EventProducer → RabbitMQ
```

**Steps:**
1. Client sends POST request with:
   - `tableId` in URL
   - `workspaceId` in header
   - Optional body: `{ columnIds?, filter? }`
2. Service:
   - Validates table exists via `GetTableByID`
   - Determines row count based on selection:
     - If `filter`: parses and evaluates filter using `utils.EvaluateFilter`
     - If no filter: gets all rows via `GetTableRows(page=1, limit=1)`
   - Validates row count ≤ 50,000
   - Sanitizes table name for filename
   - Creates `ExportCSVJob` record with status `PENDING`
3. Repository inserts into PostgreSQL
4. Service publishes `ExportJobEvent` to RabbitMQ with columnIds/filter
5. Returns job immediately (status: PENDING)

**Response (201):**
```json
{
  "message": "Export job created successfully",
  "data": {
    "id": "export-uuid",
    "status": "PENDING",
    "fileName": "My_Table-export",
    "totalRecordsInViewCount": 100,
    "recordsExportedCount": 0,
    "createdAt": "2026-02-25T20:00:00Z"
  }
}
```

### 2. Export Processing Flow (Async)

```
RabbitMQ → Consumer → Repository (fetch job + data)
                 ↓
            CSV Generation
                 ↓
            S3 Upload
                 ↓
        Repository (update job)
                 ↓
         Audit Log (async)
```

**Steps:**
1. Consumer receives `ExportJobEvent` from RabbitMQ (includes columnIds/filter)
2. Fetches export job with workspace validation
3. Determines columns to export:
   - If `columnIds` provided: fetch specified columns via `GetColumnsByIDs` (preserves order)
   - Otherwise: fetch all visible columns (sorted by `columnOrder`, where `isVisible=true`)
4. Determines rows to export:
   - If `filter` provided:
     - Parse filter using `utils.ParseAdvancedFilter`
     - Evaluate filter using `utils.EvaluateFilter` to get matching row IDs
   - Otherwise: fetch all row IDs (max 50,000)
5. **Optimized data fetching**:
   - Fetch cells ONLY for the columns being exported (not all table columns)
   - Uses `GetCellsByColumnIDs` with specific column list
   - Filters cells to only include rows being exported
   - Builds row structures with minimal cell data
6. Validates row count ≤ 50,000
7. Generates CSV:
   - Header row with selected column names
   - Data rows with formatted cell values
   - Handles all data types: text, number, boolean, date, json
8. Uploads to S3: `{workspaceId}/exports/{exportId}/{fileName}.csv`
9. Updates job:
   - `status` = `COMPLETED`
   - `uploadedFilePath` = S3 key
   - `expiresAt` = now + 24 hours
   - `totalRecordsCount` = actual count
   - `recordsExportedCount` = actual count
10. Creates audit log (async, best-effort)

### 3. Export Status Polling Flow

```
Client → Handler → Service → Repository → PostgreSQL
                        ↓
                   S3Client (if COMPLETED)
                        ↓
                   Presigned URL
```

**Steps:**
1. Client sends GET request with `exportId` in URL, `workspaceId` in header
2. Handler validates request parameters
3. The service looks up the job in the workspace and checks that the authenticated user created it.
4. For a completed export, the service checks expiry, the source table and the user's current access. If the file is available and the user still has access, the service signs a five-minute S3 URL.
5. The response includes the job status and, when available, `downloadUrl`.

**Response (200) - Pending:**
```json
{
  "message": "Export job retrieved successfully",
  "data": {
    "id": "export-uuid",
    "status": "PENDING",
    "fileName": "My_Table-export",
    "totalRecordsInViewCount": 100,
    "recordsExportedCount": 0
  }
}
```

**Response (200) - Finished:**
```json
{
  "message": "Export job retrieved successfully",
  "data": {
    "id": "export-uuid",
    "status": "COMPLETED",
    "fileName": "My_Table-export",
    "totalRecordsInViewCount": 100,
    "recordsExportedCount": 100,
    "uploadedFilePath": "workspace-id/exports/export-uuid/My_Table-export.csv",
    "expiresAt": "2026-02-26T20:00:00Z",
    "downloadUrl": "https://s3-presigned-url..."
  }
}
```

**Response (200) - Failed:**
```json
{
  "message": "Export job retrieved successfully",
  "data": {
    "id": "export-uuid",
    "status": "FAILED",
    "errorMessage": "Failed to upload CSV to S3: connection timeout"
  }
}
```

## Database Schema

### Table: `ExportCSVJob`

```sql
CREATE TABLE "ExportCSVJob" (
    id UUID PRIMARY KEY,
    "workspaceId" UUID NOT NULL REFERENCES "Workspace"(id) ON DELETE CASCADE,
    "tableInstanceId" UUID NOT NULL REFERENCES "TableInstance"(id) ON DELETE CASCADE,
    "userId" UUID NOT NULL,
    "fileName" VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'ACTIVE',
    "uploadedFilePath" TEXT,
    "expiresAt" TIMESTAMPTZ,
    "totalRecordsCount" INT DEFAULT 0,
    "recordsExportedCount" INT DEFAULT 0,
    "errorMessage" TEXT,
    "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "updatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for performance
CREATE INDEX idx_export_csv_workspace ON "ExportCSVJob"("workspaceId");
CREATE INDEX idx_export_csv_table ON "ExportCSVJob"("tableInstanceId");
CREATE INDEX idx_export_csv_user ON "ExportCSVJob"("userId");
CREATE INDEX idx_export_csv_status ON "ExportCSVJob"(status);
CREATE INDEX idx_export_csv_created ON "ExportCSVJob"("createdAt");
```

### Field Descriptions

| Field | Type | Description |
|-------|------|-------------|
| `id` | UUID | Primary key, auto-generated |
| `workspaceId` | UUID | Workspace owner, used for access control |
| `tableInstanceId` | UUID | Table being exported |
| `userId` | UUID | User who initiated the export |
| `fileName` | VARCHAR(255) | Sanitized table name for the CSV file |
| `status` | VARCHAR(50) | PENDING, ACTIVE, COMPLETED, FAILED or EXPIRED |
| `uploadedFilePath` | TEXT | S3 key for the CSV file (null until uploaded) |
| `expiresAt` | TIMESTAMPTZ | Export file expiry, 24 hours after completion |
| `totalRecordsCount` | INT | Total rows in table (set at creation) |
| `recordsExportedCount` | INT | Rows successfully exported (updated on completion) |
| `errorMessage` | TEXT | Error details if status=FAILED |
| `createdAt` | TIMESTAMPTZ | Job creation timestamp |
| `updatedAt` | TIMESTAMPTZ | Last update timestamp |

## API Endpoints

### 1. Create Export Job

**Endpoint:** `POST /api/v1/tables/:tableId/export`

**Headers:**
- `Authorization: Bearer <token>` (required)
- `X-Workspace-Id: <workspace-uuid>` (required)

**Path Parameters:**
- `tableId` (UUID) - Table to export

**Request Body (all fields optional):**
```json
{
  "columnIds": ["col-uuid-1", "col-uuid-2"],
  "filter": {
    "advancedFilter": {
      "operator": "and",
      "conditions": [
        {
          "columnId": "col-uuid-1",
          "operator": "is",
          "value": "Active"
        }
      ],
      "groups": []
    }
  }
}
```

**Request Body Field Descriptions:**
- `columnIds` (array of UUIDs, optional): Specific columns to export. If not provided, exports all visible columns.
- `filter` (object, optional): Advanced filter matching GetTableData format. If not provided, exports all rows (up to 50,000).

**Filter Format:**
Same as `GET /api/v1/tables/:tableId/data?filter=...`
- `operator`: "and" or "or"
- `conditions`: Array of filter conditions
  - `columnId`: Column to filter on
  - `operator`: "is", "is_not", "contains", "not_contains", "starts_with", "ends_with", "is_empty", "is_not_empty", "is_any_of", "is_none_of"
  - `value`: Value to compare (single value)
  - `values`: Array of values (for is_any_of, is_none_of)
- `groups`: Nested filter groups with same structure

**Example Requests:**

1. **Export all data (all columns, all rows):**
```bash
POST /api/v1/tables/table-uuid/export
Headers:
  Authorization: Bearer <token>
  X-Workspace-Id: workspace-uuid
Body: {}
```

2. **Export specific columns only:**
```json
{
  "columnIds": ["col-uuid-1", "col-uuid-2", "col-uuid-3"]
}
```

3. **Export filtered rows (single condition):**
```json
{
  "filter": {
    "advancedFilter": {
      "operator": "and",
      "conditions": [
        {
          "columnId": "status-col-uuid",
          "operator": "is",
          "value": "Active"
        }
      ]
    }
  }
}
```

4. **Export filtered rows (multiple conditions with AND):**
```json
{
  "filter": {
    "advancedFilter": {
      "operator": "and",
      "conditions": [
        {
          "columnId": "status-col-uuid",
          "operator": "is",
          "value": "Active"
        },
        {
          "columnId": "country-col-uuid",
          "operator": "is_any_of",
          "values": ["USA", "Canada", "Mexico"]
        }
      ]
    }
  }
}
```

5. **Export specific columns with filter:**
```json
{
  "columnIds": ["name-col-uuid", "email-col-uuid", "status-col-uuid"],
  "filter": {
    "advancedFilter": {
      "operator": "and",
      "conditions": [
        {
          "columnId": "status-col-uuid",
          "operator": "is",
          "value": "Active"
        }
      ]
    }
  }
}
```

**Response (200):**
```json
{
  "message": "Export job created successfully",
  "data": {
    "id": "uuid",
    "workspaceId": "uuid",
    "tableId": "uuid",
    "userId": "uuid",
    "fileName": "sanitized-table-name",
    "status": "PENDING",
    "totalRecordsInViewCount": 100,
    "recordsExportedCount": 0,
    "createdAt": "2026-02-25T20:00:00Z",
    "updatedAt": "2026-02-25T20:00:00Z"
  }
}
```

**Error Responses:**
- `400` - Missing tableId or X-Workspace-Id
- `400` - Invalid request body (malformed JSON)
- `401` - Unauthorized (missing/invalid token)
- `404` - Table not found
- `422` - Row count exceeds 50,000 (filter matches too many rows or table too large)
- `500` - Internal server error

### 2. Get Export Status

**Endpoint:** `GET /api/v1/exports/:exportId`

**Headers:**
- `Authorization: Bearer <token>` (required)
- `X-Workspace-Id: <workspace-uuid>` (required)

**Path Parameters:**
- `exportId` (UUID) - Export job ID

**Response (200):** See "Export Status Polling Flow" section above

**Error Responses:**
- `400` - Missing exportId or X-Workspace-Id
- `401` - Unauthorized
- `403` - The caller lacks workspace access
- `404` - The job is missing, belongs to another user or workspace, or the service could not verify access to the source table
- `500` - Internal server error

## RabbitMQ Configuration

### Exchange

- **Name:** `texau.events`
- **Type:** `topic`
- **Durable:** `true`

### Queue

- **Name:** `csv.export.queue`
- **Type:** `classic`
- **Durable:** `true`
- **Routing Key:** `csv.export`
- **Dead Letter Exchange:** `csv.export.queue.dlx`
- **Dead Letter Queue:** `csv.export.queue.dlq`

### Event Payload

```go
type ExportJobEvent struct {
    ExportJobID string                 `json:"exportJobId"`
    TableID     string                 `json:"tableId"`
    WorkspaceID string                 `json:"workspaceId"`
    UserID      string                 `json:"userId"`

    // Optional: Specific columns to export (if empty, exports all visible columns)
    ColumnIDs   []string               `json:"columnIds,omitempty"`

    // Optional: Advanced filter to apply (if empty, exports all rows)
    Filter      map[string]interface{} `json:"filter,omitempty"`
}
```

## Component Responsibilities

### Handlers (`handlers/exports.go`)

**Responsibilities:**
- HTTP request/response handling
- Input validation
- Authentication/authorization checks
- Error response formatting

**Methods:**
- `CreateExport(ctx *gin.Context)` - Handles POST /tables/:tableId/export
- `GetExport(ctx *gin.Context)` - Handles GET /exports/:exportId

### Services (`services/exports.go`)

**Responsibilities:**
- Business logic
- Validation of business rules
- Orchestration of repository and external services
- Event publishing

**Methods:**
- `CreateExportCSVJob(ctx, req) (*ExportCSVJob, error)`
- `GetExportCSVJob(ctx, exportID, workspaceID, userID) (*ExportCSVJob, error)`
- `sanitizeFileName(name) string` - Helper for filename sanitization

### Repository (`data/export_repo.go`)

**Responsibilities:**
- Database operations
- CRUD for ExportCSVJob table

**Methods:**
- `CreateExportCSVJob(ctx, job) error`
- `GetExportCSVJobByID(ctx, exportID, workspaceID) (*ExportCSVJob, error)`
- `UpdateExportCSVJob(ctx, exportID, updates) error`

### Consumer (`consumer/csv_export_consumer.go`)

**Responsibilities:**
- RabbitMQ message consumption
- Column and row selection based on request
- Filter evaluation for selective export
- CSV generation
- S3 upload
- Job status updates
- Error handling and retry logic

**Key Methods:**
- `Start()` - Initializes consumer and worker pool
- `Stop()` - Graceful shutdown
- `processExportJob(ctx, event) error` - Main processing logic
  - Determines columns to export (columnIds or all visible)
  - Determines rows to export (rowIds, filter, or all)
  - Validates row count ≤ 50,000
- `generateCSV(columns, rows) (*bytes.Buffer, error)` - CSV generation
- `formatCellValue(cell, dataType) string` - Cell value formatting

### Utils (`utils/filter.go`)

**Responsibilities:**
- Shared filter parsing and evaluation logic
- Used by both service layer (row counting) and consumer (row selection)
- Ensures filter consistency with GetTableData API

**Key Functions:**
- `ParseAdvancedFilter(filterData interface{}) (*AdvancedFilter, error)` - Parses filter from various formats
- `EvaluateFilter(ctx, tableID, workspaceID, filter, repo, logger) ([]string, error)` - Evaluates filter and returns matching row IDs
- `extractColumnIDs(filter) []string` - Extracts all column IDs from filter
- `evaluateFilterGroup(...)` - Recursively evaluates filter groups
- `evaluateCondition(...)` - Evaluates individual filter conditions

**Types:**
- `AdvancedFilter` - Top-level filter with operator, conditions, groups
- `FilterCondition` - Individual condition (columnId, operator, value)
- `FilterGroup` - Nested group of conditions
- `FilterOperator` - "and" or "or"
- `ConditionOperator` - "is", "is_not", "contains", etc.

## Security Considerations

### 1. Access checks

Only the user who started an export can poll its status. The handler takes the user ID from the authenticated request. The repository looks up the job by both job ID and workspace ID.

Before signing a download URL, the service checks that the user still has at least viewer access to the workspace and the table’s workbook. A failed lookup blocks the download. Read-only workspaces allow exports.

### 2. Presigned URLs

The worker stores each file under its job ID. Before signing or deleting it, the API checks the stored path against the job's workspace, ID and file name. Older timestamp-based paths could belong to more than one job. The API reports them as expired and leaves the objects untouched. Start a new export to download the data.

The export file expires 24 hours after completion. Each signed URL lasts five minutes. Revoking access blocks new URLs. Anyone with an existing URL can use it until it expires or the file is deleted.

### 3. File Naming

**Filename sanitization prevents path traversal:**
- Removes special characters: `[^a-zA-Z0-9_-]` → `_`
- Trims leading/trailing underscores
- Falls back to "table" if empty after sanitization

### 4. Error Handling

**Errors are logged but not exposed to clients:**
- Internal errors return generic "Export job failed"
- Detailed error messages stored in database
- Audit logs track export activities

## Performance Considerations

### 1. Async Processing

**Export job creation is immediate:**
- Returns in <100ms (DB insert + event publish)
- CSV generation happens asynchronously
- No blocking on large exports

### 2. Single Query for Data

**Consumer fetches all rows in one query:**
- Efficient for typical table sizes (<10K rows)
- Trade-off: Memory vs. Query count
- Alternative: Implement streaming for very large tables

### 3. In-Memory CSV Generation

**CSV is built in memory before S3 upload:**
- Fast for typical sizes
- Single S3 upload (no multipart)
- Future: Stream to S3 for large exports

### 4. Database Indexes

**Optimized query performance:**
- Index on `(id, workspaceId)` for lookups
- Index on `status` for monitoring
- Index on `createdAt` for cleanup jobs

## Error Handling & Retry

### Consumer Error Handling

**1. Transient Errors (Retry):**
- Network timeouts
- S3 connection errors
- Temporary DB unavailability

**Action:** Message is Nack'd and retried up to max retries

**2. Permanent Errors (No Retry):**
- Invalid export job ID
- Table deleted
- Data validation errors

**Action:** Job marked as FAILED, message Ack'd

### Dead Letter Queue

**Failed messages go to DLQ after max retries:**
- Queue: `csv.export.queue.dlq`
- Manual intervention required
- Monitoring alerts should trigger

## Monitoring & Observability

### Key Metrics

1. **Export Creation Rate**
   - Gauge: Active exports per workspace
   - Counter: Total exports created

2. **Export Success Rate**
   - Counter: Successful exports
   - Counter: Failed exports
   - Histogram: Export duration by row count

3. **Queue Health**
   - Gauge: Queue depth
   - Gauge: Consumer lag
   - Counter: DLQ message count

### Logging

**Structured logs include:**
- `export_job_id` - For tracing
- `workspace_id` - For access logs
- `table_id` - For debugging
- `row_count` - For performance analysis
- `file_size` - For S3 costs

### Audit Logs

**All exports are audited:**
- Event type: `table_exported`
- Includes: Table ID, row count, S3 path
- Stored in `AuditLog` table

## Implemented Features

### ✅ 1. Selective Column Export
- Users can export specific columns via `columnIds` array
- Falls back to all visible columns if not provided
- Consumer fetches only specified columns preserving order
- **Optimization**: Only fetches cell data for requested columns (not all table columns)

### ✅ 2. Selective Row Export
- **Advanced Filters:** Export filtered data matching conditions
- **All Rows:** Export entire table (max 50,000 rows)
- Filters use same format as GetTableData API

### ✅ 3. Filter Consistency
- Uses same filter format as GetTableData API
- Shared filter implementation in `utils/filter.go`
- Supports nested groups, multiple operators
- Pre-validates row count before creating export job

### ✅ 4. Row Limit Protection
- Maximum 50,000 rows per export
- Validated at both service (job creation) and consumer (processing) layers
- Clear error messages when limit exceeded

### ✅ 5. Optimized Data Fetching
- Fetches ONLY cells for columns being exported
- Uses `GetCellsByColumnIDs` with specific column list
- Reduces memory usage and database load significantly
- Example: Exporting 3 columns from a 50-column table fetches 94% less data

## Future Enhancements

### 1. Streaming for Large Tables

**Problem:** Current 50,000 row limit

**Solution:**
- Implement cursor-based pagination
- Stream CSV directly to S3 using multipart upload
- Target: Support tables with 500K+ rows

### 2. Export History

**Feature:** Show user's export history

**Implementation:**
- Add `GET /api/v1/tables/:tableId/exports` endpoint
- Return paginated list of exports
- Include status, creation date, expiry, filters used

### 3. Export Scheduling

**Feature:** Schedule recurring exports

**Implementation:**
- Add `ExportSchedule` table
- Use Asynq for scheduling
- Email notification on completion
- Support saved filter configurations

### 4. Export Templates

**Feature:** Save export configurations (columns + filters)

**Implementation:**
- Add `ExportTemplate` table
- Allow users to save columnIds + filter combinations
- One-click export with saved template

## Testing Strategy

### Unit Tests

**Service Layer (`services/exports_test.go`):**
- Test `CreateExportCSVJob` with valid/invalid inputs
- Test `GetExportCSVJob` with different job statuses
- Test `sanitizeFileName` edge cases
- Mock repository, event producer, S3 client

**Repository Layer:**
- Test CRUD operations
- Test workspace validation
- Test concurrent updates

### Integration Tests

**API Tests:**
- Test full create → poll → download flow
- Test authentication/authorization
- Test error responses

**Consumer Tests:**
- Test CSV generation with various data types
- Test S3 upload
- Test error handling and retries

### Load Tests

**Performance Benchmarks:**
- 100 concurrent export requests
- Export 10K rows
- Export 100K rows (streaming)
- Measure: Response time, memory usage, queue lag

## Deployment Notes

### Environment Variables

```bash
# S3 Configuration
AWS_REGION=us-west-2
S3_BUCKET_NAME=texau-exports

# RabbitMQ Configuration
RABBITMQ_URL=amqp://user:pass@localhost:5672/

# Database
DATABASE_URL=postgresql://user:pass@localhost:5432/texau_v3
```

### Database Migration

```bash
# Apply migration
psql -h localhost -U postgres -d texau_v3 \
  -f services/backend/migrations/add_export_job_table.sql
```

### Infrastructure

**Required Resources:**
- PostgreSQL (existing)
- RabbitMQ (existing)
- S3 bucket with lifecycle policy (delete after 30 days)

**Consumer Scaling:**
- Deploy as part of backend service (shared process)
- Scales with backend replicas
- Worker count: 5 (configurable)

## References

- [API reference](../../../docs/public/api/API_REFERENCE.md#backend-api-port-8080) and [routes](../router/router.go) for `POST /api/v1/tables/:tableId/export` and `GET /api/v1/exports/:exportId`
- [HTTP examples and access checks](../router/export_routes_test.go)
- [Export service tests](../services/csv_export_test.go) and [CSV consumer tests](../consumer/csv_export_consumer_test.go)
