ALTER TABLE public."PlanWorkspaceEntitlement"
    ADD COLUMN IF NOT EXISTS "maxWorkbooks" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxTotalTables" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWorkspaceRows" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWorkspaceDbBytes" bigint NULL,
    ADD COLUMN IF NOT EXISTS "maxCellPayloadBytes" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxColumnsPerTable" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxProcessorColumnsPerTable" integer NULL,
    ADD COLUMN IF NOT EXISTS "monthlyCellRunsLimit" integer NULL,
    ADD COLUMN IF NOT EXISTS "scheduledRunsPerMonth" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWebhooks" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookEndpointRps" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookWorkspaceRps" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookMaxPayloadBytes" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookEventsPerMonth" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookRetentionDays" integer NULL,
    ADD COLUMN IF NOT EXISTS "rawLogRetentionDays" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxIntegrations" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxConcurrentTableRuns" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxConcurrentSse" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxFileUploadBytes" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWorkspaceStorageBytes" bigint NULL;

ALTER TABLE public."WorkspaceEntitlement"
    ADD COLUMN IF NOT EXISTS "maxWorkbooks" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxTotalTables" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWorkspaceRows" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWorkspaceDbBytes" bigint NULL,
    ADD COLUMN IF NOT EXISTS "maxCellPayloadBytes" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxColumnsPerTable" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxProcessorColumnsPerTable" integer NULL,
    ADD COLUMN IF NOT EXISTS "monthlyCellRunsLimit" integer NULL,
    ADD COLUMN IF NOT EXISTS "scheduledRunsPerMonth" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWebhooks" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookEndpointRps" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookWorkspaceRps" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookMaxPayloadBytes" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookEventsPerMonth" integer NULL,
    ADD COLUMN IF NOT EXISTS "webhookRetentionDays" integer NULL,
    ADD COLUMN IF NOT EXISTS "rawLogRetentionDays" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxIntegrations" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxConcurrentTableRuns" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxConcurrentSse" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxFileUploadBytes" integer NULL,
    ADD COLUMN IF NOT EXISTS "maxWorkspaceStorageBytes" bigint NULL;

ALTER TABLE public."CreditAddonPack"
    ADD COLUMN IF NOT EXISTS "allowedPlanKeys" text[] NULL;

CREATE INDEX IF NOT EXISTS idx_webhook_event_created_at
    ON public."WebhookEvent" ("createdAt");

CREATE UNIQUE INDEX IF NOT EXISTS "CreditLedger_workspaceId_stripeCreditGrantId_key"
    ON public."CreditLedger" ("workspaceId", "stripeCreditGrantId")
    WHERE "stripeCreditGrantId" IS NOT NULL;
