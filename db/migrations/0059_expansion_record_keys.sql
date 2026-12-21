-- Existing results have no reliable provider ID. Never infer one from a name or row number.
ALTER TABLE public."TableRow" ADD COLUMN IF NOT EXISTS "expansionKey" text;
CREATE UNIQUE INDEX IF NOT EXISTS idx_table_row_expansion_key
    ON public."TableRow" ("tableInstanceId", "expansionKey")
    WHERE "expansionKey" IS NOT NULL AND "deletedAt" IS NULL;

-- Rollback after reverting the worker:
-- DROP INDEX IF EXISTS public.idx_table_row_expansion_key;
-- ALTER TABLE public."TableRow" DROP COLUMN IF EXISTS "expansionKey";
