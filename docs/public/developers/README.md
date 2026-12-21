# TexAu V3 Developer & Open-Source Contributor Guide

Welcome to the **TexAu V3** developer documentation. Whether you are new to the project or a long-time **AGPL-3.0** contributor, this guide gives you a clear, copy-pasteable path from cloning the repository to shipping a tested integration, workflow engine or function extension, or reusable table template.

> **New to the architecture?** Read the [System Architecture Guide](../architecture/system-architecture.md) first for visual diagrams of the Next.js frontend, Go backend, Go workflow engine, and self-hosted configuration.

---

## Documentation Map

| Guide | What You Will Build |
|---|---|
| **[Building Integrations](./building-integrations.md)** | Declarative HTTP/REST actions, Direct OAuth2 & CRM two-way sync, Composio tool/proxy integrations, and native Go AI providers |
| **[Plugins, Engines & Functions](./plugins-engines-and-functions.md)** | Workflow `ColumnEngine` extensions, built-in formula functions (+ RAG embeddings), Custom Functions (`/api/v1/custom-functions/*`), inbound webhook vendor presets, and atomic Redis Lua scripts |
| **[Authoring & Testing Templates](./authoring-templates.md)** | Visual-first & SQL-first `TableTemplate` authoring, DAG & enum validation rules, and end-to-end verification with `live-templates.mjs` and `mock-providers.mjs` |
| **[System Architecture](../architecture/system-architecture.md)** | Service topology, ports, Uber FX layering, weighted fair-queued DAG execution, and self-hosted configuration |

---

## Where to Contribute (Contribution Map)

TexAu V3 is a Go + Next.js monorepo organized by clear ownership boundaries:

