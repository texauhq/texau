# Pagination Feature — Technical Documentation

## Overview

The pagination system enables datasource columns to fetch data from external APIs across multiple pages, accumulating results into table rows. It supports three distinct pagination strategies — **cursor**, **offset**, and **page** — and operates exclusively in **column-level execution mode** (one API call sequence per column, not per row).

---

## Architecture

### Component Responsibilities

```
┌──────────────────────────────────────────────────────────────────────────┐
│                         PAGINATION SYSTEM                               │
├──────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  ┌─────────────────────────────────────────────────────────────────┐     │
│  │  ActionRegistry.ActionConfig (JSON)                             │     │
│  │  ┌──────────────────────────────────────────────┐               │     │
│  │  │  "pagination": {                             │               │     │
│  │  │    "type": "cursor" | "offset" | "page",     │  ← Config    │     │
│  │  │    "max_count": 1000,                        │    Source     │     │
│  │  │    "page_size": 100,                         │               │     │
│  │  │    "pagination_param": "after",               │               │     │
│  │  │    "limit_param": "first",                   │               │     │
│  │  │    "next_value_path": "$.paging.next.after"  │               │     │
│  │  │  }                                           │               │     │
│  │  └──────────────────────────────────────────────┘               │     │
│  └─────────────────────────────────────────────────────────────────┘     │
│       │                                                                  │
│       ▼                                                                  │
│  ┌─────────────────────────────────┐    ┌──────────────────────────┐    │
│  │  entities.ParsePaginationConfig │───▶│ entities.PaginationConfig│    │
│  │  (Single parse, reused)         │    │ (Passed via ExecRequest) │    │
│  └─────────────────────────────────┘    └──────────┬───────────────┘    │
│                                                     │                    │
│       ┌─────────────────────────────────────────────┤                    │
│       │                                             │                    │
│       ▼                                             ▼                    │
│  ┌──────────────────────┐              ┌──────────────────────────┐     │
│  │  EXECUTOR LAYER      │              │  ENGINE LAYER            │     │
│  │  (datasource_        │              │  (datasource/engine.go)  │     │
│  │   executor.go)       │              │                          │     │
│  │                      │              │  • buildHTTPRequest      │     │
│  │  • Pagination loop   │──API call──▶│  • Template substitution │     │
│  │  • Type-based        │              │  • PaginationStrategy    │     │
│  │    advancement       │◀─response───│  • extractNextCursor     │     │
│  │  • Row filling       │              │  • processAPIResponse    │     │
│  │  • Safety guards     │              │                          │     │
│  └──────────────────────┘              └──────────────────────────┘     │
│                                                                          │
└──────────────────────────────────────────────────────────────────────────┘
```

### Layer Separation

| Layer | File | Responsibility |
|-------|------|----------------|
| **Config** | `entities/pagination.go` | `PaginationConfig` struct + `ParsePaginationConfig` helper |
| **Executor** | `processor/datasource_executor.go` | Pagination loop, type-based advancement, row filling, safety guards |
| **Engine** | `processor/engines/datasource/engine.go` | HTTP request building, template substitution, pagination strategies, cursor extraction |
| **Request** | `utils/interface.go` | `ExecutionRequest.PaginationConfig` — explicit contract between executor and engine |

---

## Data Model

### PaginationConfig

```go
// entities/pagination.go
type PaginationConfig struct {
    Type          string  // "cursor", "offset", "page" (default: "cursor")
    PaginationParam string // API param name for pagination position (e.g., "after" for cursor, "skip" for offset)
    LimitParam    string  // API param name for limit (e.g., "first", "take")
    MaxCount      int     // Hard limit for total rows to fetch
    PageSize      int     // Rows per page (limit per API call)
    NextValuePath string  // JSONPath to extract next cursor from response
}
```

### Where Config Lives

```
ActionRegistry (DB row)
  └── ActionConfig (JSONB column)
        └── "pagination" key (JSON object)
              └── Parsed into PaginationConfig
```

### Environment Defaults

| Variable | Default | Purpose |
|----------|---------|---------|
| `DEFAULT_PAGINATION_MAX_ROWS` | 1000 | Max total rows to fetch across all pages |
| `DEFAULT_PAGINATION_PAGE_SIZE` | 100 | Rows per API call |
| `MAX_ROW_EXPANSION_LIMIT` | 1000 | Max new rows that can be created |

