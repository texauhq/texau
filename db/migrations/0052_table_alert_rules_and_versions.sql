-- Migration 0052: Monitors zero-credit TableAlertRule, TableConfigVersion auto-snapshots, and WorkspaceFunction subworkflows.

CREATE TABLE IF NOT EXISTS "TableAlertRule" (
    "id" UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    "workspaceId" UUID NOT NULL REFERENCES "Workspace"("id") ON DELETE CASCADE,
    "tableInstanceId" UUID NOT NULL REFERENCES "TableInstance"("id") ON DELETE CASCADE,
    "name" VARCHAR(255) NOT NULL,
    "category" VARCHAR(64) NOT NULL DEFAULT 'monitors',
    "conditionType" VARCHAR(64) NOT NULL,
    "columnId" UUID REFERENCES "TableColumn"("id") ON DELETE CASCADE,
    "conditionConfig" JSONB NOT NULL DEFAULT '{}'::jsonb,
    "channel" VARCHAR(32) NOT NULL DEFAULT 'webhook',
    "destination" JSONB NOT NULL DEFAULT '{}'::jsonb,
    "enabled" BOOLEAN NOT NULL DEFAULT TRUE,
    "creditsCost" INTEGER NOT NULL DEFAULT 0 CHECK ("creditsCost" = 0),
    "lastTriggeredAt" TIMESTAMPTZ,
    "triggerCount" INTEGER NOT NULL DEFAULT 0,
    "createdByUserId" UUID,
    "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "updatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS "idx_table_alert_rule_ws_table"
    ON "TableAlertRule" ("workspaceId", "tableInstanceId");

CREATE INDEX IF NOT EXISTS "idx_table_alert_rule_table_enabled"
    ON "TableAlertRule" ("tableInstanceId", "enabled");

CREATE TABLE IF NOT EXISTS "TableConfigVersion" (
    "id" UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    "workspaceId" UUID NOT NULL REFERENCES "Workspace"("id") ON DELETE CASCADE,
    "tableInstanceId" UUID NOT NULL REFERENCES "TableInstance"("id") ON DELETE CASCADE,
    "versionNumber" INTEGER NOT NULL,
    "reason" VARCHAR(128) NOT NULL DEFAULT 'auto',
    "snapshot" JSONB NOT NULL,
    "createdByUserId" UUID,
    "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS "idx_table_config_version_table_ver"
    ON "TableConfigVersion" ("tableInstanceId", "versionNumber");

CREATE INDEX IF NOT EXISTS "idx_table_config_version_ws_table"
    ON "TableConfigVersion" ("workspaceId", "tableInstanceId", "createdAt" DESC);

CREATE TABLE IF NOT EXISTS "WorkspaceFunction" (
    "id" UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    "workspaceId" UUID NOT NULL REFERENCES "Workspace"("id") ON DELETE CASCADE,
    "name" VARCHAR(255) NOT NULL,
    "slug" VARCHAR(128) NOT NULL,
    "description" TEXT,
    "inputSchema" JSONB NOT NULL DEFAULT '[]'::jsonb,
    "steps" JSONB NOT NULL DEFAULT '[]'::jsonb,
    "outputMapping" JSONB NOT NULL DEFAULT '{}'::jsonb,
    "isActive" BOOLEAN NOT NULL DEFAULT TRUE,
    "createdByUserId" UUID,
    "createdAt" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "updatedAt" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS "idx_workspace_function_ws_slug"
    ON "WorkspaceFunction" ("workspaceId", LOWER("slug"));

CREATE INDEX IF NOT EXISTS "idx_workspace_function_ws_id"
    ON "WorkspaceFunction" ("workspaceId");
