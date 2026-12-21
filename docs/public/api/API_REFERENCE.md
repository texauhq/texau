# TexAu V3 API Reference

Complete API documentation for TexAu V3 endpoints (backend, workflow, gRPC, SSE, and RabbitMQ). There is no webhook service.

## Table of Contents

1. [Backend API (Port 8080)](#backend-api-port-8080)
   - [Personal access tokens](#personal-access-tokens)
2. [Provider webhooks](#provider-webhooks)
3. [Workflow API (Port 8080)](#workflow-api-port-8080)
4. [gRPC Services](#grpc-services)
5. [Server-Sent Events (SSE)](#server-sent-events-sse)
6. [RabbitMQ Events & Queues](#rabbitmq-events--queues)
7. [Error Responses](#error-responses)
8. [Authentication](#authentication)

---

## Backend API (Port 8080)

The main REST API served by the backend service. Gin framework with full CORS support.

### API Base URL

```
http://localhost:8080/api/v1
```

### Authentication

The open-source edition uses local sign-in (`AUTH_PROVIDER=local`, the default). The hosted edition uses Clerk. Most endpoints need:

```
Authorization: Bearer <token>
```

Get a token from `POST /api/v1/auth/signup` or `POST /api/v1/auth/login`. See [Authentication](#authentication-1) below.

### Route Overview

This list follows `services/backend/router/router.go`. Every path starts with `/api/v1`. Routes marked "Cloud only" are not registered in the open-source edition.

```
GET  /                                  Health check
GET  /config                            Public edition and capability flags

Auth (AUTH_PROVIDER=local)
POST /auth/signup | /auth/login | /auth/logout | /auth/change-password
POST /auth/forgot | /auth/reset | /auth/verify | /auth/verify/resend
Auth (AUTH_PROVIDER=clerk, Cloud only)
POST /auth/clerk | /auth/clerk/webhook
POST /feature-flag/webhook
POST /providers/webhooks/:correlationId

Users, invites, onboarding
GET|PUT /users/me          GET /users/invites
GET /invites/:token (public)   POST /invites/undo
GET /onboarding/questionnaire  POST /onboarding/questionnaire/:questionId  POST /onboarding/memory

Actions, packages, templates
GET /actions  GET /actions/:id  POST /actions/:id/recommend-columns
GET /actions/:id/input-parameters/:paramName/choices
GET /packages     PUT /favorites     GET /ai-models
POST|GET /templates   GET /templates/:id  GET /templates/:id/preview
POST /templates/:id/clone   POST /templates/refresh-preview   DELETE /templates/:id
GET /waterfall-templates   GET /waterfall-templates/:id
POST /custom-functions/<name>   (14 helper functions, for example clean-domain, predict-gender, normalize-phone-number)
POST /formulas/generate | /formulas/validate

Tables
POST /tables   GET|PATCH /tables/:tableId   GET /tables/:tableId/data | /status
POST /tables/:tableId/duplicate   PATCH .../cell   PATCH .../cells/bulk
POST .../rows   GET .../rows/:rowId/history
POST .../run   POST .../run-estimate   GET .../jobs/active   POST .../cancel-jobs
GET .../column-stats   GET .../subscribe (SSE)
POST|PATCH .../columns   PATCH .../columns/:columnId   GET .../columns/:columnId/config
POST .../formula/validate   POST .../save-as-template   POST /tables/copy-columns-from
GET|POST .../views   PUT|DELETE .../views/:viewId
POST .../waterfall-groups   GET|PATCH|DELETE .../waterfall-groups/:groupId
POST .../export     GET /exports/:exportId

Workbooks
POST|GET /workbooks   GET|PATCH /workbooks/:id   DELETE /workbooks
PATCH /workbooks/:id/tables/reorder   GET /workbooks/:id/graph

Organizations and workspaces
GET|PATCH /organizations/:id
POST|GET /workspaces   GET /workspaces/slug-check   GET /workspaces/milestone-progress
GET|PUT|DELETE /workspaces/:workspaceId
GET|POST /workspaces/:workspaceId/invites   POST .../invites/:inviteId/accept|decline|cancel|link
GET /workspaces/:workspaceId/members   PATCH|DELETE .../members/:memberId
GET /workspaces/:workspaceId/tables   DELETE .../tables/:tableId   PUT .../tables/restore/:tableId
GET|POST|PUT|DELETE /workspaces/:workspaceId/tables/:tableId/sync   POST .../sync/run
POST /workspaces/:workspaceId/imports/upload | /imports/create
GET /workspaces/:workspaceId/audit-logs | /runs | /trash | /actions/fill-rates
POST /workspaces/test-ai   (workspace in the X-Workspace-Id header)

Webhooks, schedules, integrations, prompts (all under /workspaces/:workspaceId)
GET|POST /webhooks   GET|PUT|DELETE /webhooks/:id   GET /webhooks/:id/events
POST /webhooks/:id/events/:eventId/replay   GET /webhooks/presets
GET|POST /schedules  GET|PUT|DELETE /schedules/:id   GET /schedules/:id/history
GET /integrations/connections | /integrations/providers
POST /integrations/oauth/initiate | /integrations/connect/api-key
PUT /integrations/connections/:connectionId/api-key   DELETE /integrations/connections/:id
POST /integrations/connections/:id/refresh | /integrations/connections/:id/test
GET|POST /prompts   GET|PUT|DELETE /prompts/:id   POST /prompts/generate

Integrations outside the workspace path
GET /integrations/providers/:packageId/actions   POST /integrations/test
GET /integrations/keys/:id/dependents   POST /integrations/oauth/start
GET /integrations/callback/:provider   GET /integrations/composio/callback

Notifications
GET /notifications   GET /notifications/unread-count   GET /notifications/subscribe (SSE)
POST /notifications/mark-read | /mark-all-read | /undo-read

Self-hosted plan status (workspace membership required)
GET /billing/subscriptions/status/:workspaceId

Admin (admin role required)
GET|PATCH /admin/templates   GET /admin/templates/:id
GET|PATCH /admin/actions   GET /admin/actions/:id   GET /admin/actions/:id/clone
GET|POST|PATCH /admin/packages   POST /admin/packages/generate | /admin/packages/:id/ai-edit
GET /admin/users   GET /admin/users/list   DELETE /admin/users
POST /admin/users/:userId/reset-password   PATCH /admin/users/:userId/email
GET /admin/workspaces   GET|DELETE /admin/workspaces/:workspaceID   PATCH /admin/workspaces/:workspaceId/scheduling-config
GET /admin/audit-logs | /admin/update-status
POST /admin/action-generator/generate | edit | save | validate | batch | execute-curl | test

Outside /api/v1
POST /webhooks/:endpoint_id    Incoming webhooks (public)
POST /webhooks/hubspot         HubSpot webhooks
```

Incoming webhook senders (`POST /webhooks/:endpoint_id`):

- Custom `hmac` auth: the signature is the hex SHA-256 HMAC of the raw body. To prevent replays, also send `X-Webhook-Timestamp` (unix seconds) and sign `<timestamp>.<body>` instead; the timestamp must be within 5 minutes of server time. A body-only signature is still accepted unless the webhook's auth has `require_timestamp: true`, which refuses it with 401. Calendly-style signed timestamps are always single-use.
- A signed timestamped delivery is accepted once per signature inside the window. A repeat returns the duplicate status whatever `Idempotency-Key` it carries. `Idempotency-Key` alone is unauthenticated and only dedupes honest retries.
- The workspace must be writable and its plan must include webhooks and have event quota left. Otherwise the call fails with 403 (read-only workspace) or 402 (plan or quota) and nothing is stored.
- HubSpot (`POST /webhooks/hubspot`): the signed URL is built from `BACKEND_URL`, not from `X-Forwarded-*` headers, so `BACKEND_URL` must equal the public URL HubSpot calls. Each HubSpot `eventId` is processed once.
- GrowthBook (`POST /feature-flag/webhook`): authenticated by the `X-GrowthBook-Signature` header (hex HMAC-SHA256 of the raw body) using `GROWTHBOOK_WEBHOOK_SECRET`. The SDK client key no longer authenticates; the route answers 503 until the secret is set.

Some path shapes above are shortened with `...` or `|`. Read `services/backend/router/router.go` for the exact method and path of each route. Incoming webhook routes need the webhooks entitlement.

---

### Core Endpoints

#### Health Check

```
GET /api/v1/
Authorization: none
```

**Response** (200):
```json
{
  "status": "ok",
  "services": {
    "database": "healthy"
  }
}
```

The status is `degraded` and the HTTP code is 503 when the database check fails.

---

#### Sign up and log in (local auth)

```
POST /api/v1/auth/signup
POST /api/v1/auth/login
Content-Type: application/json
Authorization: none
```

`signup` takes the email, password (at least 8 characters) and name. `login` takes the email and password. Both return a session token. The first user to sign up is admin. Clerk routes (`POST /api/v1/auth/clerk`) exist only when `AUTH_PROVIDER=clerk`. See [Self-hosting](../self-hosting.md#sign-in).

---

#### Get Current User

```
GET /api/v1/users/me
Authorization: Bearer <token>
```

**Response** (200):
```json
{
  "id": "user_123",
  "email": "user@example.com",
  "firstName": "John",
  "lastName": "Doe",
  "isAdmin": false,
  "onboardingCompleted": true,
  "avatarUrl": "https://example.com/avatar.jpg",
  "createdAt": "2024-01-01T00:00:00Z"
}
```

---

#### Create Table

```
POST /api/v1/tables
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: workspace_123
```

**Request Body**:
```json
{
  "name": "Lead Enrichment",
  "description": "CRM data enrichment workflow",
  "columns": [
    {
      "name": "Email",
      "type": "static",
      "semanticType": "email",
      "position": 0
    },
    {
      "name": "Company",
      "type": "processor",
      "position": 1,
      "processorId": "action_456"
    }
  ]
}
```

**Response** (201):
```json
{
  "id": "table_789",
  "workspaceId": "workspace_123",
  "name": "Lead Enrichment",
  "description": "CRM data enrichment workflow",
  "totalRows": 0,
  "totalColumns": 2,
  "createdAt": "2024-02-20T10:30:00Z"
}
```

---

#### Get Table Data

```
GET /api/v1/tables/:tableId/data
Authorization: Bearer <token>
X-Workspace-Id: workspace_123
```

**Query Parameters**:
- `limit`: Number of rows (default: 100, max: 1000)
- `offset`: Row offset (default: 0)
- `sortBy`: Column ID to sort by
- `order`: asc|desc (default: asc)

Each row object in the response carries `rowVersion` (integer, the row's current version).
Clients seed their per-cell version map from it, so a late `cell_updated` event with a lower
version is ignored after a refetch.

**Response** (200):
```json
{
  "id": "table_789",
  "name": "Lead Enrichment",
  "columns": [
    {
      "id": "col_1",
      "name": "Email",
      "type": "static",
      "semanticType": "email",
      "position": 0
    },
    {
      "id": "col_2",
      "name": "Company",
      "type": "processor",
      "position": 1
    }
  ],
  "rows": [
    {
      "id": "row_1",
      "cells": [
        {
          "columnId": "col_1",
          "value": "john@example.com",
          "status": "completed",
          "displayValue": "john@example.com"
        },
        {
          "columnId": "col_2",
          "value": "Acme Corp",
          "status": "completed",
          "displayValue": "Acme Corp"
        }
      ]
    }
  ],
  "totalRows": 42,
  "totalColumns": 2,
  "pagination": {
    "limit": 100,
    "offset": 0,
    "hasMore": false
  }
}
```

---

#### Add Rows to Table

```
POST /api/v1/tables/:tableId/rows
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: workspace_123
```

**Request Body**:
```json
{
  "rows": [
    {
      "cells": {
        "col_1": "john@example.com",
        "col_2": ""
      }
    },
    {
      "cells": {
        "col_1": "jane@example.com",
        "col_2": ""
      }
    }
  ]
}
```

**Response** (201):
```json
{
  "tableId": "table_789",
  "rowsAdded": 2,
  "newRowIds": ["row_1", "row_2"],
  "totalRows": 44
}
```

---

#### Update Cell

```
PATCH /api/v1/tables/:tableId/cell
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: workspace_123
```

**Request Body**:
```json
{
  "rowId": "row_1",
  "columnId": "col_1",
  "value": "john@example.com"
}
```

**Response** (200):
```json
{
  "cellId": "cell_123",
  "rowId": "row_1",
  "columnId": "col_1",
  "value": "john@example.com",
  "displayValue": "john@example.com",
  "status": "completed",
  "dataType": "text"
}
```

The cell responses also carry the row version the write produced: `data.rowVersion` for this
endpoint and `rowVersions` (a map of row id to version) for `PATCH /api/v1/tables/:tableId/cells/bulk`.
Every cell write, from a user, an agent, a webhook or a workflow run, increments the row's version.
Nothing is rejected because of a version: the last write to a cell wins, and the version only orders
events for clients.

---

#### Row History

```
GET /api/v1/tables/:tableId/rows/:rowId/history?page=1&limit=50
Authorization: Bearer <token>
X-Workspace-Id: workspace_123
```

Who changed which cell of one row, newest first. Needs at least the viewer role. `limit` defaults to
50 and is capped at 100. Edits made by users, agents and incoming webhooks are recorded; workflow
engine writes are not. Entries are deleted after `CELL_HISTORY_RETENTION_DAYS` (default 90, `0` keeps
everything). A row that is not in a table of the workspace returns 404.

**Response** (200):
```json
{
  "items": [
    {
      "id": "0192f0c8-5d1e-7c3a-9a55-3f6f6f2b8c11",
      "columnId": "col_1",
      "rowVersion": 7,
      "oldValue": "before",
      "newValue": "after",
      "actor": { "type": "agent", "id": "grant_1", "label": "Claude" },
      "source": "api",
      "createdAt": "2026-12-01T10:00:00Z"
    }
  ],
  "page": 1,
  "limit": 50,
  "total": 1
}
```

`actor.type` is `user`, `agent`, `workflow`, `webhook`, `scheduler` or `system`. `source` is `manual`,
`paste`, `fill`, `clear`, `api` or `webhook`. `oldValue` is `null` when the cell was empty before.
`actor.label` is the user's name for user entries.

---

#### Run Table

```
POST /api/v1/tables/:tableId/run
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: workspace_123
```

**Request Body**:
```json
{
  "targetType": "table",
  "targetIds": null,
  "options": {
    "skipErrors": false,
    "parallelExecute": true
  }
}
```

**Response** (202):
```json
{
  "tableId": "table_789",
  "executionId": "exec_456",
  "status": "running",
  "jobCount": 42,
  "startedAt": "2024-02-20T10:30:00Z"
}
```

---

#### Test AI

```
POST /api/v1/workspaces/test-ai
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: <workspace UUID>
```

**Request Body**:
```json
{
  "modelId": "<AI model UUID>",
  "valueMapping": { "email": "john@example.com" },
  "userPrompt": "Extract the company name from {{email}}"
}
```

`modelId` and `valueMapping` are required. Optional fields: `systemPrompt`, `source` (`user` or `system`), `temperature`, `maxInputCharacter`, `maxOutputTokens`, `use_web_search`, `promptId`, `inputMapping`.

**Response** (200):
```json
{
  "message": "AI test completed successfully",
  "data": {
    "results": [{ "content": "Example Corp" }]
  }
}
```

---

#### Get Actions

```
GET /api/v1/actions
Authorization: Bearer <token>
```

**Query Parameters**:
- `categories`: Comma-separated action categories
- `outputsMultipleResults`: Filter by whether an action returns multiple results (`true` or `false`)
- `tags`: Comma-separated action-label tags
- `crmDirection`: Filter `actionLabels.crmDirection` by `incoming` or `outgoing`
- `dataSemanticTypes`: Comma-separated semantic data types
- `isFeatured`: When `true`, return featured actions only
- `isActive`: Filter by active status
- `search`: Search action display names
- `sortBy`: Sort by `displayName`, `createdAt`, `credit`, or `usageCount`
- `sortOrder`: Sort in `asc` or `desc` order
- `page`: Page number (default: 1)
- `limit`: Results per page (default: 20, maximum: 100)

When `search` is provided and no actions match, the API keeps `data.all` empty and returns the most-used actions that match the same non-search filters in `data.suggested`. Requests with `minimal=true` do not return suggestions.

**Examples**:

```http
# CRM single-result incoming actions
GET /api/v1/actions?categories=crm&outputsMultipleResults=false&crmDirection=incoming

# CRM single-result outgoing actions
GET /api/v1/actions?categories=crm&outputsMultipleResults=false&crmDirection=outgoing

# GoHighLevel CRM single-result outgoing actions
GET /api/v1/actions?categories=crm&outputsMultipleResults=false&crmDirection=outgoing&tags=gohighlevel

# Top 10 most-used actions
GET /api/v1/actions?sortBy=usageCount&sortOrder=desc&limit=10
```

**Response** (200):
```json
{
  "actions": [
    {
      "id": "action_123",
      "name": "hubspot_enrichment",
      "displayName": "HubSpot Enrichment",
      "description": "Enrich contact from HubSpot",
      "category": "crm",
      "type": "api",
      "inputSchema": {
        "properties": {
          "email": {"type": "string"},
          "phone": {"type": "string"}
        },
        "required": ["email"]
      },
      "outputSchema": {
        "properties": {
          "firstName": {"type": "string"},
          "lastName": {"type": "string"},
          "company": {"type": "string"}
        }
      },
      "isActive": true,
      "isPublic": true
    }
  ],
  "total": 42,
  "limit": 50,
  "offset": 0
}
```

---

#### Get Action Input Choices

```
GET /api/v1/actions/:id/input-parameters/:paramName/choices
Authorization: Bearer <token>
X-Workspace-Id: workspace_123
```

**Response** (200):
```json
{
  "parameterName": "integration",
  "choices": [
    {
      "label": "Hubspot",
      "value": "hubspot_prod"
    },
    {
      "label": "Pipedrive",
      "value": "pipedrive_prod"
    }
  ]
}
```

---

#### Create Workspace

```
POST /api/v1/workspaces
Authorization: Bearer <token>
Content-Type: application/json
```

**Request Body**:
```json
{
  "organizationId": "org_123",
  "name": "Q1 2024 Sales",
  "description": "Q1 2024 sales targets and tracking"
}
```

**Response** (201):
```json
{
  "id": "workspace_123",
  "organizationId": "org_123",
  "creatorId": "user_123",
  "name": "Q1 2024 Sales",
  "description": "Q1 2024 sales targets and tracking",
  "isPublic": false,
  "createdAt": "2024-02-20T10:30:00Z"
}
```

---

#### Get Workspace Tables

```
GET /api/v1/workspaces/:workspaceId/tables
Authorization: Bearer <token>
```

**Query Parameters**:
- `limit`: Max results (default: 50)
- `offset`: Results offset
- `sort`: name|createdAt|updatedAt (default: updatedAt)
- `order`: asc|desc (default: desc)

**Response** (200):
```json
{
  "tables": [
    {
      "id": "table_789",
      "name": "Lead Enrichment",
      "description": "CRM data enrichment",
      "totalRows": 42,
      "totalColumns": 5,
      "createdAt": "2024-01-15T00:00:00Z",
      "updatedAt": "2024-02-20T10:30:00Z"
    }
  ],
  "total": 5,
  "limit": 50,
  "offset": 0
}
```

---

#### Invite User to Workspace

```
POST /api/v1/workspaces/:workspaceId/invites
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: workspace_123
```

**Request Body**:
```json
{
  "email": "newuser@example.com",
  "role": "editor"
}
```

**Response** (201):
```json
{
  "id": "invite_456",
  "workspaceId": "workspace_123",
  "email": "newuser@example.com",
  "role": "editor",
  "token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expiresAt": "2024-03-01T10:30:00Z",
  "createdAt": "2024-02-20T10:30:00Z"
}
```

---

#### Accept Workspace Invite

```
POST /api/v1/workspaces/:workspaceId/invites/:inviteId/accept
Authorization: Bearer <token>
Content-Type: application/json
```

**Request Body**:
```json
{
  "token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

**Response** (200):
```json
{
  "workspaceId": "workspace_123",
  "userId": "user_456",
  "role": "editor",
  "joinedAt": "2024-02-20T10:30:00Z"
}
```

---

#### Create Webhook

```
POST /api/v1/workspaces/:workspaceId/webhooks
Authorization: Bearer <token>
Content-Type: application/json
X-Workspace-Id: workspace_123
```

**Request Body**:
```json
{
  "name": "Zendesk Sync",
  "url": "https://webhook.zendesk.com/api/events",
  "events": ["row.created", "cell.updated"],
  "customHeaders": {
    "Authorization": "Bearer zendesk_token"
  },
  "retryPolicy": {
    "maxRetries": 3,
    "backoffMultiplier": 2
  }
}
```

**Response** (201):
```json
{
  "id": "webhook_789",
  "workspaceId": "workspace_123",
  "name": "Zendesk Sync",
  "url": "https://webhook.zendesk.com/api/events",
  "events": ["row.created", "cell.updated"],
  "isActive": true,
  "createdAt": "2024-02-20T10:30:00Z"
}
```

---

### Formula Endpoints

#### Generate Formula

```
POST /api/v1/formulas/generate
Authorization: Bearer <token>
Content-Type: application/json
```

**Request Body**:
```json
{
  "description": "Extract domain from email address",
  "context": {
    "inputType": "email",
    "outputType": "text"
  }
}
```

**Response** (200):
```json
{
  "formula": "REGEX_EXTRACT(email, '@(.+)$')",
  "explanation": "Uses regex to extract domain after @ symbol",
  "examples": [
    {
      "input": "john@example.com",
      "output": "example.com"
    }
  ],
  "confidence": 0.92
}
```

---

#### Validate Formula

```
POST /api/v1/formulas/validate
Authorization: Bearer <token>
Content-Type: application/json
```

**Request Body**:
```json
{
  "formula": "REGEX_EXTRACT(email, '@(.+)$')",
  "testValues": ["john@example.com", "jane@company.co.uk"]
}
```

**Response** (200):
```json
{
  "isValid": true,
  "results": [
    {
      "input": "john@example.com",
      "output": "example.com",
      "status": "success"
    },
    {
      "input": "jane@company.co.uk",
      "output": "company.co.uk",
      "status": "success"
    }
  ],
  "errors": []
}
```

## Personal access tokens

A personal access token lets a script or an AI agent (for example through an MCP bridge) call a small set of `/api/v1` routes on your behalf, in one workspace, with the scopes you chose. The feature is off unless the operator sets `AGENT_ACCESS_ENABLED=true`. When it is off, the `/api/v1/agent-tokens` routes return 404 and every `txp_` token gets the same 401 as an unknown token. `GET /api/v1/config` returns `agentAccessEnabled` (also when it is false).

A token looks like `txp_` followed by 43 base64url characters (32 random bytes). The backend stores only its SHA-256 hash. You see the token once, in the create response. Send it as:

```
Authorization: Bearer txp_...
```

Do not send `X-Workspace-Id`: the workspace comes from the token. If you send one, or a `:workspaceId` path value or `workspaceId` query value, that names another workspace, the request is refused with 403 `agent_workspace_mismatch`.

### Managing tokens

These three routes need a signed-in session (Clerk or local sign-in). A personal access token cannot call them (403 `agent_route_not_allowed`).

#### Create a token

`POST /api/v1/agent-tokens` (rate limited to 10 per user, refilling one every 6 seconds)

```json
{
  "name": "Claude Desktop",
  "workspaceId": "5b0d7c1e-6a1f-4c0e-9d2a-1f2e3d4c5b6a",
  "scopes": ["tables:read", "rows:write"],
  "expiresInDays": 30
}
```

- `name`: 1 to 80 characters.
- `workspaceId`: a workspace you are a member of. A read-only workspace is refused.
- `scopes`: one or more of the scopes below. Repeats are dropped.
- `expiresInDays`: optional, 1 to 90, default 30. A token cannot be renewed; create a new one.

Response `201`:

```json
{
  "message": "Personal access token created. Copy it now: it is not shown again.",
  "data": {
    "id": "01a268d5-5043-7c78-a91e-779d3bdd844a",
    "name": "Claude Desktop",
    "userId": "8e3a0f4b-9d4c-4f3b-8a5d-4c5b6a7f8e9d",
    "workspaceId": "5b0d7c1e-6a1f-4c0e-9d2a-1f2e3d4c5b6a",
    "scopes": ["tables:read", "rows:write"],
    "tokenPrefix": "txp_MznQByhR",
    "status": "active",
    "createdAt": "2026-12-12T05:58:59.907Z",
    "expiresAt": "2027-01-11T05:58:59.907Z",
    "lastUsedAt": null,
    "lastUsedIp": null,
    "revokedAt": null,
    "token": "txp_..."
  }
}
```

Errors: `400 VALIDATION_FAILED` (bad name, scopes or lifetime), `403 FORBIDDEN` (not a member), `403 WORKSPACE_READ_ONLY`, `403 insufficient_role` (a viewer asked for a scope other than `tables:read`), `409 agent_token_limit` (you already have 20 live tokens), `429` (rate limit).

#### List tokens

`GET /api/v1/agent-tokens` lists your own tokens, newest first. `GET /api/v1/agent-tokens?workspaceId=<id>` lists every personal token in that workspace and needs the admin or owner role. No response contains a token or its hash.

```json
{
  "data": [
    {
      "id": "01a268d5-5043-7c78-a91e-779d3bdd844a",
      "name": "Claude Desktop",
      "userId": "8e3a0f4b-9d4c-4f3b-8a5d-4c5b6a7f8e9d",
      "workspaceId": "5b0d7c1e-6a1f-4c0e-9d2a-1f2e3d4c5b6a",
      "scopes": ["tables:read", "rows:write"],
      "tokenPrefix": "txp_MznQByhR",
      "status": "active",
      "createdAt": "2026-12-12T05:58:59.907Z",
      "expiresAt": "2027-01-11T05:58:59.907Z",
      "lastUsedAt": "2026-12-12T05:58:59.909Z",
      "lastUsedIp": "127.0.0.1",
      "revokedAt": null
    }
  ]
}
```

`status` is `active`, `expired` or `revoked`. `lastUsedAt` and `lastUsedIp` are written at most once a minute per token. A workspace admin or owner who lists the workspace's tokens sees every member's `lastUsedAt` and `lastUsedIp`; the IP is the client address the backend saw (or the forwarded one from a trusted proxy).

#### Revoke a token

`DELETE /api/v1/agent-tokens/:id`. The token's owner can revoke it, and so can an admin or owner of its workspace. It stops working at once on every backend instance: every token request re-checks the grant in the database. Revoking an already revoked token succeeds.

```json
{ "message": "Personal access token revoked" }
```

Errors: `404 NOT_FOUND` when the token does not exist or you may not revoke it.

#### Ask a token about itself

`GET /api/v1/agent-tokens/self`, called with the token. Use it to find the workspace id. A session gets 403 `agent_token_required`.

```json
{
  "data": {
    "id": "01a268d5-5043-7c78-a91e-779d3bdd844a",
    "name": "Claude Desktop",
    "workspaceId": "5b0d7c1e-6a1f-4c0e-9d2a-1f2e3d4c5b6a",
    "scopes": ["tables:read", "rows:write"],
    "expiresAt": "2027-01-11T05:58:59.907Z"
  }
}
```

### Scopes

| Scope | Lets the token | Lowest workspace role |
|---|---|---|
| `tables:read` | read tables, rows, run status, credit balance, the action catalog | viewer |
| `tables:write` | edit cells | editor |
| `rows:write` | add rows | editor |
| `runs:execute` | estimate, start and cancel runs | editor |
| `tables:build` | create workbooks, tables and columns, edit columns, clone templates | editor |

The role is checked on every request, not only at creation. If the token's owner is downgraded to viewer, the token's write calls return 403 `insufficient_role`. If the owner leaves the workspace, is suspended or deleted, or the workspace becomes read-only, every call returns 401.

### Routes a token can call

Every other route returns 403 `agent_route_not_allowed`, including any route added later. The list lives in `services/backend/middleware/agent_routes.go`.

| Method and path | Scope |
|---|---|
| `GET /api/v1/agent-tokens/self` | any |
| `GET /api/v1/workspaces/:workspaceId/tables` | `tables:read` |
| `GET /api/v1/tables/:tableId` | `tables:read` |
| `GET /api/v1/tables/:tableId/data` | `tables:read` |
| `GET /api/v1/tables/:tableId/jobs/active` | `tables:read` |
| `GET /api/v1/actions` | `tables:read` |
| `PATCH /api/v1/tables/:tableId/cells/bulk` | `tables:write` |
| `POST /api/v1/tables/:tableId/rows` | `rows:write` |
| `POST /api/v1/tables/:tableId/run-estimate` | `runs:execute` |
| `POST /api/v1/tables/:tableId/run` | `runs:execute` |
| `POST /api/v1/tables/:tableId/cancel-jobs` | `runs:execute` |
| `POST /api/v1/workbooks` | `tables:build` |
| `POST /api/v1/tables` | `tables:build` |
| `POST /api/v1/tables/:tableId/columns` | `tables:build` |
| `PATCH /api/v1/tables/:tableId/columns/:columnId` | `tables:build` |
| `GET /api/v1/templates` | `tables:build` |
| `POST /api/v1/templates/:id/clone` | `tables:build` |

The usual workspace checks, quotas and plan limits still apply. What a token sees is smaller than what a session sees:

- Tables and columns come without column configuration (HTTP headers, URLs, bodies, prompts, provider settings, connected accounts), validation rules, waterfall settings, table settings, saved views, or the `createdBy`/`updatedBy` users.
- `GET /api/v1/templates` and `GET /api/v1/actions` always answer in their minimal form (ids and names).

A table's `columns` are returned to a token in this form:

```json
{
  "id": "c0000000-0000-4000-8000-000000000002",
  "columnName": "company_search",
  "displayName": "Company search",
  "columnType": "processor",
  "dataType": "text",
  "columnOrder": 1,
  "isVisible": true,
  "isRequired": false,
  "isHiddenByDefault": false,
  "actionId": "a0000000-0000-4000-8000-000000000001",
  "parentColumnId": "c0000000-0000-4000-8000-000000000009",
  "waterfallGroupId": "d0000000-0000-4000-8000-000000000001",
  "credits": 1,
  "runnable": true,
  "autoRun": false,
  "agentRunnable": true,
  "dependsOn": ["c0000000-0000-4000-8000-000000000001"],
  "createdAt": "2026-12-12T05:58:59Z",
  "updatedAt": "2026-12-12T05:58:59Z"
}
```

| Field | Meaning |
|---|---|
| `id`, `columnName`, `displayName` | the column's id and names |
| `columnType` | `static` (plain), `derived` (formula), `processor`, `datasource`, `out`, `response_data` |
| `dataType`, `dataSemanticType` | value type and semantic type |
| `columnOrder` | position; runs go in this order |
| `isVisible`, `isRequired`, `isHiddenByDefault` | display flags |
| `actionId` | the catalog action the column runs, if any |
| `parentColumnId`, `waterfallGroupId` | waterfall linkage: providers point to their parent; all members share the group id |
| `credits` | credit cost per row, when the server has it |
| `runnable` | the column does work when run (every type except `static`) |
| `autoRun` | the column has auto-trigger on: writing a column it depends on starts a run from it, and that run continues to every later column |
| `agentRunnable` | a token may run this column, reach it through a run or a cell write, or change it |
| `agentBlockedReason` | when `agentRunnable` is false, why (see below) |
| `dependsOn` | ids of columns of the same table this column reads |

### Columns a token may use

This is enforced by the backend for every request made with a token, whatever client sends it. A token may create, change, run, or reach through a run or a cell write, only these columns:

- plain columns (`static`) and formula columns (`derived`);
- waterfall parents (they pick the first provider value and send nothing);
- `processor` and `datasource` columns whose catalog action is active, has at least one category, has only the categories `enrichment` or `tools`, is not a Composio action, does not build its request URL from input, and has no input whose name refers to a URL, link, domain, website, endpoint, webhook, host, cookie, token, password, secret or API key.

Everything else is refused with 403 `agent_column_not_allowed`. The `agentBlockedReason` values are: `http_endpoint` (HTTP API column), `output_column` (output or outgoing-webhook column), `webhook`, `ai_column` (AI column, with or without web search), `custom_destination`, `unknown_kind`, `action_unknown`, `action_category` (for example CRM, outreach and other integration actions), `action_side_effects` (Composio), `action_destination_from_input`, `action_takes_destination` (for example web scrape, meta tags, tech stack, profile-by-URL actions), and `unknown`.

What is refused, and when:

| Request | Refused when |
|---|---|
| `POST /tables/:tableId/run`, `POST /tables/:tableId/run-estimate` | any column the run can reach is not allowed. The check reads the run the backend sends to the workflow service, not the request: a `row` or `table` target runs every column whatever `columnIds` says, so the whole table counts. A `column` target with one column, or a `cell` target, runs that column (for `cell`, the first of `columnIds` found in the table); a `column` target with several columns runs those. A run then also counts every column at the same or a later position when `runDownstream` is true or a started column has `autoRun`, and the whole waterfall group of any reached column. |
| `PATCH /tables/:tableId/cells/bulk` | a written column starts an auto-triggered run (a column with `autoRun` that is the written column or depends on it), and that run (from the trigger column to every later column) can reach a column that is not allowed. This is checked whatever the written value. Each row and written column that can start such a run also counts as one run against the run limit (below), before anything is written. |
| `POST /tables/:tableId/columns` | the new column is not allowed; or it sets `waterfallTemplateId`, `promptId`, `splitJsonOutput`, `accountId`, `webhookConfigId`, `outConfig`, `parentColumnId` or `waterfallGroupId`; or its config breaks the config rules (below); or it has auto-trigger on and a column at its position or later is not allowed (without `columnOrder` the whole table counts); or a mapping value is unsafe (below); or it sets `autoUpdate: true` and a column it depends on is not allowed or is not a column of this table (with `autoUpdate`, the backend writes into the config of every column the new column depends on). |
| `PATCH /tables/:tableId/columns/:columnId` | the column is not allowed now, or would not be after the change; or it sets `webhookConfigId`, `outConfig`, `accountId`, `promptId`, `updatePrompt`, `splitJsonOutput`, `parentColumnId` or `waterfallGroupId`; or it changes the config of a waterfall parent or provider; or its config breaks the config rules (below); or after the change an auto-trigger column could reach a column that is not allowed (this includes moving columns); or a mapping value is unsafe; or a column the column depends on, before or after the change, is not allowed or not a column of this table (the backend updates `trigger_columns` in those columns when a column changes; this is checked on every change, whatever `autoUpdate` says). A config change is merged into the stored config (each top-level key you send replaces the stored one, `{}` deletes it), and the check reads the merged config. |

Config rules for a token. The workflow service reads keys without regard to case, so a token's config must spell every key exactly as below, use only these keys, and never repeat a key (not even with different case). Anything else is refused with 403 `agent_column_not_allowed`; it is not dropped. The backend stores the checked form, not the body you sent.

| Column type | Config field (the only one allowed) | Keys |
|---|---|---|
| `static` | `processorConfig` | `run_settings` |
| `processor`, `datasource` | `processorConfig`, `datasourceConfig` | `action_id` (a UUID), `input_mapping`, `output_mapping`, `run_settings` |
| `derived` | `derivedConfig` | `formula`, `run_settings` |

`run_settings` may hold `depends_on` and `trigger_columns` (lists of column ids), `auto_trigger` (true or false) and `run_conditions` (only `null`: a token cannot set run conditions). `account_id`, `prompt_id`, `http_endpoint`, `waterfall_template_id` and every other key are refused. A config for another type (for example `processorConfig` on a `derived` column) is refused unless it is empty.

A JSON body sent with a token may not repeat a key in one object; such a request gets 400 `duplicate_json_key`.

Mapping values in `input_mapping` and `output_mapping` sent by a token: a text value may not start with `{` or `[`, and may contain `{{` or `}}` only as `{{<column id>}}` of a column in the same table; a text value that is a UUID on its own is read as a column reference and must be a column of the same table (so a literal UUID cannot be sent as a value); an object value must be a cross-table reference with exactly the keys `tableInstanceId` and `columnId`, to a column of a table in the token's workspace and the same workbook.

#### Concurrent requests and runs

Token requests that change columns (`POST`/`PATCH` columns), write cells, or start runs take a lock on the table (a Postgres advisory lock) and run their checks after taking it. Two token requests on one table therefore run one after the other, and the second is checked against what the first left: two changes that each pass alone cannot both pass and combine into a state that neither check saw. A request that waits more than 15 seconds for the lock gets 503 `agent_table_busy` with `Retry-After`. Each backend process also caps how many table locks token requests hold at once (`AGENT_TABLE_LOCK_MAX_HOLDERS`); when every slot stays in use, or too many requests already wait for one, a request gets 503 `agent_busy` with `Retry-After`. A request waiting for a busy table holds no slot between attempts. At most 8 token requests per table wait in one process; the next on that table gets 503 `agent_table_busy` at once. One token may have 4, and one user 8, writes in flight per process (`AGENT_MAX_INFLIGHT_WRITES_PER_TOKEN`, `AGENT_MAX_INFLIGHT_WRITES_PER_USER`); the next gets 429 `agent_too_many_inflight_writes` with `Retry-After`. The lock is held until the request's work is done, even if the client disconnects. Requests from signed-in users do not take the lock.

A run that a token's cell write starts through auto-trigger is authorised again when it starts: if the token was revoked or expired, its owner was suspended, removed from the workspace or lowered to viewer, or the workspace was made read-only, the run is not started. If it waits too long for the table's lock, it is recorded as a failed job.

A run a token causes, including the run a token's cell write starts through auto-trigger, is checked again when the backend builds it. The run sent to the workflow service carries the ids of the columns that check approved, and the workflow service runs no other column: if a column is added or changed while the run is queued or running (for example by a person), its cells in that run are marked `skipped` with the message `agent_column_not_approved`. Runs started by people, schedules and webhooks carry no such list and are unchanged.

`POST /tables/:tableId/rows` adds empty rows and starts no run. `POST /templates/:id/clone` and `POST /tables` with a `templateId` may create columns a token may not use; the token can still read those tables, but cannot run them or write cells that would reach those columns.

### Limits

| Limit | Value | Response |
|---|---|---|
| Requests | 60 a minute and 600 an hour per token, and the same again per user across all of the user's tokens; a call that is not GET counts twice | 429 `RATE_LIMITED` with `Retry-After` |
| Runs | 20 runs an hour per token, and per user across all tokens. A call to `POST /tables/:tableId/run` is one run, however many rows it covers; a cell write through `PATCH /tables/:tableId/cells/bulk` counts one run per row and written column that can start an auto-triggered run. So a token cannot bulk-edit more than 20 rows of a column that starts an auto-triggered run in an hour; run the column once with `POST /run` instead. A write over the limit is refused before anything is written. | 429 `agent_run_limit` with `Retry-After` |
| Live tokens per user | 20 | 409 `agent_token_limit` at creation |
| Redis unavailable | token calls are refused | 503 `SERVICE_UNAVAILABLE` |
| Credits | not limited per token. Grants have a `dailyCreditCeiling` field, but it is **not enforced**: a token spends the workspace's credits like its owner, within the run limit above. | none |

The per-user limits are shared by all of a user's tokens, so a leaked token can use up the request and run budget of the owner's other tokens until it is revoked; that is the price of capping what one user's tokens can do together. Refused calls (403, 429) count against the request limits. A call with an unknown, expired or revoked token is refused before any counter is touched, so it consumes nothing; such calls are not rate-limited per IP either (each costs a cache read and, on a miss, one indexed database read).

`POST /tables/:tableId/cancel-jobs` with `runs:execute` cancels any job on the table, including runs the owner or a schedule started. A token with that scope can stop the workspace's runs; grant it only to clients you trust with that.

Each token request reads the user, the membership and workspace, and whether the grant is still live from the database (4 to 5 queries, one more on a cache miss), so a revoke, a role change or a removal takes effect on the next call.

### Errors

| Status and code | When |
|---|---|
| 401 `UNAUTHORIZED`, `Invalid or expired token` | unknown, expired or revoked token; feature off; owner removed, suspended or deleted (on hosted, a user banned in Clerk is suspended; a Clerk sign-in lockout does not suspend); workspace read-only. The body is the same in every case and the same as for a bad session token. |
| 401 `AGENT_TOKEN_INSECURE_TRANSPORT` | the request came over plain HTTP from another machine; the message names `AGENT_PERSONAL_TOKENS_ALLOW_HTTP` |
| 403 `agent_route_not_allowed` | the route is not in the table above |
| 403 `insufficient_scope` | the token lacks the route's scope |
| 403 `insufficient_role` | the owner's role is too low for the route's scope |
| 403 `agent_workspace_mismatch` | the request names another workspace |
| 403 `agent_column_not_allowed` | the request would create, change, run or reach a column a token may not use, or its config breaks the config rules (see above) |
| 400 `duplicate_json_key` | the JSON body repeats a key in one object |
| 503 `agent_table_busy` | another token request held the table's lock for 15 seconds, or too many token requests are already waiting; retry after `Retry-After` seconds |

Before turning tokens on, read the checklist in [Self-hosting](../self-hosting.md#before-you-turn-this-on): it lists what is not enforced and the risks that remain.

### Plain HTTP

A token is accepted over plain HTTP only from the same machine (127.0.0.1 or ::1), and only when the request carries no forwarding header (`X-Forwarded-For`, `X-Forwarded-Proto`, `X-Forwarded-Host`, `Forwarded`, `X-Real-IP`): a reverse proxy on the same host connects from loopback for every client, so a request it forwarded is not local. From another machine, or through such a proxy, the request must reach the backend over TLS, or through a proxy listed in `TRUSTED_PROXIES` that sends `X-Forwarded-Proto: https`. The operator can turn this check off with `AGENT_PERSONAL_TOKENS_ALLOW_HTTP=true`; see [Self-hosting](../self-hosting.md#agent-access).

### Calling the API from an MCP bridge

Configure the bridge with:

- base URL: `BACKEND_URL` followed by `/api/v1`, for example `https://api.example.com/api/v1`. A token is bound to that URL when it is created; if the operator changes `BACKEND_URL`, existing tokens stop working.
- header: `Authorization: Bearer txp_...`
- no `X-Workspace-Id`; call `GET /api/v1/agent-tokens/self` to learn the workspace id for routes that take `:workspaceId`.

---

## Provider webhooks

There is no webhook service and no API on port 8081. Providers call the backend:

```
POST /api/v1/providers/webhooks/:correlationId?sig=<hex hmac>
```

`correlationId` is a UUID. `WEBHOOK_HMAC_SECRET` must be set (HTTP 503 otherwise); `sig` is required and is the hex SHA-256 HMAC of the correlation id (not of the body). A missing or wrong `sig` is HTTP 401. Each URL works once and only while a run is waiting on it: the workflow service registers the id when the run starts waiting, and the backend consumes it on the first valid call. A second call, or a call after the run ended or timed out, is HTTP 410. Providers that retry a callback must treat 410 as "already delivered". The backend publishes the raw body on Redis for the run that is waiting on that id. The workflow service builds the URL from `WEBHOOK_BASE_URL`.

---

## Workflow API (Port 8080)

Workflow execution and processing endpoints.

### Base URL

```
http://localhost:8080/workflow
```

The health check is at `/health` on the same host, without the `/workflow` prefix.

### Health Check

```
GET /health
```

**Response** (200):
```json
{
  "status": "healthy",
  "timestamp": "2026-02-20T10:30:00Z"
}
```

---

### Get Action Input Choices

```
GET /actions/:actionId/input-parameters/:paramName/choices
Authorization: Bearer <token>
```

**Response** (200):
```json
{
  "actionId": "action_123",
  "parameterName": "crm_integration",
  "choices": [
    {
      "label": "HubSpot (Production)",
      "value": "hubspot_prod",
      "description": "Main HubSpot instance"
    },
    {
      "label": "HubSpot (Sandbox)",
      "value": "hubspot_sandbox",
      "description": "Testing instance"
    }
  ]
}
```

---

## gRPC Services

gRPC services for inter-service communication with streaming support.

### Agent Service

Cloud only. The open-source edition has no Agent Service or Copilot.

---

### Backend Service

**Service**: `backend.BackendService`
**Port**: 50052 (default)

#### CheckAndAwardMilestone (Unary RPC)

Check if a milestone is eligible and award credits.

**Request**:
```protobuf
message CheckMilestoneRequest {
  string workspace_id = 1;      // "workspace_123"
  MilestoneType milestone_type = 2;  // MILESTONE_TYPE_IMPORT_CRM_DATA
  map<string, string> metadata = 3;  // Additional context
}

enum MilestoneType {
  MILESTONE_TYPE_UNSPECIFIED = 0;
  MILESTONE_TYPE_IMPORT_CRM_DATA = 1;
  MILESTONE_TYPE_RUN_TABLE_WATERFALL = 2;
  MILESTONE_TYPE_RUN_TABLE_WEBHOOK = 3;
  MILESTONE_TYPE_RUN_TABLE_SCHEDULER = 4;
  MILESTONE_TYPE_SAVE_TABLE_TEMPLATE = 5;
}
```

**Response**:
```protobuf
message CheckMilestoneResponse {
  bool success = 1;              // true if check succeeded
  bool already_awarded = 2;      // true if already awarded this milestone
  int32 credits_awarded = 3;     // Credits awarded (0 if already awarded)
  string message = 4;            // "Milestone awarded!", "Already awarded", etc.
  string error = 5;              // Error message if success=false
}
```

**Example Usage** (Go):
```go
resp, err := client.CheckAndAwardMilestone(ctx, &backend.CheckMilestoneRequest{
    WorkspaceId:   "workspace_123",
    MilestoneType: backend.MilestoneType_MILESTONE_TYPE_IMPORT_CRM_DATA,
    Metadata: map[string]string{
        "source": "hubspot",
        "row_count": "1000",
    },
})

if resp.Success {
    fmt.Printf("Awarded %d credits\n", resp.CreditsAwarded)
} else {
    fmt.Printf("Error: %s\n", resp.Error)
}
```

**Milestone Details**:

| Milestone | Trigger | Credits | Once Per |
|-----------|---------|---------|----------|
| IMPORT_CRM_DATA | First CRM data import | 100-500 | Workspace |
| RUN_TABLE_WATERFALL | Execute waterfall flow | 50 | Daily |
| RUN_TABLE_WEBHOOK | Execute webhook trigger | 25 | Daily |
| RUN_TABLE_SCHEDULER | Run scheduled job | 25 | Daily |
| SAVE_TABLE_TEMPLATE | Save table as template | 10 | Per save |

---

## Server-Sent Events (SSE)

Real-time table updates via Server-Sent Events.

### Copilot SSE

Cloud only. The Copilot routes are registered only when Copilot is enabled, and the open-source edition does not include it.

### Table Subscription

```
GET /api/v1/tables/:tableId/subscribe
Authorization: Bearer <token>
X-Workspace-Id: workspace_123
```

**Event Types**:

```
event: cell_updated
data: {
  "rowId": "row_123",
  "columnId": "col_456",
  "value": "john@example.com",
  "status": "completed"
}

event: row_added
data: {
  "rowId": "row_789",
  "cells": [...]
}

event: row_deleted
data: {
  "rowId": "row_123"
}

event: job_status
data: {
  "jobId": "job_456",
  "status": "completed",
  "cellId": "cell_123",
  "result": "Acme Corp"
}

event: table_status
data: {
  "tableId": "table_123",
  "status": "running",
  "progress": 0.45,
  "jobsCompleted": 19,
  "jobsTotal": 42
}
```

A `cell_updated` event also carries `cells`, one entry per written cell, which a client orders by
`rowVersion` (it keeps the highest version it has seen for a cell) and attributes to `actor`:

```
event: message
data: {
  "eventType": "cell_updated",
  "tableId": "table_123",
  "rowIds": ["row_123"],
  "timestamp": "2026-12-01T10:00:00Z",
  "cells": [
    {
      "rowId": "row_123",
      "columnId": "col_456",
      "rowVersion": 7,
      "value": "john@example.com",
      "actor": { "type": "user", "id": "user_1" }
    }
  ]
}
```

Writes from the workflow service use `{"type": "workflow", "id": "<job id>"}` as actor.

---

## RabbitMQ Events & Queues

Asynchronous event processing via RabbitMQ with topic-based routing and fanout exchanges.

### Exchanges

#### `texau.events` (Topic Exchange)

Route workflow events to multiple consumers.

**Routing Keys**:

| Routing Key | Description | Producer |
|------------|-------------|----------|
| `table.created` | New table created | backend |
| `table.updated` | Table configuration changed | backend |
| `table.deleted` | Table deleted | backend |
| `row.added` | Row inserted | backend, workflow |
| `row.deleted` | Row deleted | backend |
| `cell.updated` | Cell value changed | workflow |
| `cell.completed` | Cell processing completed | workflow |
| `job.started` | Job execution started | workflow |
| `job.completed` | Job execution completed | workflow |
| `job.failed` | Job execution failed | workflow |
| `action.executed` | Action executed | workflow |
| `credit.consumed` | Credits used | workflow |
| `webhook.triggered` | Webhook fired | backend |

**Example Event Payload**:
```json
{
  "event_id": "evt_123",
  "timestamp": "2024-02-20T10:30:00Z",
  "workspace_id": "workspace_123",
  "table_id": "table_456",
  "event_type": "cell.completed",
  "data": {
    "row_id": "row_789",
    "column_id": "col_111",
    "value": "Acme Corp",
    "status": "completed"
  }
}
```

---

#### `texau.table.data` (Fanout Exchange)

Broadcast table data updates to all subscribed consumers.

**Consumers**: real-time table updates (SSE) and incoming webhook processing

---

### Queues

#### `workflow_triggers`

Table execution triggers. Consumer: workflow service.

#### `webhook_events`

Incoming webhook events (routing key `webhook.event.*`). Consumer: backend `WebhookEventConsumer`. Declare it without arguments.

#### `credit.sync.queue`

Credit sync messages. Consumer: backend `CreditSyncConsumer`.

#### `send.email.queue`

Outbound email messages. Consumer: backend `EmailConsumer`.

#### `ttl.delete.queue`

Scheduled deletions. Consumer: backend.

The queue names come from `services/backend/entities/events/` and `services/workflow/clients/config.go`.

---

## Error Responses

All endpoints return standardized error responses.

### Error Response Format

```json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "Invalid workspace ID",
    "statusCode": 400,
    "requestId": "req_123",
    "timestamp": "2024-02-20T10:30:00Z",
    "details": {
      "field": "workspace_id",
      "reason": "UUID format invalid"
    }
  }
}
```

### Common Error Codes

| Code | Status | Description |
|------|--------|-------------|
| INVALID_REQUEST | 400 | Malformed request or invalid parameters |
| UNAUTHORIZED | 401 | Missing or invalid authentication token |
| FORBIDDEN | 403 | Insufficient permissions for resource |
| NOT_FOUND | 404 | Resource does not exist |
| CONFLICT | 409 | Resource conflict (e.g., duplicate email) |
| UNPROCESSABLE_ENTITY | 422 | Validation error on request data |
| INTERNAL_SERVER_ERROR | 500 | Unexpected server error |
| SERVICE_UNAVAILABLE | 503 | Service temporarily unavailable |

### Validation Errors

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Validation failed",
    "statusCode": 422,
    "details": [
      {
        "field": "email",
        "message": "Invalid email format"
      },
      {
        "field": "workspace_name",
        "message": "Name must be between 1 and 255 characters"
      }
    ]
  }
}
```

---

## Authentication

### Bearer Token

All authenticated endpoints need `Authorization: Bearer <token>`. In the open-source edition the token comes from `POST /api/v1/auth/login` or `/auth/signup`. In the hosted edition it is a Clerk token.

### Workspace Context

Send the workspace in the `X-Workspace-Id` header. The middleware also reads a `workspaceId` header. A `:workspaceId` path parameter takes priority when the route has one:

```
/api/v1/workspaces/:workspaceId/tables
```

### Role-Based Access Control

- **VIEWER**: read-only access to workspace data
- **EDITOR**: create and edit tables, rows, and cells
- **ADMIN**: manage members and integrations
- **OWNER**: full control, including workspace deletion

---

## Rate Limiting

All local auth routes under `/auth` (sign-up, login, password and email verification) allow 5 requests per client IP, then one more every 12 seconds. Failed logins are also limited per email and client IP. Incoming webhooks are limited per endpoint (`WEBHOOK_ENDPOINT_RPS`) and return 429. The backend sets no `X-RateLimit-*` headers.

---

## API Versioning

Current API version: **v1**

Future versions planned:
- v2 (2024 Q3): Improved data models, GraphQL support

---

## Pagination

List endpoints support cursor-based and offset-based pagination.

**Query Parameters**:
- `limit`: Results per page (default: 50, max: 1000)
- `offset`: Results offset (default: 0)
- `cursor`: Cursor from previous response

**Response**:
```json
{
  "items": [...],
  "pagination": {
    "limit": 50,
    "offset": 0,
    "total": 1234,
    "hasMore": true,
    "nextCursor": "eyJpZCI6IjEyM3",
    "nextOffset": 50
  }
}
```

---

## Provider webhook signatures

When `WEBHOOK_HMAC_SECRET` is set, `POST /api/v1/providers/webhooks/:correlationId` requires a `sig` query parameter. `sig` is the hex SHA-256 HMAC of the correlation id, keyed with `WEBHOOK_HMAC_SECRET`. It is not a signature of the body. When the secret is empty, the endpoint answers HTTP 503 and the callback is not accepted.

---

## Support

Use the public repository’s **Issues** tab for questions and bugs. [Report security problems privately](../../../SECURITY.md).