---

## Pagination Types

### 1. Cursor-Based Pagination (`type: "cursor"`)

**How it works:** The API response contains a cursor/token pointing to the next page. The executor follows these cursors until the API returns an empty cursor.

**Typical APIs:** HubSpot, Stripe, Slack, GraphQL relay-style APIs.

**Config example:**
```json
{
  "pagination": {
    "type": "cursor",
    "max_count": 500,
    "page_size": 100,
    "next_value_path": "$.paging.next.after"
  }
}
```

**Flow:**
```
Page 1: GET /api/contacts?limit=100
  → Response includes paging.next.after = "abc123"
Page 2: GET /api/contacts?limit=100&after=abc123
  → Response includes paging.next.after = "def456"
Page 3: GET /api/contacts?limit=100&after=def456
  → Response has no paging.next.after → STOP
```

**Advancement logic (executor):**
```
nextCursor from API response via extractNextCursor()
if nextCursor == "" → break
currentCursor = nextCursor
```

**Template variables used:** `{{after}}`, `{{limit}}`

**Special behavior:** On the first page, `{{after}}` is intentionally omitted from the query string (cursor is empty), because most cursor APIs error on `after=""`.

---

### 2. Offset-Based Pagination (`type: "offset"`)

**How it works:** The executor self-advances a numeric offset by `pageSize` after each page. The API does not return pagination state — the executor calculates it.

**Typical APIs:** REST APIs with `offset`/`limit` or `skip`/`take` params.

**Config example:**
```json
{
  "pagination": {
    "type": "offset",
    "max_count": 1000,
    "page_size": 50,
    "pagination_param": "skip",
    "limit_param": "take"
  }
}
```

**Flow:**
```
Page 1: GET /api/records?skip=0&take=50
  → Returns 50 results
Page 2: GET /api/records?skip=50&take=50
  → Returns 50 results
Page 3: GET /api/records?skip=100&take=50
  → Returns 30 results (< 50) → STOP (last page detected)
```

**Advancement logic (executor):**
```
currentOffset += pageSize
currentCursor = strconv.Itoa(currentOffset)
if apiResultCount < pageSize → break (last page)
```

**Template variables used:** `{{offset}}`, `{{limit}}`

---

### 3. Page-Based Pagination (`type: "page"`)

**How it works:** Identical to offset-based, but the engine also substitutes a `{{page}}` template variable derived from the offset: `page = (offset / limit) + 1`.

**Typical APIs:** APIs that use page numbers instead of offsets.

**Config example:**
```json
{
  "pagination": {
    "type": "page",
    "max_count": 500,
    "page_size": 25
  }
}
```

**Flow:**
```
Page 1: GET /api/items?page=1&limit=25     (offset=0,  page=(0/25)+1=1)
  → Returns 25 results
Page 2: GET /api/items?page=2&limit=25     (offset=25, page=(25/25)+1=2)
  → Returns 25 results
Page 3: GET /api/items?page=3&limit=25     (offset=50, page=(50/25)+1=3)
  → Returns 10 results (< 25) → STOP
```

**Advancement logic:** Same as offset — `currentOffset += pageSize`, last page detected by `apiResultCount < pageSize`.

**Template variables used:** `{{page}}`, `{{limit}}`, optionally `{{offset}}`

---

## Complete Execution Flow

### Top-Level Entry

```
WorkflowExecutor.ExecuteWorkflow()
  └── executeDatasourceColumnOnce()  ← column-level mode
```

### Detailed Flow Diagram

