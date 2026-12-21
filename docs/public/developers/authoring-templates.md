# Authoring, Validating & Testing Templates

TexAu V3 ships a library of reusable **Table Templates** (`public."TableTemplate"`) and **Waterfall Templates** (`/waterfall-templates`). This guide covers how templates are structured in PostgreSQL, how to author them visually or in SQL, the exact validation rules enforced on save and clone, and how to verify them end-to-end with the QA runners.

> **Related Guides:** [Developer Hub](./README.md) · [Building Integrations](./building-integrations.md) · [Plugins, Engines & Functions](./plugins-engines-and-functions.md) · [System Architecture](../architecture/system-architecture.md)

---

## How Templates Work

A Table Template in `public."TableTemplate"` stores a complete, cloneable workflow table definition:

| Column | Type | Purpose |
|---|---|---|
| `id` | UUID | Deterministic UUIDv7 for system templates (e.g., `019e0021-0000-7000-8000-000000000001`) |
| `"templateKey"` | text (unique) | URL-safe slug used for `ON CONFLICT ("templateKey") DO UPDATE` upserts and QA filtering |
| `"templateName"`, `description`, `"useCase"` | text | Gallery title, short summary, and workflow pitch |
| `category` | text | One of the **6 system categories** (see below) |
| `tags` | `text[]` | Search/filter keywords |
| `"targetPersona"` | `jsonb` | `{"roles": [...], "goals": "...", "industry": "..."}` |
| `nodes` | `jsonb` | Ordered array of column node definitions |
| `metadata` | `jsonb` | Gallery metadata (`integrations`, `credit_cost_estimate`, `version`, flags) |
| `"graphStructure"` | `jsonb` | Explicit DAG topology (`max_depth`, layered `nodes`, `edges`) |
| `"creditCostEstimate"` | integer | Estimated credits per row |
| `"isSystemTemplate"`, `"isPublic"`, `"isActive"` | boolean | Must be `true` for public system templates |

### The 6 System Template Categories

1. `Outbound & Personalization`
2. `Account Research & Scoring`
3. `CRM & Customer Success`
4. `Inbound & Lead Enrichment`
5. `Support & Customer Operations`
6. `Ops & Recruiting`

> **Waterfall Templates:** Reusable multi-provider enrichment waterfalls can also be saved from any table's waterfall group via `POST /api/v1/tables/:tableId/waterfall-groups/:groupId/save-as-template` and browsed at `/waterfall-templates`.

---

## Authoring Workflow (Visual-First vs. SQL-First)

### Option 1: Visual-First (Recommended for Prototyping)

1. Build and test your workflow table in the TexAu UI (`make dev` or `make up`).
2. Verify it on 3–5 real rows until every column fills cleanly.
3. Save the table as a template via the UI or API (requires workspace `ADMIN` or `OWNER`):
   ```bash
   curl -X POST "http://localhost:8080/api/v1/tables/${TABLE_ID}/save-as-template" \
     -H "Authorization: Bearer ${TOKEN}" \
     -H "X-Workspace-Id: ${WS}" \
     -H "Content-Type: application/json" \
     -d '{
       "templateName": "Enrich Inbound Leads",
       "description": "Enrich signups and write a personalized follow-up.",
       "category": "Inbound & Lead Enrichment",
       "tags": ["inbound", "enrichment", "ai"]
     }'
   ```
4. Export the generated `nodes`, `metadata`, and `graphStructure` JSONB from `public."TableTemplate"` and package it into an idempotent SQL migration.

### Option 2: SQL-First Migration (`db/migrations/NNNN_<template>.sql`)

Modeled on `db/migrations/0021_ws6_oss_wave1_templates.sql`, always ensure the System Organization and Workspace exist (since migrations run before seeds), and upsert on `"templateKey"`:

