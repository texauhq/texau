# TexAu V3 System Architecture

Follow a self-hosted request through Next.js, the Go API, the workflow service and their queues.

> **Editable Diagrams:** Every diagram below has a matching triplet in `docs/public/architecture/diagrams/` - Mermaid source (`.mmd`), vector/raster renders (`.svg`, `.png`), and a box-by-box editable `.excalidraw` scene you can open at [excalidraw.com](https://excalidraw.com) (`File → Open`).

---

## 1. Whole-System Architecture

![System Overview](./diagrams/system-overview.png)

*Sources:* [`system-overview.mmd`](./diagrams/system-overview.mmd) · [`system-overview.svg`](./diagrams/system-overview.svg) · [`system-overview.excalidraw`](./diagrams/system-overview.excalidraw)

### Core Components & Ports

| Service / Layer | Tech Stack | Ports | Primary Responsibility |
|---|---|---|---|
| **Web App (`web/apps/app`)** | Next.js 16.4.6 (App Router), React 19, TypeScript 5.8, Tailwind 4, AG Grid 34, Slate.js, Redux Toolkit + RTK Query | `:3000` (Docker and dev) | Spreadsheet workbook UI, column builders, integrations/OAuth flows, templates gallery, settings, SSE live updates |
| **Backend API (`services/backend`)** | Go, Gin, Uber FX (`fx.StopTimeout(60s)`), GORM, Asynq | `:8080` HTTP/SSE, `:5050` gRPC | REST API, auth & RBAC, workspace/table CRUD, webhook ingestion & backpressure, scheduled runs, SSE fanout, background consumers |
| **Workflow Engine (`services/workflow`)** | Go, Uber FX, Gin (`/health`, dynamic choices) | `:8082` (host) / `:8080` (container) | Weighted fair-queued DAG execution, 5 column engines, waterfall fallback, formula evaluation, provider rate limiting, L1/L2 enrichment cache |
| **PostgreSQL 17 (`db/`)** | PostgreSQL 17 + `pgvector`, `pg_trgm`, `pgcrypto`, `uuid-ossp`, `btree_gin` | `:5432` | System of record (49+ baseline tables, plain SQL migrations `0001`–`0031`), L2 enrichment cache (30d), formula RAG embeddings, encrypted DB credential store (OSS) |
| **Redis 7.4 (`pkg/lua/`)** | Redis 7.4 + 16 embedded Lua scripts | `:6379` | Atomic credit reservations & quotas, multi-bucket provider rate limits, Composio monthly workspace caps, L1 enrichment cache (1h), Asynq queues, job cancellation pub/sub (`job.cancel`), local JWT revocation, webhook idempotency & workspace caps |
| **RabbitMQ 3.13 (`pkg/clients/rabbitmq/`)** | RabbitMQ (AMQP + Management UI) | `:5672` / `:15672` | Async job dispatch (`texau.events`), multi-replica SSE fanout (`texau.table.data`), credit sync (`credit.sync`), dead-lettering (`dlx`) |
| **Object Storage (`storage/s3.go`)** | AWS S3 (Cloud) / MinIO (OSS) | `:9000` (MinIO) | CSV import uploads (up to 10 MB), streamed CSV exports (up to 50k rows), presigned URLs via `S3_PUBLIC_ENDPOINT` |

---

## 2. Backend Service Architecture (`services/backend/`)

### Layering & Dependency Injection
The backend is wired with **Uber FX** (`services/backend/main.go`) and enforces strict layering:
- **Handlers (`handlers/`)** parse HTTP requests, bind/validate DTOs, and serialize responses.
- **Services (`services/`)** own business logic, formula validation (`internal/formula/`), webhook ingestion (`webhook_ingest.go`), CRM two-way sync (`crm_sync_service.go`), and quota checks (`gateway/gateway.go`).
- **Data (`data/`)** owns GORM/PostgreSQL persistence via `RepositoryManager`.
- **Consumers (`consumer/`)** call `services.Service` directly (never handlers).

### API Surface & Middleware Chain (`services/backend/router/router.go`)
1. **Global chain:** `Recovery` → `RequestID` → `Tracing` → `Logging` → `ClientIPContext` → `CORS` → optional `APIGateway`.
2. **Auth & Tenant Isolation (`middleware/auth.go`):**
   - Resolves `AUTH_PROVIDER`: `clerk` (verifies Clerk JWT against `CLERK_ISSUER`) or `local` (verifies HS256 JWT + Redis session revocation store; fails closed with `503` if Redis is unreachable).
   - Enforces workspace RBAC (`OWNER`, `ADMIN`, `EDITOR`, `VIEWER`), read-only guards, plan entitlements, and Redis-backed workspace rate limits.
   - `RequireAdmin()` re-queries PostgreSQL (`user.IsPlatformAdmin()`) rather than trusting request context claims.
3. **Internal gRPC Server (`:5050`, `clients/grpc/server.go`):**
   - Exposes `BackendService.CheckAndAwardMilestone` to `services/workflow`.
   - When `COPILOT_ENABLED=true`, registers 10 `agentpb` Copilot services (`TemplateService`, `FormulaService`, `ActionService`, `WaterfallService`, `IntegrationService`, `PromptService`, `ImportService`, `CreditsService`, `BillingService`, `CsvService`).
   - Non-loopback binds require `GRPC_SHARED_SECRET` (≥32 chars) validated in constant time via `x-texau-grpc-secret`.

### Background Consumers & Scheduler (`internal/lifecycle.go`, `scheduler/`)
The backend consumes CSV imports and exports, notifications, email, table updates, webhooks, table completions and deletion jobs. The scheduler starts table runs and checks for self-hosted updates.

---

## 3. Execution & Data Flow (`services/workflow/` + Webhooks + SSE)

![Execution & Data Flow](./diagrams/execution-data-flow.png)

*Sources:* [`execution-data-flow.mmd`](./diagrams/execution-data-flow.mmd) · [`execution-data-flow.svg`](./diagrams/execution-data-flow.svg) · [`execution-data-flow.excalidraw`](./diagrams/execution-data-flow.excalidraw)

### Trigger → Fair Queue → DAG → Real-Time UI
1. **Triggers:**
   - **Direct / Scheduled Table Runs:** `POST /api/v1/tables/:tableId/run` (or Asynq schedule) enqueues a `JobQueue` record and publishes `table.execution` to RabbitMQ `texau.events`.
   - **Inbound Webhooks (`POST /webhooks/:endpoint_id`, `POST /webhooks/hubspot`):** Protected by `Backpressure` middleware (atomic cap `WEBHOOK_MAX_INFLIGHT=35000`, `503 Retry-After: 5`), per-endpoint RPS limiter (`WEBHOOK_ENDPOINT_RPS=100`), HMAC-SHA256 / Bearer verification, JSON Schema validation, and Redis `SETNX` idempotency. `WebhookEventConsumer` (16 workers, per-workspace Redis Lua ZSET concurrency cap `4`) inserts/upserts rows and batches table runs via `webhook_run_batcher.go` (1.5s window / 500 rows max).
2. **Weighted Fair Scheduling (`services/workflow/consumer/`):**
   - `JobDispatcher` pops jobs from a min-heap ordered by `virtualTime / planScore` (with a `+2` priority bonus for small jobs ≤100 rows), bounded by Redis-backed `WorkspaceLimiter` per-workspace concurrency caps.
   - `WORKER_POOL_SIZE` (default 10) executes jobs concurrently; `ROW_WORKER_POOL_SIZE` (default 5) executes rows concurrently within each job.
   - `JobRecovery` heartbeats active jobs and reaps orphaned jobs from crashed pods. Instant cancellation propagates over Redis Pub/Sub channel `job.cancel`.
3. **5 Column Engines (`services/workflow/processor/engines/`):**
   - `static` - User/imported static values.
   - `datasource` - Paginated or async data ingestion (e.g., AI ARK lead search).
   - `processor` - Declarative `ActionRegistry` HTTP calls (SSRF-protected), native AI providers (`openai`, `anthropic`, `gemini`, `perplexity`, `openrouter`), Composio tools/proxies (`composio_executor.go`), Google Sheets adapter, and custom HTTP API endpoints (`http_endpoint.go`).
   - `derived` - Pure-Go `FormulaEvaluator` (21 built-in functions, `{{column_id}}.prop` interpolation, max depth 256, max string 1 MiB).
   - `out` - Outbound push/webhook/CRM export actions (SSRF-protected).
   - **Waterfall Groups:** Execute provider columns sequentially per group and short-circuit on the first successful provider, populating the parent and multi-output child columns.
4. **Rate Limiting & Two-Tier Caching:**
   - `pkg/lua/scripts/provider_rate_limit_multi.lua` atomically enforces per-action limits, provider-wide growing buckets, and per-workspace fair-share throttling (`RATE_LIMIT_WORKSPACE_FAIR_SHARE_PCT=20`) when using shared keys, plus 429 `Retry-After` backoff.
   - `EnrichmentCacheManager` checks **L1 Redis (1h TTL)** → **L2 PostgreSQL (30d TTL, stale-while-revalidate)** before making external calls. Tenant-scoped OAuth and Composio actions always bypass the global enrichment cache.
5. **Live SSE Updates:**
   - Workflow writes results to PostgreSQL (`CellData`, `JobQueue`) and publishes `row_updated` / `job_status_updated` events to the `texau.table.data` **fanout** exchange.
   - Every backend replica's `TableDataConsumer` receives the broadcast and pushes SSE frames to connected browser clients (`maxSSEClientsPerUser=20`, `maxSSEClientsGlobal=5000`, 30s keep-alive, 10m TTL).

---

## 4. Frontend Architecture (`web/`)

### Workspace & Stack
`web/` is a standalone `pnpm` + `turbo` monorepo (`web/apps/app`, `web/apps/storybook`, and 11 `web/packages/*` packages):
- **Framework:** Next.js `16.4.6` App Router, React `19.2.1`, TypeScript `5.8.3`, Tailwind CSS `4.1.7`.
- **UI & Spreadsheet:** `@repo/design-system` (Radix UI + shadcn/ui + Tailwind 4), `AGDataGrid` wrapping AG Grid `34.3.1` (Community by default; Enterprise dynamically loaded only if `NEXT_PUBLIC_AG_GRID_LICENSE` is set), and **Slate.js** (`SlateColumnBadgeEditor.tsx`) for inline `{{column}}` badge editing across prompts, formulas, and HTTP bodies.
- **State & Data Fetching:**
  - **Redux Toolkit (`store/index.ts`)** manages `user`, `workspace`, `workbook`, `ui`, `api`, and `billing` slices.
  - **Dual API Layer:** RTK Query (`store/api/baseApi.ts`, automatically resetting cache on workspace switch via `TokenBridge.tsx`) + imperative `createApiClient` (`services/apiClient.ts`) attaching `Authorization: Bearer <token>`, `X-Workspace-Id`, and `X-Organisation-Id`.
  - **Server-to-Backend Calls:** Server components and Next.js route handlers call `TEXAU_API_INTERNAL_URL ?? NEXT_PUBLIC_API_URL` (e.g., `http://backend:8080/api/v1` inside Docker).
- **Real-Time SSE (`useSSE.ts`, `useNotificationSSE.ts`):** Uses `fetch` + `ReadableStream` (not native `EventSource`) so authenticated headers can be sent, with exponential backoff + jitter (`1s–30s`).
- **Next.js API Proxy Routes (`app/api/`):** Local-auth routes (`/api/auth/[action]`, `/api/auth/change-password`) and an SSRF-hardened `/api/http-test` proxy (pinned DNS, no redirects, 15s timeout, 5 MB cap; disableable via `TEXAU_HTTP_TEST=0`).

---

## 5. Self-hosted configuration

The public release ships the self-hosted services and frontend. Hosted billing code stays private. The [edition loader](../../../pkg/clients/edition/edition.go) rejects hosted mode and billing in public builds. Use `EDITION=oss` and `BILLING_ENABLED=false`. The default setup uses local sign-in and stores encrypted credentials in PostgreSQL. Back up the encryption key separately from the database.

### Frontend build

When built with `NEXT_PUBLIC_TEXAU_EDITION=oss`:
- **Auth Aliasing (`lib/authAliases.ts`):** Both Webpack and Turbopack alias `@repo/auth/*` to `web/packages/auth/local/*` (identical React hook surface backed by `HttpOnly; SameSite=Lax` `tx_session`/`tx_user` cookies and `/api/auth/*` CSRF-checked proxies).
- **Commercial Grid Stripping (`lib/gridAliases.ts`):** When `NEXT_PUBLIC_AG_GRID_LICENSE` is unset, `ag-grid-enterprise` aliases to `enterpriseStub.ts` (MIT-only AG Grid Community).
- **CI Bundle Gate (`pnpm check:oss-bundle`):** Scans `.next` output and **fails CI** if any Clerk (`@clerk/`, `clerk.com`, `ClerkProvider`) or AG Grid Enterprise license strings leak into the OSS build.
- **Single-Image Runtime URL Injection (`docker-entrypoint.sh`):** Placeholder origins baked into the standalone Next.js build (`http://texau-{app,api,storage}-url.invalid`) are replaced at container startup from `FRONTEND_URL`, `BACKEND_URL`, and `S3_PUBLIC_ENDPOINT`.

### Runtime capabilities
- **`GET /api/v1/config` (`services/backend/handlers/config.go`):** Exposes resolved `edition`, `version`, `auth.provider`, `billingEnabled`, `copilotEnabled`, `richApiRequired`, `emailEnabled`, `allowSignup`, and integration/service flags.
- **`CapabilitiesProvider` (`web/apps/app/lib/capabilities.server.ts`):** Server-fetches `/api/v1/config` (5-minute revalidate, 3s timeout) and drives UI visibility (`useBillingEnabled()`, `/settings/setup` OSS diagnostics page, hiding credit badges and Billing/Usage tabs).
- **Zero-Telemetry & Strict CSP ([`telemetry.md`](../telemetry.md), `web/apps/app/lib/csp.ts`):** OSS sends zero telemetry to TexAu; Vercel Analytics, Google Analytics, Chatwoot, Sentry, PostHog, GrowthBook, Knock, Arcjet, and BetterStack are either stripped or strictly opt-in via env vars, and `buildCsp()` removes all unconfigured third-party domains.