```
executeDatasourceColumnOnce(ctx, workflowMsg, column, jobCache)
│
├── STEP 1: (removed) blank rows are no longer read up front; each page reserves
│   its rows under the table lock, see "Row Filling Modes"
│
├── STEP 2: Configure pagination
│   ├── Load defaults from Config
│   │   ├── maxCount = DefaultPaginationMaxRows (fallback: 1000)
│   │   └── pageSize = DefaultPaginationPageSize (fallback: 100)
│   │
│   ├── Parse PaginationConfig from ActionRegistry
│   │   └── entities.ParsePaginationConfig(actionRegistry.ActionConfig)
│   │       → pagConfig *PaginationConfig
│   │
│   ├── Override defaults with config values
│   │   ├── pagConfig.MaxCount  → maxCount
│   │   ├── pagConfig.PageSize  → pageSize
│   │   └── pagConfig.Type      → paginationType (default: "cursor")
│   │
│   └── Calculate safety cap
│       └── maxIterations = (maxCount / pageSize) + 2
│
├── STEP 3: Pagination Loop
│   │
│   │   ┌────────────────────────────────────────────────────────────┐
│   │   │                   LOOP ITERATION                          │
│   │   ├────────────────────────────────────────────────────────────┤
│   │   │                                                            │
│   │   │  Guard 1: totalRowsAffected >= maxCount? → BREAK          │
│   │   │  Guard 2: loopCount >= maxIterations?    → BREAK (warn)   │
│   │   │                                                            │
│   │   │  ┌──────────────────────────────────────────────────────┐  │
│   │   │  │ executeDatasourceAPICall(cursor, pageSize, pagConfig)│  │
│   │   │  │  ├── Build ExecutionRequest with:                    │  │
│   │   │  │  │   ├── CurrentCursor = currentCursor               │  │
│   │   │  │  │   ├── PageSize = pageSize                         │  │
│   │   │  │  │   └── PaginationConfig = pagConfig                │  │
│   │   │  │  ├── Engine.Execute()                                │  │
│   │   │  │  │   ├── buildHTTPRequest (template substitution)    │  │
│   │   │  │  │   ├── PaginationStrategy.ApplyPagination          │  │
│   │   │  │  │   ├── executeAPICall (HTTP + retries)             │  │
│   │   │  │  │   ├── processAPIResponse                          │  │
│   │   │  │  │   └── extractNextCursor (JSONPath / HubSpot)      │  │
│   │   │  │  └── Return (apiResponse, nextCursor, error)         │  │
│   │   │  └──────────────────────────────────────────────────────┘  │
│   │   │                                                            │
│   │   │  preExtractChildColumns(column, apiResponse)               │
│   │   │  → extractions[], apiResultCount                           │
│   │   │                                                            │
│   │   │  if apiResultCount == 0 → BREAK                           │
│   │   │                                                            │
│   │   │  ┌──────────────────────────────────────────────────────┐  │
│   │   │  │ Row Filling Decision                                 │  │
│   │   │  ├──────────────────────────────────────────────────────┤  │
│   │   │  │ reserveDatasourcePageRows (one transaction, table    │  │
│   │   │  │ advisory lock, ReserveExpansionRowsWithCells):       │  │
│   │   │  │   → Fill blank rows first, in table order            │  │
│   │   │  │   → Create new rows only for results left over       │  │
│   │   │  │   → Write parent + same-table child cells            │  │
│   │   │  │ then write cross-table child cells                   │  │
│   │   │  └──────────────────────────────────────────────────────┘  │
│   │   │                                                            │
│   │   │  totalRowsAffected += rowsAffected                        │
│   │   │  loopCount++                                               │
│   │   │                                                            │
│   │   │  ┌──────────────────────────────────────────────────────┐  │
│   │   │  │ Page Advancement (switch paginationType)             │  │
│   │   │  ├──────────────────────────────────────────────────────┤  │
│   │   │  │ case "offset", "page":                               │  │
│   │   │  │   currentOffset += pageSize                          │  │
│   │   │  │   currentCursor = strconv.Itoa(currentOffset)        │  │
│   │   │  │   if apiResultCount < pageSize → BREAK (last page)  │  │
│   │   │  │                                                      │  │
│   │   │  │ default ("cursor"):                                  │  │
│   │   │  │   if nextCursor == "" → BREAK (no more pages)       │  │
│   │   │  │   currentCursor = nextCursor                         │  │
│   │   │  └──────────────────────────────────────────────────────┘  │
│   │   │                                                            │
│   │   └────────────────────────────────────────────────────────────┘
│   │                          ↑ loop back
│   │
│   └── Return totalRowsAffected
```

---

## Engine-Level: How Pagination Params Reach the API

### Two Mechanisms (Can Coexist)

#### Mechanism A: Template Variable Substitution

The action config's `query` map can contain template variables that the engine substitutes at request time:

```json
{
  "url": "https://api.example.com/contacts",
  "method": "GET",
  "query": {
    "limit": "{{limit}}",
    "offset": "{{offset}}",
    "page": "{{page}}",
    "after": "{{after}}"
  }
}
```