```sql
-- Ensure System Organization and Workspace exist
INSERT INTO public."Organization" (id, name, slug, "planTier", "isActive", "createdAt", "updatedAt", "trialGranted")
VALUES ('00000000-0000-4000-8000-000000000001', 'System', '__system__', 'free', true, now(), now(), true)
ON CONFLICT DO NOTHING;

INSERT INTO public."Workspace" (id, name, "orgId", "isActive", "isReadOnly", "createdAt", "updatedAt")
VALUES ('00000000-0000-4000-8000-000000000002', 'System', '00000000-0000-4000-8000-000000000001', true, false, now(), now())
ON CONFLICT DO NOTHING;

INSERT INTO public."TableTemplate" (
  id, "templateKey", "templateName", description, "targetPersona",
  "isSystemTemplate", "isPublic", "organizationId", "workspaceId",
  category, tags, "useCase", nodes, metadata, "graphStructure",
  version, "usageCount", "isPremium", "creditCostEstimate",
  "isActive", "isFeatured", "isDeleted", "createdAt", "updatedAt"
) VALUES (
  '019e0033-0000-7000-8000-000000000001',
  'my-custom-template-slug',
  'My Custom Template',
  'Concise description of what this template produces.',
  '{"roles":["SDR","RevOps"],"goals":"Enrich and score leads.","industry":"B2B SaaS"}'::jsonb,
  true, true,
  '00000000-0000-4000-8000-000000000001',
  '00000000-0000-4000-8000-000000000002',
  'Inbound & Lead Enrichment',
  '{inbound,enrichment,ai}'::text[],
  'Use case explanation shown in the template gallery.',
  '[...]'::jsonb,   -- nodes (see anatomy below)
  '{...}'::jsonb,   -- metadata
  '{...}'::jsonb,   -- graphStructure (see anatomy below)
  1, 0, false, 3,
  true, false, false,
  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
) ON CONFLICT ("templateKey") DO UPDATE SET
  "templateName" = EXCLUDED."templateName",
  description = EXCLUDED.description,
  nodes = EXCLUDED.nodes,
  metadata = EXCLUDED.metadata,
  "graphStructure" = EXCLUDED."graphStructure",
  "creditCostEstimate" = EXCLUDED."creditCostEstimate",
  "isActive" = EXCLUDED."isActive",
  "isDeleted" = false,
  "deletedAt" = NULL,
  "updatedAt" = CURRENT_TIMESTAMP;
```

### Node Definition & `graphStructure` Anatomy

Each element of `nodes` defines one column in the cloned table:

```json
[
  {
    "id": "email",
    "name": "Work Email",
    "type": "static",
    "is_input": true,
    "data_type": "text",
    "data_semantic_type": "email",
    "run_settings": {
      "depends_on": [],
      "auto_trigger": false,
      "run_conditions": null,
      "trigger_columns": ["linkedin_url"]
    },
    "error_handling": { "on_not_found": "skip", "default_value": null }
  },
  {
    "id": "linkedin_url",
    "name": "LinkedIn Profile URL",
    "type": "processor",
    "is_input": false,
    "data_type": "text",
    "data_semantic_type": "linkedinProfileUrl",
    "processor_type": "action",
    "column_config": {
      "action_id": "019df6c0-fa20-7eff-9474-f10ccce6bff4",
      "input_mapping": { "email": "email" },
      "output_mapping": { "linkedin_profile_url": "linkedin_url" }
    },
    "run_settings": {
      "depends_on": ["email"],
      "auto_trigger": false,
      "run_conditions": null,
      "trigger_columns": ["summary_email"]
    },
    "error_handling": { "on_not_found": "skip", "default_value": null }
  },
  {
    "id": "full_greeting",
    "name": "Greeting",
    "type": "derived",
    "is_input": false,
    "data_type": "text",
    "data_semantic_type": "text",
    "column_config": {
      "action_id": null,
      "formula": "CONCAT(\"Hi \", {{email}})"
    },
    "run_settings": {
      "depends_on": ["email"],
      "auto_trigger": false,
      "run_conditions": null,
      "trigger_columns": []
    },
    "error_handling": { "on_not_found": "skip", "default_value": null }
  },
  {
    "id": "summary_email",
    "name": "Personalized Follow-Up Email",
    "type": "processor",
    "is_input": false,
    "data_type": "text",
    "data_semantic_type": "text",
    "processor_type": "ai",
    "column_config": {
      "action_id": null,
      "prompt_config": {
        "model_id": "b1a2c3d4-e5f6-7890-abcd-600000000001",
        "system_prompt": "You are a concise B2B sales rep.",
        "user_prompt": "Draft a 3-sentence follow-up for {{linkedin_url}}.",
        "temperature": "0.3",
        "max_output_tokens": 800,
        "output_type": "text"
      }
    },
    "run_settings": {
      "depends_on": ["linkedin_url"],
      "auto_trigger": false,
      "run_conditions": null,
      "trigger_columns": []
    },
    "error_handling": { "on_not_found": "skip", "default_value": null }
  }
]
```

