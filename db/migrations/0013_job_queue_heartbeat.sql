-- Heartbeat of a queued or running job, stamped every 30s by the workflow pod that holds it.
-- The workflow service's lost-job sweep fails jobs whose heartbeat went stale (the pod that
-- held them stopped), so a table no longer shows "running" forever after a restart.
-- Nullable with no default: adding it does not rewrite the table.
SET LOCAL lock_timeout = '5s';

ALTER TABLE "JobQueue" ADD COLUMN IF NOT EXISTS "heartbeatAt" timestamp(6) with time zone;