**Substitution rules:**

| Variable | Value Source | Behavior |
|----------|-------------|----------|
| `{{limit}}` | `limit` param (from `PageSize`) | Always substituted |
| `{{offset}}` | `offset` param (numeric offset) | Always substituted |
| `{{page}}` | Derived: `(offset / limit) + 1` | 1-based page number |
| `{{after}}` | `cursor` param (string cursor) | **Omitted on first page** — when cursor is empty or "0", `allReplaced` is set to `false`, causing the entire query param to be dropped. This prevents sending `after=""` which would error on most APIs. |

**Param omission rule:** After substitution, a query param is only included if:
```go
substituted != "" && allReplaced && !strings.Contains(substituted, "{{")
```

#### Mechanism B: PaginationStrategy Auto-Injection

If `actionConfig["paginationStrategy"]` is set, the engine auto-injects pagination params after template substitution:

```
determinePaginationStrategy(actionConfig, pagConfig)
  → PaginationStrategy.ApplyPagination(queryParams, offset, limit)
```

| Strategy | `paginationStrategy` value | Params Injected | Configurable Names |
|----------|---------------------------|-----------------|-------------------|
| `OffsetPaginationStrategy` | `"offset"` | `{offsetKey}` + `{limitKey}` | `PaginationParam` → offset key (default `"offset"`), `LimitParam` → limit key (default `"limit"`) |
| `CursorPaginationStrategy` | `"cursor"` | `{limitKey}` only | `LimitParam` → limit key (default `"limit"`). Cursor value comes from `{{after}}` template. |
| `TemplatePaginationStrategy` | `"template"` | None | All params must be in templates |
| *(not set)* | *(absent)* | None | Params must be in templates |

**Note:** `ApplyPagination` only adds params that are **not already present** in `queryParams`, so template-defined params take precedence.

---

## Cursor Extraction

### Priority Chain

```
extractNextCursor(responseJSON, paginationConfig)
│
├── 1. PaginationConfig.NextValuePath (if set)
│   └── JSONPath extraction via utils.ExtractWithPositionPreservation
│       Example: "$.paging.next.after" → "abc123"
│
└── 2. Return "" (no next cursor → pagination stops for cursor type)
```

### How nextCursor Flows Back to the Executor

```
Engine.Execute()
  └── processAPIResponse() returns (result, nextCursor, err)
        └── nextCursor stored in result.Metadata["next_cursor"]

executeDatasourceAPICall()
  └── reads result.Metadata["next_cursor"]
        └── returns to pagination loop as nextCursor
```

---

## Row Filling Modes

Each pagination iteration writes its page with `reserveDatasourcePageRows`, which calls
`ReserveExpansionRowsWithCells`: blank rows are selected, overflow rows created and cells written
in one transaction under the table's advisory lock, so two runs on one table never fill the same
blank rows. Blank rows are looked up again on every page. The two outcomes below are no longer
separate functions; they describe what one reservation does.

### Update Mode

**Condition:** the table has at least `apiResultCount` blank rows

```
API returns N results, N empty rows available
  → Fill first N empty rows with results
  → Remaining blank rows are found again by the next page
  → No new rows created
```

### Append Mode

**Condition:** the table has fewer than `apiResultCount` blank rows

```
API returns N results, M empty rows available (N > M)
  → Fill all M empty rows with first M results
  → Create (N - M) new rows for remaining results
  → Rows written per page (filled + new) capped by MaxRowExpansionLimit
```

### Row Data Structure Per Iteration

For each row (existing or new), the system creates:
- **1 parent cell** — stores the full API response in the parent datasource column
- **N child cells** — each child column gets its value extracted via JSONPath from the response

```
preExtractChildColumns(column, apiResponse)
  → For each output param in OutputMapping:
      → Extract values array via outputPath JSONPath
  → Return extractions[], maxResultArrayLength

buildChildCellsForRow(rowID, jobID, resultIndex, extractions)
  → For each extraction:
      → Get value at extractions[i].values[resultIndex]
      → Apply transforms from output param schema
      → Create CellData with SetValueInCell
```

---

## Safety Guards

