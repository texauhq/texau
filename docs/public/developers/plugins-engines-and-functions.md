# Extending Engines, Formulas, Custom Functions & Plugins

TexAu V3 separates extensibility into **five focused layers**, each with a strict boundary so new capabilities remain safe, testable, and performant across both OSS and Hosted Cloud.

> **Related Guides:** [Developer Hub](./README.md) · [Building Integrations](./building-integrations.md) · [Authoring Templates](./authoring-templates.md) · [System Architecture](../architecture/system-architecture.md)

---

## The 5 Extension Layers

| Layer | Where It Lives | Purpose |
|---|---|---|
| **1. Workflow Column Engines** | `services/workflow/processor/engines/` | Execute column node types (`static`, `datasource`, `processor`, `derived`, `out`) during DAG runs |
| **2. Built-in Formula Functions** | `services/workflow/processor/engines/derived/formula_evaluator.go` + `services/backend/internal/formula/` | Pure-Go spreadsheet expressions evaluated in `derived` columns |
| **3. Built-in Custom Functions** | `services/backend/services/custom_functions.go` + `handlers/custom_functions.go` | Zero-external-key backend HTTP utilities exposed at `/api/v1/custom-functions/*` |
| **4. Inbound Webhook Presets** | `services/backend/services/webhook_presets.go` + `webhook_auth.go` | Turnkey vendor webhook schemas, column mappings, and signature verifiers |
| **5. Atomic Redis Lua Scripts** | `pkg/lua/scripts/` + `pkg/lua/script_repository.go` | Atomic server-side Redis state transitions (rate limits, caps, credit reservations, locks) |

> **Important Note on `pkg/lua/`:** `pkg/lua/` is strictly for **Redis atomic state scripts** (e.g., `provider_rate_limit_multi.lua`, `composio_cap_check.lua`, `reserve.lua`). It is **not** a user-authored scripting runtime.

---

## Adding or Extending a Workflow Column Engine

### The `ColumnEngine` Interface

Every column engine implements `ColumnEngine` in `services/workflow/processor/engines/interface.go`:

```go
package engines

import (
    "context"

    "github.com/texauhq/texau-v3-workflows/services/workflow/entities"
    "github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type ColumnEngine interface {
    // Execute runs the column logic for a single cell
    Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error)

    // Validate checks if the column configuration is valid
    Validate(node *entities.Node) error

    // GetType returns the engine type
    GetType() string
}
```

### Engine Registration (`EngineFactory`)

Engines are wired once in `services/workflow/processor/enginefactory.go` (`NewEngineFactory` and `GetEngine(nodeType string)`):

| `nodeType` | Engine Package | Responsibility |
|---|---|---|
| `static` | `engines/static` | Static / user-entered / CSV-imported values |
| `datasource` | `engines/datasource` | Paginated or async row-generating sources (e.g., lead search) |
| `processor` | `engines/processor` | Declarative `ActionRegistry` HTTP calls, native AI columns, Composio tools/proxies (`composio_executor.go`), Google Sheets, and custom HTTP endpoints (`http_endpoint.go`) |
| `derived` | `engines/derived` | Pure-Go `FormulaEvaluator` expressions |
| `out` | `engines/output` | Outbound webhooks, CRM pushes, and export actions |

### Cross-Cutting Rules Every Engine Must Respect

When adding a new engine or extending an existing one:

1. **Run Conditions:** Conditional execution rules are evaluated via `services/workflow/processor/prerequisites/evaluate_condition.go`. Never bypass prerequisite evaluation.
2. **Waterfall Orchestration & Multi-Output Expansion:** Waterfall groups execute provider columns sequentially and short-circuit on the first non-empty match, propagating values to the parent column and any `response_data` child columns.
3. **Provider Rate Limiting:** Acquire tokens through `ratelimit.ProviderRateLimiter`, which executes `pkg/lua/scripts/provider_rate_limit_multi.lua` atomically (enforcing per-action RPS/RPM/RPH, provider-wide buckets, and `RATE_LIMIT_WORKSPACE_FAIR_SHARE_PCT=20` fair-share throttling).
4. **Two-Tier Enrichment Cache:** Use `provider_cache.EnrichmentCacheManager` (L1 Redis 1h TTL → L2 PostgreSQL 30d TTL) for public enrichment lookups. **Always bypass** the global cache for tenant-scoped OAuth, Composio, and private CRM calls.
5. **SSRF Validation:** Validate all user- or config-supplied URLs using `services/workflow/utils/ssrf/ssrf.go` before dialing.

