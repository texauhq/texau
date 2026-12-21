-- migrate:no-transaction
-- Unique workspace slug among live workspaces. A deleted workspace frees its slug.
-- Run after 0003_workspace_slug.sql. CREATE INDEX CONCURRENTLY cannot run inside a
-- transaction, so run this file on its own, outside a transaction.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS workspace_slug_live_key
  ON "Workspace" (slug) WHERE "deletedAt" IS NULL;
