# Building Integrations (Native HTTP, OAuth2, Composio & AI Providers)

TexAu V3 supports **four distinct integration paths**, allowing you to add most REST APIs with zero Go code (pure SQL migrations) while still supporting complex OAuth2 flows, CRM two-way sync, Composio toolkits, and native LLM providers.

> **Related Guides:** [Developer Hub](./README.md) · [Plugins, Engines & Functions](./plugins-engines-and-functions.md) · [Authoring Templates](./authoring-templates.md) · [System Architecture](../architecture/system-architecture.md)

---

## Choosing the Right Integration Path

| Path | When to Use | Code Required | Reference Example |
|---|---|---|---|
| **[Path A: Native HTTP/REST](#path-a-adding-a-native-httprest-integration-sql-first)** | Any REST API using API keys, Bearer tokens, or Basic Auth | SQL migration only (`db/migrations/`) | `0019_ws2_native_attio_gong_slack.sql` (Attio, Gong) |
| **[Path B: Direct OAuth2 & CRM Sync](#path-b-adding-a-direct-oauth2-integration--two-way-crm-sync)** | Direct OAuth2 apps (Slack, HubSpot, GoHighLevel, Zoho) or bidirectional CRM sync | SQL migration + optional Go OAuth/sync hook + `crmCapability.ts` | `0019` (Slack), `services/backend/services/crm_sync_service.go` (HubSpot) |
| **[Path C: Composio OAuth/Tool](#path-c-adding-a-composio-oauthtool-integration)** | SaaS apps with managed OAuth/tools via Composio (Salesforce, Google Docs) | SQL migration only (uses `ComposioExecutor`) | `0022_ws1_composio_salesforce_google_docs.sql` |
| **[Path D: Native AI Provider](#path-d-adding-a-native-ai-provider)** | New LLM/AI inference provider for AI columns & formula generation | Go `ai.Provider` impl in the backend and in the workflow service + SQL seed/migration | `services/backend/ai/provider.go`, `services/workflow/processor/engines/processor/ai/provider.go`, `0016_openrouter_provider.sql` |

---

## Catalog Data Model (`ActionPackage` & `ActionRegistry`)

Every integration in TexAu V3 is modeled by two PostgreSQL tables:

1. **`public."ActionPackage"`** - Represents the vendor/app (e.g., `attio-package`, `slack-package`, `salesforce-package`).
   - `packageKey`: Unique stable slug.
   - `authConfig` (JSONB): Credential fields shown in the Integrations UI (`type`, `fields`, and optional `oauth2` or `composio` config).
   - `testConfig` (JSONB): Endpoint used by `POST /api/v1/integrations/test` to verify credentials before saving.
   - `isTexauProvided`: `true` for TexAu Managed Credit providers; `false` for BYOK / user-connected integrations.
   - `isActive` / `isSystemPackage`: Must be `true` for built-in integrations.

2. **`public."ActionRegistry"`** - Represents an individual runnable action belonging to a package (`"packageId"` FK).
   - `actionKey` / `actionName` / `displayName`: Unique key and UI label.
   - `actionConfig` (JSONB): Execution spec - URL, HTTP method, headers, body, query, `retryConfig`, `rateLimitConfig`, or Composio `executionMode`/`toolSlug`/`proxy`.
   - `inputParameterSchema` (JSONB array): Typed inputs with `name`, `type`, `optional`, `input_type` (`direct` | `column`), `dataSemanticType`, and optional `transform` chains.
   - `outputParameterSchema` (JSONB array): JSONPath (`outputPath`, e.g., `$.data.id.record_id`) extractors mapped to typed outputs.
   - `pricingConfig` (JSONB): Credit pricing (`{"credits": {"basic": 0, "success_only": false}}`) and daily/minute rate limits.
   - `isAsync` & `pollingConfig` (JSONB): Optional async job polling spec.
   - `isPublic` & `isActive`: **Both must be `true`** so the action appears in `GET /api/v1/actions` and passes `services/backend/data/template_validator.go`.

---

## Path A: Adding a Native HTTP/REST Integration (SQL-First)

Most REST APIs require **only a single SQL migration** in `db/migrations/NNNN_<vendor>_package.sql`. The workflow `processor` engine reads `ActionRegistry` directly at runtime.

### Step 1: Insert the `ActionPackage`

Modeled on Attio, Gong, and Slack in `db/migrations/0019_ws2_native_attio_gong_slack.sql`:

```sql
-- db/migrations/0032_add_example_crm_package.sql
-- Idempotent: deterministic UUIDv7 IDs with ON CONFLICT DO NOTHING.

INSERT INTO public."ActionPackage" (
  id,
  "packageKey",
  "displayName",
  description,
  "isTexauProvided",
  "iconUrl",
  categories,
  "testConfig",
  "authConfig",
  "isActive",
  "isSystemPackage",
  "createdAt",
  "updatedAt"
) VALUES (
  '019e0032-0000-7000-8000-000000000001',
  'example-crm-package',
  'Example CRM',
  'Create, look up, and update contacts and deals via the Example CRM v2 REST API.',
  false,
  NULL,
  '{crm,integration}',
  '{
    "method": "GET",
    "endpoint": "https://api.examplecrm.com/v2/self",
    "headers": {
      "Authorization": "Bearer {api_key}",
      "Accept": "application/json"
    }
  }'::jsonb,
  '{
    "type": "bearer_token",
    "fields": [
      {
        "name": "Authorization",
        "type": "password",
        "label": "Access Token",
        "required": true,
        "placement": "header",
        "description": "Create an API token in Workspace Settings → Developers.",
        "placeholder": "Enter your Example CRM access token"
      }
    ]
  }'::jsonb,
  true,
  true,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
) ON CONFLICT DO NOTHING;
```

#### Auth Patterns & Connection Testing

| Pattern | `authConfig.type` | `testConfig` Header / Note |
|---|---|---|
| **Bearer Token** | `"bearer_token"` | `"Authorization": "Bearer {api_key}"` |
| **API Key Header** | `"api_key"` | `"X-Api-Key": "{api_key}"` or `"Authorization": "Bearer {api_key}"` |
| **HTTP Basic Auth (Pre-encoded)** | `"api_key"` | Like Gong (`gong-package`) and Lemlist: `storedAPIKey`/`checkedAPIKey` in `services/backend/services/integration_service.go` pre-encodes credentials as `"Basic " + base64(user:pass)` before storage, so `testConfig` and `actionConfig` use `"Authorization": "{api_key}"` (no extra `Basic ` prefix). |
| **HTTP 200 Envelope Errors** | Any | For APIs like Slack that return HTTP 200 with `{"ok": false}`, set `"successPath": "ok"` in `testConfig` so `/api/v1/integrations/test` checks the boolean JSON field. |

### Step 2: Insert `ActionRegistry` Entries

```sql
INSERT INTO public."ActionRegistry" (
  id,
  "actionKey",
  "actionName",
  "displayName",
  description,
  "ragDescription",
  type,
  "dataSemanticType",
  "packageId",
  "organizationId",
  "actionConfig",
  version,
  "iconUrl",
  "documentationUrl",
  categories,
  "inputParameterSchema",
  "outputParameterSchema",
  "pricingConfig",
  "actionLabels",
  "outputsMultipleResults",
  "isAsync",
  "pollingConfig",
  "isPublic",
  "isActive",
  "maxLatencyMs",
  "usageCount",
  "createdAt",
  "updatedAt"
) VALUES (
  '019e0032-0001-7000-8000-000000000001',
  'example-crm-upsert-contact',
  'example-crm-upsert-contact',
  'Upsert Contact (Example CRM)',
  'Create or update a contact record matched by email address.',
  'Upserts a contact in Example CRM via PUT /v2/contacts using email as the deduplication key and returns record_id and web_url.',
  'api',
  '{id,url,jsonData}',
  '019e0032-0000-7000-8000-000000000001',
  NULL,
  '{
    "url": "https://api.examplecrm.com/v2/contacts?match={{match_field}}",
    "method": "PUT",
    "headers": {
      "Accept": "application/json",
      "Content-Type": "application/json",
      "Authorization": "Bearer {{api_key}}"
    },
    "body": {
      "email": "{{email}}",
      "full_name": "{{full_name}}"
    },
    "query": {},
    "retryConfig": {
      "maxRetries": 3,
      "retryDelay": 1000,
      "retryBackoff": "exponential",
      "maxRetryDelay": 10000,
      "backoffMultiplier": 2,
      "retryOnNetworkError": true,
      "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"],
      "retryableStatusCodes": [429, 500, 502, 503, 504]
    },
    "rateLimitConfig": {
      "requestsPerSecond": 10,
      "requestsPerMinute": 600,
      "requestsPerHour": 10000,
      "rateLimitWaitTime": 1000
    }
  }'::jsonb,
  1,
  NULL,
  'https://developers.examplecrm.com/reference/upsert-contact',
  '{crm}',
  '[
    {
      "name": "match_field",
      "type": "string",
      "optional": false,
      "input_type": "direct",
      "description": "Unique field to match on (e.g. email).",
      "displayName": "Match Field",
      "dataSemanticType": "text"
    },
    {
      "name": "email",
      "type": "string",
      "optional": false,
      "input_type": "column",
      "description": "Contact work email.",
      "displayName": "Email",
      "dataSemanticType": "email"
    },
    {
      "name": "full_name",
      "type": "string",
      "optional": true,
      "input_type": "column",
      "description": "Contact full name.",
      "displayName": "Full Name",
      "dataSemanticType": "fullName"
    }
  ]'::jsonb,
  '[
    {
      "name": "record_id",
      "type": "string",
      "optional": false,
      "outputPath": "$.data.id",
      "displayName": "Record ID",
      "dataSemanticType": "id"
    },
    {
      "name": "web_url",
      "type": "string",
      "optional": true,
      "outputPath": "$.data.web_url",
      "displayName": "Web URL",
      "dataSemanticType": "url"
    }
  ]'::jsonb,
  '{"credits": {"basic": 0, "success_only": false}, "rate_limit_per_day": 10000, "rate_limit_per_minute": 600}'::jsonb,
  '{"tags": ["Example CRM", "CRM", "Upsert"], "type": "CRM", "isNew": true, "direction": "outgoing", "requiresApiKey": true}'::jsonb,
  false,
  false,
  NULL,
  true,
  true,
  2000,
  0,
  CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP
) ON CONFLICT DO NOTHING;
```

### Templates, Input `transform` Chains & Async Polling

- **Parameter Templates:** Use `{{param}}` inside `url`, `headers`, `body`, and `query`. Credentials are injected via `{{api_key}}` (or `{api_key}` in `testConfig`).
- **Input `transform` Chains (`services/workflow/utils/transform_utils.go`):** Normalize messy user inputs before the HTTP call by adding a `transform` array to an `inputParameterSchema` entry. Supported operators include `REPLACE('old','new')`, `REPLACE_ALL('old','new')`, and `CONCATLEFT('prefix')`:
  ```json
  {
    "name": "website_url",
    "type": "string",
    "optional": false,
    "input_type": "column",
    "transform": [
      { "function": "REPLACE_ALL('https://','')" },
      { "function": "REPLACE_ALL('http://','')" },
      { "function": "CONCATLEFT('https://')" }
    ]
  }
  ```
- **Async Polling (`isAsync = true` + `pollingConfig`):** For APIs that enqueue a job and require polling (`services/workflow/entities/polling.go` & `services/workflow/processor/engines/polling.go`):
  ```json
  {
    "enabled": true,
    "idPath": "$.job_id",
    "pollingUrl": "https://api.vendor.com/v1/jobs/{{id}}",
    "pollingMethod": "GET",
    "pollingInterval": 2000,
    "maxPollingAttempts": 30,
    "timeoutMs": 60000,
    "successCondition": { "statusPath": "$.status", "successValue": "completed" },
    "failureCondition": { "statusPath": "$.status", "failureValues": ["failed", "error"] },
    "dataPath": "$.result"
  }
  ```

### Admin AI Action Generator API

Platform admins can draft, validate, and test `ActionRegistry` JSON specs using the built-in generator endpoints (`services/backend/router/router.go`):

- `POST /api/v1/admin/action-generator/generate` - Generate an `ActionRegistry` JSON draft from API docs or a prompt.
- `POST /api/v1/admin/action-generator/edit` - Refine an existing action JSON.
- `POST /api/v1/admin/action-generator/validate` - Validate schemas, templates, and JSONPath expressions.
- `POST /api/v1/admin/action-generator/execute-curl` / `POST /api/v1/admin/action-generator/test` - Test live HTTP calls safely.
- `POST /api/v1/admin/action-generator/save` / `POST /api/v1/admin/action-generator/batch` - Persist validated actions.

---

## Path B: Adding a Direct OAuth2 Integration & Two-Way CRM Sync

### OAuth2 Callback & State Contract

1. **Declare `oauth2` inside `ActionPackage.authConfig`** (see `slack-package` in `db/migrations/0019_ws2_native_attio_gong_slack.sql`):
   ```json
   {
     "type": "bearer_token",
     "fields": [...],
     "oauth2": {
       "client": {
         "idEnv": "SLACK_CLIENT_ID",
         "secretEnv": "SLACK_CLIENT_SECRET"
       },
       "endpoints": {
         "auth": "https://slack.com/oauth/v2/authorize",
         "token": "https://slack.com/api/oauth.v2.access",
         "revoke": "https://slack.com/api/auth.revoke"
       },
       "scopes": ["chat:write", "channels:read", "groups:read", "users:read", "users:read.email"]
     }
   }
   ```
2. **Callback URI Contract:** Register `${BACKEND_URL}/api/v1/integrations/callback/<packageKey>` with the OAuth provider (handled by `GET /api/v1/integrations/callback/:provider` in `services/backend/router/router.go`).
3. **CSRF Protection & Redirect:** The OAuth initiation flow sets a `SameSite=Lax` state cookie, verifies `state` on callback, stores encrypted access/refresh tokens in the workspace's credential store, and redirects the browser to `${FRONTEND_URL}/oauth-status`.
4. **Frontend Capability Mapping:** If the OAuth2 CRM requires operator-supplied client credentials on self-hosted OSS, map its `packageKey` in `web/apps/app/lib/crmCapability.ts` (`CRM_BY_PACKAGE_KEY`) and expose its availability boolean in `GET /api/v1/config` (`services/backend/handlers/config.go`).

### Two-Way CRM Sync Architecture (HubSpot Reference)

For CRMs that support bidirectional table sync (`services/backend/services/crm_sync_service.go`):
- **Schema:** `crm_sync_configs` stores table-to-CRM object mappings (`contacts`, `companies`, `deals`), direction (`outbound`, `inbound`, `bidirectional`), and conflict resolution policy (`last_write_wins`, `crm_wins`, `texau_wins`). `crm_sync_record_map` tracks external CRM record IDs against TexAu row IDs.
- **Outbound Trigger:** Edits to `CellData` trigger sync jobs that push changed mapped fields.
- **Inbound Trigger:** Vendor webhooks (e.g., `POST /webhooks/hubspot`) verify HMAC signatures before reconciling inbound changes against the conflict policy.

---

## Path C: Adding a Composio OAuth/Tool Integration

Composio lets you connect SaaS apps (like **Salesforce** and **Google Docs**) without maintaining custom OAuth refresh logic. Modeled on `db/migrations/0022_ws1_composio_salesforce_google_docs.sql`:

### Step 1: Define the Composio `ActionPackage`

```sql
INSERT INTO public."ActionPackage" (
  id, "packageKey", "displayName", description, "isTexauProvided",
  categories, "testConfig", "authConfig", "isActive", "isSystemPackage", "createdAt", "updatedAt"
) VALUES (
  '019e0022-0000-7000-8000-000000000001',
  'salesforce-package',
  'Salesforce',
  'Connect to Salesforce via Composio to run SOQL queries and manage records.',
  false,
  '{crm,integration}',
  '{"type": "composio", "toolkit": "salesforce"}'::jsonb,
  '{"type": "composio", "toolkit": "salesforce", "authConfigIdEnv": "COMPOSIO_SALESFORCE_AUTH_CONFIG_ID"}'::jsonb,
  true, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
) ON CONFLICT DO NOTHING;
```

### Step 2: Choose `composio_tool` vs. `composio_proxy`

`services/workflow/processor/engines/processor/composio_executor.go` supports two execution modes in `ActionRegistry.actionConfig`:

1. **`composio_tool` (Preferred when Composio exposes a typed tool slug):**
   ```json
   {
     "provider": "composio",
     "executionMode": "composio_tool",
     "toolkit": "salesforce",
     "toolSlug": "SALESFORCE_RUN_SOQL_QUERY",
     "arguments": {
       "query": "{{query}}"
     },
     "retryConfig": { "maxRetries": 3, "retryDelay": 1000, "retryBackoff": "exponential", "maxRetryDelay": 10000, "backoffMultiplier": 2, "retryOnNetworkError": true, "retryableStatusCodes": [429, 500, 502, 503, 504] },
     "rateLimitConfig": { "requestsPerSecond": 10, "requestsPerMinute": 600, "requestsPerHour": 10000, "rateLimitWaitTime": 1000 }
   }
   ```

2. **`composio_proxy` (For vendor REST endpoints without a dedicated tool slug, e.g., Salesforce Composite SObject Batch):**
   ```json
   {
     "provider": "composio",
     "executionMode": "composio_proxy",
     "toolkit": "salesforce",
     "proxy": {
       "endpoint": "/services/data/v60.0/composite/sobjects/{{sobject_type}}/{{external_id_field}}",
       "method": "PATCH",
       "headers": { "Accept": "application/json", "Content-Type": "application/json" },
       "body": { "allOrNone": "{{all_or_none}}", "records": "{{records}}" }
     },
     "batch_config": { "enabled": true, "max_batch_size": 100 }
   }
   ```

### Composio Security, Edition & Quota Guarantees

- **`COMPOSIO_MANAGED_AUTH_ALLOWED`:** Defaults to `true` on OSS (`EDITION=oss`) so self-hosters can fall back to Composio-managed OAuth apps when `authConfigIdEnv` is unset; defaults to `false` on Hosted Cloud (fails closed if custom auth config is missing).
- **Strict Tenant Scoping & Cache Bypass:** Every Composio call is scoped to the workspace's connected account and **always bypasses the global L1/L2 enrichment cache** so private CRM/document data can never leak across tenants.
- **Monthly Fair-Use Cap:** `COMPOSIO_MONTHLY_WORKSPACE_CAP` (default `0` = unlimited) is enforced atomically in Redis via `pkg/lua/scripts/composio_cap_check.lua` (35-day key TTL). Exceeding the cap fails only the affected cells with `ComposioCapExceededError`.

---

## Path D: Adding a Native AI Provider

Native AI providers power AI Columns and the AI Formula Generator.

### Step 1: Implement `services/backend/ai.Provider`

Implement the 3-method interface in `services/backend/ai/provider.go`:

```go
type Provider interface {
    Call(ctx context.Context, request *ProviderRequest) (*ProviderResponse, error)
    ValidateConfig(config *ModelConfig) error
    GetProviderName() string
}
```

Create `services/backend/ai/<provider>_provider.go`, handle `SystemPrompt`, `UserPrompt`, `Temperature`, `MaxOutputTokens`, `OutputType`, `APIKey`, `ModelKey`, and return populated `TokensUsed`, `InputTokens`, `OutputTokens`, and `Content`.

### Step 2: Register in `NewProviderFactory()`

Register your constructor inside `NewProviderFactory()` in `services/backend/ai/provider.go`:

```go
func NewProviderFactory() ProviderFactory {
    factory := &providerFactory{
        providers: make(map[string]Provider),
    }

    factory.providers["openai"] = NewOpenAIProvider()
    factory.providers["anthropic"] = NewAnthropicProvider()
    factory.providers["gemini"] = NewGeminiProvider()
    factory.providers["perplexity"] = NewPerplexityProvider()
    factory.providers["openrouter"] = NewOpenRouterProvider()
    factory.providers["myprovider"] = NewMyProvider() // <-- register here

    return factory
}
```

**Do the same in the workflow service.** AI Columns run in `services/workflow`, which has its own copy of the `Provider` interface and its own `NewProviderFactory()` in `services/workflow/processor/engines/processor/ai/provider.go`. The two services do not import each other, so implement the provider there too (next to `openrouter.go`) and register it under the same name. A provider registered only in the backend works for the AI Formula Generator and the backend's AI test call, but every AI Column run fails with `unsupported AI provider: myprovider`.

### Step 3: Seed the `ActionPackage` and `AIModel` Rows

Follow `db/migrations/0016_openrouter_provider.sql` (and `db/seeds/0003_ai_models.sql`):
1. Insert a BYOK `ActionPackage` with `categories = '{ai}'`, `testConfig`, and `authConfig`. Use the provider name as its `packageKey` (as `openrouter` does): the workflow engine finds the workspace's key by matching `packageKey` to the model's `provider`.
2. Insert active `public."AIModel"` rows with `provider = 'myprovider'`, `modelKey`, `maxTokens`, `maxInputCharacter`, `maxOutputTokens`, and `"isActive" = true`.

---

## Security & Testing Checklist

Before opening a PR for any new integration:

- [ ] **SSRF Protection:** All outbound URLs are validated through `services/workflow/utils/ssrf/ssrf.go` (blocks loopback, RFC1918 private IPs, link-local/cloud metadata `169.254.169.254`). Never bypass the shared SSRF-safe HTTP client.
- [ ] **Credential Isolation:** Secrets are stored via `pkg/clients/aws/secretsmanager` (AWS Secrets Manager on Cloud, AES-256-GCM encrypted `public."CredentialSecret"` in PostgreSQL on OSS via `CREDENTIAL_STORE=db`). Never log `api_key`, `Authorization`, or refresh tokens.
- [ ] **Clean Migration Check:** Run `make db-verify` to confirm your SQL migration applies cleanly and idempotently on a fresh PostgreSQL 17 database.
- [ ] **CI Gate:** Run `make ci-full`.