| Guard | Location | Trigger | Effect |
|-------|----------|---------|--------|
| **Max count** | Executor loop entry | `totalRowsAffected >= maxCount` | Break loop, log info |
| **Max iterations** | Executor loop entry | `loopCount >= maxIterations` | Break loop, log warning |
| **Empty results** | After API call | `apiResultCount == 0` | Break loop |
| **Last page (offset/page)** | After advancement | `apiResultCount < pageSize` | Break loop |
| **No cursor (cursor)** | After advancement | `nextCursor == ""` | Break loop |
| **Row expansion limit** | Per page | `apiResultCount > MaxRowExpansionLimit` | Truncate to limit |

### maxIterations Calculation

```
maxIterations = (maxCount / pageSize) + 2
```

The `+2` provides headroom for edge cases (partial last page, off-by-one).

---

## Caching Behavior

### LRU Cache (Job-Level)

API responses are cached per `(actionID, accountID, offset)`:

```go
apiCacheKey = fmt.Sprintf("%s_%s_offset_%s", actionID, accountID, cacheOffsetKey)
// cacheOffsetKey defaults to "0" when apiOffsetStr is empty
```

- **Cache hit:** Skip API call, process cached response
- **Cache scope:** Job lifetime (shared across rows/columns with same action + offset)
- **Cross-account safety:** `accountID` in key prevents data mixing for CRM APIs

### Offset Persistence (Database)

After processing, the engine persists the next offset to the database:

```go
updateDatasourceOffset(columnID, columnConfig, newOffsetStr)
  → Updates DatasourceConfig in TableColumn
  → Preserves all other ColumnConfig fields
```

This enables **cross-job pagination continuity** — the next job picks up where the last one left off.

---

## ActionConfig JSON Schema

### Full Example with All Pagination Fields

```json
{
  "url": "https://api.example.com/v3/contacts",
  "method": "GET",
  "query": {
    "limit": "{{limit}}",
    "after": "{{after}}"
  },
  "headers": {
    "Authorization": "Bearer {{access_token}}"
  },
  "paginationStrategy": "cursor",
  "pagination": {
    "type": "cursor",
    "max_count": 500,
    "page_size": 100,
    "pagination_param": "after",
    "limit_param": "limit",
    "next_value_path": "$.paging.next.after"
  }
}
```

### Field Reference

| Field | In | Purpose | Used By |
|-------|----|---------|---------|
| `pagination.type` | `PaginationConfig` | Drives executor advancement strategy | Executor (`switch paginationType`) |
| `pagination.max_count` | `PaginationConfig` | Total row cap | Executor (loop guard) |
| `pagination.page_size` | `PaginationConfig` | Rows per API call | Executor + Engine (limit param) |
| `pagination.pagination_param` | `PaginationConfig` | API param name for pagination position (cursor or offset) | Engine (`OffsetPaginationStrategy.OffsetParam`) |
| `pagination.limit_param` | `PaginationConfig` | API param name for limit | Engine (`*Strategy.LimitParam`) |
| `pagination.next_value_path` | `PaginationConfig` | JSONPath for cursor extraction | Engine (`extractNextCursor`) |
| `paginationStrategy` | `ActionConfig` (top-level) | Selects auto-injection strategy | Engine (`determinePaginationStrategy`) |
| `query.*` | `ActionConfig` | Template variables for params | Engine (`buildHTTPRequest`) |

---

## Functional Test Cases

### Cursor Pagination

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| C1 | API returns cursor on every page, stops returning on last | Loop follows cursors, breaks when `nextCursor == ""` |
| C2 | API returns same cursor repeatedly (buggy API) | `maxIterations` guard breaks loop |
| C3 | First page request | `{{after}}` param omitted from query string |
| C4 | `next_value_path` configured | Cursor extracted via JSONPath from response |
| C5 | `next_value_path` not configured, HubSpot package | Falls back to `response.paging.next.after` |
| C6 | `next_value_path` not configured, non-HubSpot | No cursor extracted → loop breaks after 1 page |
| C7 | `totalRowsAffected` reaches `maxCount` mid-pagination | Loop breaks before next API call |

### Offset Pagination

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| O1 | API returns full page each time | Offset advances by `pageSize`, continues |
| O2 | API returns fewer results than `pageSize` | Last page detected, loop breaks |
| O3 | API returns 0 results | Loop breaks immediately |
| O4 | `pagination_param` = `"skip"`, `limit_param` = `"take"` | Strategy injects `skip`/`take` params instead of `offset`/`limit` |
| O5 | Offset reaches `maxCount` | Loop breaks on guard check |

