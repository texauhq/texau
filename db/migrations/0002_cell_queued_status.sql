-- Cells waiting in a run queue: status "queued" and the column the cell waits on.
-- The backend sets both when it enqueues a run, and resets them when the job ends.
-- queuedFromStatus keeps the status the cell had before it was queued, so a release restores it.
ALTER TYPE "CellDataStatus" ADD VALUE IF NOT EXISTS 'queued';
ALTER TABLE "CellData" ADD COLUMN IF NOT EXISTS "waitingOnColumnId" UUID;
ALTER TABLE "CellData" ADD COLUMN IF NOT EXISTS "queuedFromStatus" "CellDataStatus";