---

## Adding a Built-in Formula Function

`derived` columns execute in a pure-Go evaluator (`services/workflow/processor/engines/derived/formula_evaluator.go`) with safety caps (`maxFormulaEvalDepth = 256`, `maxFormulaStringLen = 1 MiB`) and support for `{{column_id}}.nested.prop` JSON access.

### Existing 21 Built-in Functions

- **Logic:** `IF`, `AND`, `OR`, `NOT`, `COALESCE`
- **String:** `CONCAT` (`CONCATENATE`), `SPLIT`, `SUBSTRING`, `AFTER`, `LOWER`, `UPPER`, `CONTAINS` (`INCLUDES`), `LEN` (`LENGTH`), `TRIM`, `REPLACE`
- **Math:** `MIN`, `MAX`, `ABS`, `ROUND`, `FLOOR`, `CEIL`

### Step-by-Step: Adding a New Formula Function

1. **Implement Evaluation (Workflow Engine):**
   Add a new `case "MY_FUNC":` in the function dispatcher in `services/workflow/processor/engines/derived/formula_evaluator.go` and implement its helper method. Respect `maxFormulaStringLen` and handle `nil`/empty inputs gracefully without panicking.
2. **Add Unit Tests:**
   Add table-driven cases (normal values, empty strings, nested calls, edge cases) in `services/workflow/processor/engines/derived/formula_evaluator_test.go`.
3. **Register in Backend Validator:**
   Update the allowed function registry in `services/backend/internal/formula/` so the backend formula validator and AI Formula Generator recognize the new function name and arity.
4. **Add RAG Training Examples & Regenerate Embeddings:**
   - Add representative natural-language → formula examples to `db/seeds/0007_formula_examples.sql`.
   - Regenerate pgvector embeddings using `scripts/generate_formula_embeddings.py`.
5. **Verify:**
   ```bash
   make test-backend test-workflow db-verify
   ```

---

## Adding a Built-in Custom Function

Custom Functions are stateless, zero-external-API-key utilities hosted by `services/backend` under `/api/v1/custom-functions/*` and registered in `ActionRegistry` under `CustomFunctionsPackage`. They accept either the internal workflow shared secret (`X-TexAu-Internal-Secret`) or a user Bearer token (with a 1 MiB body cap and per-IP rate limiting when `INTERNAL_SERVICES_ENABLED=false`).

### Existing 14 Custom Functions (`services/backend/router/router.go`)

`clean-domain` · `predict-gender` · `encode-uri-components` · `count-occurrences` · `find-sitemap-urls` · `normalize-deduplicate-list` · `identify-email-type` · `extract-urls-emails` · `normalize-phone-number` · `normalize-company-name` · `remove-extra-whitespace` · `format-date-time` · `find-redirect-page` · `distribute-leads-round-robin`

### Step-by-Step: Adding a New Custom Function

1. **Define Request & Response DTOs:**
   Add request (with `binding:"required"` validation tags) and response structs in `services/backend/entities/requests/` and `services/backend/entities/responses/`.
2. **Implement Business Logic:**
   Add the method to `services/backend/services/custom_functions.go` (and declare it on the `Service` interface). If the function fetches any URL (like `find-sitemap-urls` or `find-redirect-page`), enforce SSRF protection and add tests matching `services/backend/services/custom_functions_ssrf_test.go`.
3. **Add HTTP Handler & Route:**
   - Implement the Gin handler in `services/backend/handlers/custom_functions.go` (bind JSON, call `h.service.<Func>`, return `http.StatusOK`).
   - Register `customFunctions.POST("/my-utility", handler.MyUtility)` in `services/backend/router/router.go`.
4. **Register in `ActionRegistry`:**
   Add a SQL migration in `db/migrations/` inserting an `ActionRegistry` row linked to `CustomFunctionsPackage` pointing at `POST http://backend:8080/api/v1/custom-functions/my-utility` with `"isPublic" = true` and `"isActive" = true`. Write the host literally, as the seeded custom-function actions in `db/seeds/0005_action_registry.sql` do: there is no placeholder for the backend URL.