And the matching `graphStructure` declares the DAG layers (`layer: 0` for static inputs, incrementing per dependency hop) and directed `edges`:

```json
{
  "type": "graph",
  "workflow": "My Custom Template",
  "description": "Concise description of what this template produces.",
  "max_depth": 2,
  "nodes": [
    { "id": "email", "name": "Work Email", "type": "static", "layer": 0, "data_type": "text", "is_input": true },
    { "id": "linkedin_url", "name": "LinkedIn Profile URL", "type": "processor", "layer": 1, "data_type": "text", "depends_on": ["email"] },
    { "id": "full_greeting", "name": "Greeting", "type": "derived", "layer": 1, "data_type": "text", "depends_on": ["email"] },
    { "id": "summary_email", "name": "Personalized Follow-Up Email", "type": "processor", "layer": 2, "data_type": "text", "depends_on": ["linkedin_url"] }
  ],
  "edges": [
    { "from": "email", "to": "linkedin_url" },
    { "from": "email", "to": "full_greeting" },
    { "from": "linkedin_url", "to": "summary_email" }
  ]
}
```

---

## Validation Rules (`template_validator.go` & `template_enum_allowlists.go`)

Every template is validated on save (`ValidateTemplateOnSave`) and on clone (`ValidateCloneRequest`) in `services/backend/data/template_validator.go`:

1. **Minimum Structure:** Must contain at least one node, and at least one `processor`, `waterfall`, `out`, `datasource`, `ai`, or `derived` node (pure static-only tables are rejected).
2. **Closed Enum Allowlists (`services/backend/data/template_enum_allowlists.go`):**
   - `type` (`ColumnType`): `static`, `processor`, `derived`, `datasource`, `response_data`, `out`.
   - `data_type` (`DataType`): `text`, `number`, `boolean`, `date`, `json` (plus normalized aliases `string`, `integer`, `int`, `float`, `decimal`, `datetime`, `timestamp`, `bool`, `object`, `array`).
   - `data_semantic_type` (`DataSemanticType`): Must match the closed allowlist mirroring `db/migrations/0001_baseline.sql` (e.g., `email`, `fullName`, `companyDomain`, `linkedinProfileUrl`, `jsonData`, `url`, `text`).
   - HTTP methods (`HttpMethod`): `GET`, `POST`, `PUT`, `PATCH`, `DELETE`.
3. **Active & Public Actions:** Every `column_config.action_id` must reference an existing `ActionRegistry` UUID with `"isActive" = true` and `"isPublic" = true`.
4. **Acyclic DAG & Valid References:** All `depends_on`, `trigger_columns`, `input_mapping`, and `{{column_id}}` references must point to existing node IDs in the template with zero circular dependencies.
5. **Formula & Prompt Integrity:** `derived` formulas must pass formula syntax checks; `ai` nodes must reference a valid `AIModel` (`model_id`) or resolvable workspace prompt.

---
