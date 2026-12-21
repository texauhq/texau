-- migrate:no-transaction
-- job_progress SSE events count a job's cells by status: WHERE "jobId" = ?
CREATE INDEX CONCURRENTLY IF NOT EXISTS "idx_cell_data_job" ON "CellData" ("jobId");
