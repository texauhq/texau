-- Every cell write bumps "TableRow"."version" in the same statement and stamps the cell with the
-- new value. Clients use it to order cell updates; no write is refused because of it.
-- Adding a NOT NULL column with a constant default does not rewrite the table (PostgreSQL 11+).
-- The ALTER takes an ACCESS EXCLUSIVE lock. Without a timeout it queues behind any long transaction
-- and blocks every read and write of "CellData" meanwhile. Fail fast instead; the runner applies each
-- file in one transaction, so SET LOCAL ends with it, and re-running the migration is safe.
SET LOCAL lock_timeout = '5s';
ALTER TABLE "CellData" ADD COLUMN IF NOT EXISTS "rowVersion" integer NOT NULL DEFAULT 0;