| Contribution Area | Primary Paths | Guide |
|---|---|---|
| **Declarative HTTP/REST & OAuth2 Integrations** | `db/migrations/`, `services/backend/services/integration_service.go`, `web/apps/app/lib/crmCapability.ts` | [Building Integrations](./building-integrations.md) |
| **Composio OAuth & Toolkits** | `pkg/clients/composio/`, `services/workflow/processor/engines/processor/composio_executor.go`, `db/migrations/` | [Building Integrations](./building-integrations.md#path-c-adding-a-composio-oauthtool-integration) |
| **Native AI Providers & Models** | `services/backend/ai/`, `services/workflow/processor/engines/processor/ai/`, `db/seeds/0003_ai_models.sql`, `db/migrations/` | [Building Integrations](./building-integrations.md#path-d-adding-a-native-ai-provider) |
| **Workflow Column Engines** | `services/workflow/processor/engines/`, `services/workflow/processor/enginefactory.go` | [Plugins, Engines & Functions](./plugins-engines-and-functions.md#adding-or-extending-a-workflow-column-engine) |
| **Formula Functions & RAG Embeddings** | `services/workflow/processor/engines/derived/formula_evaluator.go`, `services/backend/internal/formula/`, `db/seeds/0007_formula_examples.sql`, `scripts/generate_formula_embeddings.py` | [Plugins, Engines & Functions](./plugins-engines-and-functions.md#adding-a-built-in-formula-function) |
| **Built-in Custom Functions** | `services/backend/services/custom_functions.go`, `services/backend/handlers/custom_functions.go`, `services/backend/router/router.go` | [Plugins, Engines & Functions](./plugins-engines-and-functions.md#adding-a-built-in-custom-function) |
| **Inbound Webhook Presets** | `services/backend/services/webhook_presets.go`, `services/backend/services/webhook_auth.go` | [Plugins, Engines & Functions](./plugins-engines-and-functions.md#adding-inbound-webhook-vendor-presets--adapters) |
| **Atomic Redis Lua Scripts** | `pkg/lua/scripts/`, `pkg/lua/script_repository.go` | [Plugins, Engines & Functions](./plugins-engines-and-functions.md#adding-atomic-redis-lua-scripts-pkglua) |
| **Table & Waterfall Templates** | `db/migrations/`, `services/backend/data/template_validator.go` | [Authoring Templates](./authoring-templates.md) |
| **Frontend Web App (`web/`)** | `web/apps/app/`, `web/packages/*` (Next.js 16.4, React 19, TypeScript 5.8, Tailwind 4, AG Grid 34) | `web/README.md` |

---

## Local Development Setup

Choose between the **Full Docker Stack** (zero local toolchains required) or **Local Hot-Reload Dev** (fastest iteration for Go and Next.js development).

### Option 1: Full Docker Stack (`make up`)

Requires Git, Make, Docker Compose v2 and **Docker Engine / Docker Desktop** with at least **~6 GB RAM** allocated.

```bash
# 1. Generate a local .env with secure random secrets (idempotent)
./scripts/init-env.sh

# 2. Build (only when code/URLs changed) and start the full stack
make up
```

`make up` runs `scripts/up.sh`, which starts PostgreSQL 17, runs plain-SQL migrations + seeds, starts Redis 7.4, RabbitMQ 3.13, MinIO (and initializes its bucket), Backend API, Workflow Engine, and the Next.js Web App.

- **Web App:** `http://localhost:3000`
- **Backend API:** `http://localhost:8080/api/v1`
- **Workflow Engine Health:** `http://localhost:8082/health`
- **RabbitMQ Management UI:** `http://localhost:15672`
- **MinIO S3 API:** `http://localhost:9000`. Console: `http://127.0.0.1:9001` (`MINIO_CONSOLE_PORT`).

Useful lifecycle targets:

```bash
make ps               # Show container status
make logs s=backend   # Follow logs for a single service (postgres, redis, rabbitmq, minio, migrate, backend, workflow, frontend)
make rebuild          # Force rebuild all Docker images
make down             # Stop containers (preserves volumes)
make reset            # DESTRUCTIVE: stop containers and wipe all volumes
```

### Option 2: Local Hot-Reload Dev (`make dev`)

Requires **Go 1.26+**, **Node 22+**, **pnpm** (`corepack enable`), and **Docker** (for infrastructure containers).

```bash
# 1. Install Go dev tools (golangci-lint, goimports, mockgen) if not installed
make install-tools

# 2. Generate .env if you have not already
./scripts/init-env.sh

# 3. Start infra in Docker + backend, workflow, and web with hot reload locally
make dev
```

Or start infrastructure only and run individual services manually:

```bash
make infra-up         # PostgreSQL (:5432), Redis, RabbitMQ (:15672), MinIO (:9000) + migrations
make web-dev          # Next.js dev server (--turbopack) against backend on :8080
```

#### Local Service Ports Reference

| Service | `make up` (Docker) | `make dev` (Local) |
|---|---|---|
| Web App (`web/apps/app`) | `:3000` | `:3000` |
| Backend API (`services/backend`) | `:8080` (HTTP/SSE), `:5050` (gRPC) | `:8080` / `:5050` |
| Workflow Engine (`services/workflow`) | `:8082` (host) → `:8080` (container) | `:8082` |
| PostgreSQL 17 | `:5432` | `:5432` |
| RabbitMQ Management UI | `:15672` (`:5672` AMQP) | `:15672` (`:5672` AMQP) |
| MinIO (S3-compatible) | `:9000` | `:9000` |

### Self-hosted development

Keep `EDITION=oss`, `BILLING_ENABLED=false` and `NEXT_PUBLIC_TEXAU_EDITION=oss` for local development. See [self-hosted configuration](../architecture/system-architecture.md#5-self-hosted-configuration) for build and runtime settings.

---

## Database Migration Rules

TexAu V3 uses **plain SQL migrations** in `db/migrations/` and reference seeds in `db/seeds/`. **Never use GORM `AutoMigrate`** - `make check-forbidden` explicitly rejects it.

1. **Naming Convention:** `db/migrations/NNNN_short_description.sql` (zero-padded 4-digit sequence, e.g., `0032_add_linear_package.sql`).
2. **Idempotency:** Use deterministic UUIDv7 IDs and `ON CONFLICT DO NOTHING` / `ON CONFLICT ("templateKey") DO UPDATE` so migrations are safe to inspect and replay.
3. **Immutability After Release:** Never edit an already-released migration file. Always add a new numbered migration for fixes or follow-ups (for example, `0031_template_live_run_fixes.sql`).
4. **Non-Transactional Statements:** If a migration uses `CREATE INDEX CONCURRENTLY`, `ALTER TYPE ... ADD VALUE`, or other statements that cannot run inside a transaction block, add the directive on line 1:
   ```sql
   -- migrate:no-transaction
   ```
5. **Verify on a Clean Database:** Before opening a PR, run:
   ```bash
   make db-verify
   ```
   This executes `scripts/db/verify.sh`, applying every migration and seed to a throwaway PostgreSQL database and verifying schema + seed integrity.

---

## Quality Gates & PR Checklist

Run these checks locally before pushing your branch:

```bash
# Format Go code (go fmt + goimports)
make fmt

# Run golangci-lint across backend and workflow
make lint

# Reject forbidden patterns (fmt.Print, panic() in libs, AutoMigrate)
make check-forbidden

# Run Go unit tests (backend + workflow) and web typecheck + Vitest
make test

# Combined pre-commit shortcut (fmt + lint + test)
make pre-commit

# Full CI gate (fmt + lint + test + check-forbidden)
make ci-full
```

For frontend or full-stack changes, also run:

```bash
# Verify no Clerk or AG Grid Enterprise strings leaked into the OSS Next.js build
cd web && pnpm check:oss-bundle

# Run Playwright OSS end-to-end suite against a running `make up` stack
make e2e-oss

# Optional: run web Biome/Ultracite linter
make lint-web
```

### Pre-PR Checklist

- [ ] `make ci-full` passes with zero errors.
- [ ] If you added or changed SQL in `db/migrations/` or `db/seeds/`, `make db-verify` passes cleanly.
- [ ] If you modified `web/`, `cd web && pnpm check:oss-bundle` passes and OSS edition works without `NEXT_PUBLIC_AG_GRID_LICENSE` or Clerk env vars.
- [ ] No hardcoded API keys, tokens, or internal URLs; all external HTTP calls use SSRF protection (`services/workflow/utils/ssrf/ssrf.go`).
- [ ] New actions, engines, functions, or templates include unit tests.

---

## Licensing & Security Disclosure

- **License:** TexAu V3 OSS is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. Contributions must be compatible with AGPL-3.0.
- **Security Vulnerabilities:** Please do **not** open a public GitHub issue for security bugs (SSRF, auth bypass, tenant isolation, credential leakage, etc.). Follow the private disclosure instructions in `SECURITY.md` at the repository root.
