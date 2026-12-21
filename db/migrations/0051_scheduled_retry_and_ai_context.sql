-- Migration 0051: Add 'scheduled_retry' to CellDataStatus enum and Workspace.settings JSONB support for aiContext.
ALTER TYPE "CellDataStatus" ADD VALUE IF NOT EXISTS 'scheduled_retry';

ALTER TABLE "Workspace"
    ADD COLUMN IF NOT EXISTS "settings" JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE "Workspace" SET "settings" = '{}'::jsonb WHERE "settings" IS NULL;

ALTER TABLE "Workspace"
    ALTER COLUMN "settings" SET DEFAULT '{}'::jsonb,
    ALTER COLUMN "settings" SET NOT NULL;