### Page Pagination

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| P1 | Normal multi-page fetch | `{{page}}` starts at 1, increments each iteration |
| P2 | `pageSize` = 25, offset = 50 | `{{page}}` = `(50/25)+1` = `3` |
| P3 | Last page has fewer results | Same as O2 — breaks on `apiResultCount < pageSize` |

### Row Filling

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| R1 | 100 API results, 200 empty rows | Update mode: fill 100, 100 empty rows remain |
| R2 | 100 API results, 50 empty rows | Append mode: fill 50 + create 50 new rows |
| R3 | 100 API results, 0 empty rows | Append mode: create 100 new rows |
| R4 | A page exceeds `MaxRowExpansionLimit` rows | Truncated to limit |
| R5 | Multi-page: page 1 fills empties, page 2 creates new | Mode switches from update → append across pages |
| R6 | API returns 0 results on any page | Loop breaks, partial results preserved |

### Safety & Edge Cases

| # | Scenario | Expected Behavior |
|---|----------|-------------------|
| S1 | No `PaginationConfig` in ActionConfig | Defaults: `maxCount=1000`, `pageSize=100`, `type="cursor"` |
| S2 | Invalid `paginationStrategy` value | Error returned, execution fails |
| S3 | `ParsePaginationConfig` fails | Warning logged, defaults used |
| S4 | API call fails mid-pagination | `totalRowsAffected` (partial) returned with error |
| S5 | `maxIterations` reached | Warning logged, loop breaks, partial results returned |
| S6 | Cache hit for current offset | API call skipped, cached response processed |
| S7 | No `paginationStrategy` and no template variables | No pagination params sent — single-page fetch |

---

## Configuration Combinations

### Minimal (Cursor, Defaults)

```json
{
  "pagination": {
    "type": "cursor",
    "next_value_path": "$.meta.next_cursor"
  }
}
```
Uses default `maxCount=1000`, `pageSize=100`. Cursor extracted via JSONPath.

### Offset with Custom Param Names

```json
{
  "pagination": {
    "type": "offset",
    "page_size": 50,
    "max_count": 500,
    "pagination_param": "skip",
    "limit_param": "take"
  },
  "paginationStrategy": "offset",
  "query": {}
}
```
Strategy auto-injects `skip`/`take` params. No template variables needed.

### Page with Templates

```json
{
  "pagination": {
    "type": "page",
    "page_size": 25,
    "max_count": 200
  },
  "query": {
    "page": "{{page}}",
    "per_page": "{{limit}}"
  }
}
```
Template handles param names. No `paginationStrategy` needed.

### HubSpot (Legacy Cursor)

```json
{
  "pagination": {
    "type": "cursor",
    "page_size": 100
  },
  "paginationStrategy": "cursor",
  "query": {
    "limit": "{{limit}}",
    "after": "{{after}}"
  }
}
```
No `next_value_path` — falls back to HubSpot legacy extraction (`response.paging.next.after`).

---

## File Reference

| File | Key Functions |
|------|---------------|
| [entities/pagination.go](../entities/pagination.go) | `PaginationConfig`, `ParsePaginationConfig` |
| [processor/datasource_executor.go](../processor/datasource_executor.go) | `executeDatasourceColumnOnce`, `executeDatasourceAPICall`, `preExtractChildColumns`, `buildChildCellsForRow`, `reserveDatasourcePageRows` |
| [processor/engines/datasource/engine.go](../processor/engines/datasource/engine.go) | `Execute`, `buildHTTPRequest`, `executeAPICall`, `processAPIResponse`, `extractNextCursor`, `determinePaginationStrategy`, `updateDatasourceOffset`, `OffsetPaginationStrategy`, `CursorPaginationStrategy`, `TemplatePaginationStrategy` |
| [utils/interface.go](../utils/interface.go) | `ExecutionRequest.PaginationConfig`, `ExecutionRequest.CurrentCursor`, `ExecutionRequest.PageSize` |
| [entities/yaml_config.go](../entities/yaml_config.go) | `ColumnConfig.CurrentOffset` |
| [entities/config.go](../entities/config.go) | `Config.DefaultPaginationMaxRows`, `Config.DefaultPaginationPageSize`, `Config.MaxRowExpansionLimit` |
