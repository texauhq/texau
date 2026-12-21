-- Migration 0050: Column soft-delete metadata snapshot and workspace SuppressionList table.

ALTER TABLE "TableColumn"
    ADD COLUMN IF NOT EXISTS "deletedMetadata" JSONB;

-- TableColumn_deletedAt_idx already exists on "TableColumn" ("deletedAt") in 0001_baseline.sql.

CREATE TABLE IF NOT EXISTS "SuppressionList" (
    "id" UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    "workspaceId" UUID NOT NULL REFERENCES "Workspace"("id") ON DELETE CASCADE,
    "kind" VARCHAR(32) NOT NULL DEFAULT 'email',
    "value" TEXT NOT NULL,
    "reason" TEXT,
    "createdByUserId" UUID,
    "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "updatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS "idx_suppression_list_ws_kind_value"
    ON "SuppressionList" ("workspaceId", "kind", LOWER("value"));

CREATE INDEX IF NOT EXISTS "idx_suppression_list_ws_id"
    ON "SuppressionList" ("workspaceId");