---

## Adding Inbound Webhook Vendor Presets & Adapters

TexAu exposes built-in vendor webhook presets via `GET /api/v1/webhooks/presets` (`services/backend/services/webhook_presets.go`). There are currently **6 built-in presets**:

| Key | Vendor | Auth Type | Signature Header |
|---|---|---|---|
| `rb2b` | RB2B | `bearer` | `Authorization` |
| `typeform` | Typeform | `hmac_sha256_base64` | `Typeform-Signature` |
| `intercom` | Intercom | `hmac_sha1` | `X-Hub-Signature` |
| `beehiiv` | beehiiv | `bearer` | `Authorization` |
| `calendly` | Calendly | `hmac_calendly` | `Calendly-Webhook-Signature` |
| `browse_ai` | Browse AI | `bearer` | `Authorization` |

### Step-by-Step: Adding a New Vendor Preset

1. **Append a `WebhookPreset` in `GetWebhookPresets()` (`services/backend/services/webhook_presets.go`):**
   ```go
   {
       Key:             "acme_forms",
       Name:            "Acme Forms",
       Description:     "Ingest Acme Forms submissions in real time.",
       AuthType:        webhookAuthTypeHMAC, // hex HMAC-SHA256; or another webhookAuthType* constant in webhook_auth.go
       SignatureHeader: "X-Acme-Signature",
       DefaultColumns: []WebhookPresetColumn{
           {Name: "Email", Type: "email", PayloadPath: "data.email"},
           {Name: "Full Name", Type: "text", PayloadPath: "data.name"},
           {Name: "Submitted At", Type: "date", PayloadPath: "created_at"},
       },
       SamplePayload: map[string]interface{}{
           "created_at": "2026-04-01T15:00:00Z",
           "data": map[string]interface{}{
               "email": "alex@acme.com",
               "name":  "Alex Rivera",
           },
       },
       SetupInstructions: []string{
           "Copy your TexAu incoming webhook URL.",
           "In Acme Forms, open Webhooks and paste the URL.",
           "Paste your shared secret (minimum 16 characters) and send a test event.",
       },
   }
   ```
2. **Add Signature Verification (if the vendor uses a custom HMAC scheme):**
   Update `services/backend/services/webhook_auth.go` using constant-time comparison (`hmac.Equal`) and add unit tests covering valid signatures, tampered payloads, missing headers, and replay windows.

---

## Adding Atomic Redis Lua Scripts (`pkg/lua/`)

All Redis Lua scripts live in `pkg/lua/scripts/*.lua` and are embedded into the Go binaries at compile time via `//go:embed scripts/*.lua` in `pkg/lua/script_repository.go`.

### How `ScriptRepository` Works

- **Content-Hashed `EVALSHA` Caching:** Caches the loaded SHA per script filename and deduplicates concurrent loads with an inflight `sync.WaitGroup`.
- **Automatic `NOSCRIPT` Recovery:** `EvalWithAutoReload(ctx, filename, keys, args)` transparently reloads the script if Redis restarts or flushes its script cache.

### Step-by-Step: Adding a New Lua Script

1. **Write the Script:** Create `pkg/lua/scripts/my_atomic_op.lua`. Use only `KEYS[i]` for Redis keys (cluster-safe) and `ARGV[i]` for arguments, and always set a bounded `EXPIRE` / `PEXPIRE` on created keys.
2. **Export a Filename Constant:** Add `ScriptMyAtomicOp = "my_atomic_op.lua"` in `pkg/lua/script_repository.go`.
3. **Call via `EvalWithAutoReload`:**
   ```go
   res, err := scriptRepo.EvalWithAutoReload(
       ctx,
       pkglua.ScriptMyAtomicOp,
       []string{redisKey},
       []interface{}{limit, ttlSeconds},
   )
   ```
4. **Unit-Test Atomic Invariants:** Follow `pkg/lua/composio_cap_test.go` and `pkg/lua/provider_rate_limit_test.go` to test boundary conditions, TTLs, and concurrent callers (`go test -race ./pkg/lua/...`).
