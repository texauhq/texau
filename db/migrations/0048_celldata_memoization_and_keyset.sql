-- migrate:no-transaction
-- T24: CellData Paid-vs-Pure memoization & manual override lock columns.
-- T29: Keyset pagination index on TableRow ("tableInstanceId", "createdAt", "id").
-- CREATE INDEX CONCURRENTLY cannot run inside a transaction.

ALTER TABLE public."CellData"
    ADD COLUMN IF NOT EXISTS "inputHash" text,
    ADD COLUMN IF NOT EXISTS "isManualOverride" boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS "isStale" boolean NOT NULL DEFAULT false;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_tablerow_instance_created_id
    ON public."TableRow" ("tableInstanceId", "createdAt", "id")
    WHERE "deletedAt" IS NULL;
