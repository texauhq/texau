-- Who changed which cell, and when. Written for backend writes (user, agent, webhook); workflow
-- engine writes are not recorded. No foreign keys: history outlives deleted rows until the
-- retention job (CELL_HISTORY_RETENTION_DAYS) removes it.
CREATE TABLE IF NOT EXISTS "CellHistory" (
  "id" uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  "tableInstanceId" uuid NOT NULL,
  "rowId" uuid NOT NULL,
  "columnId" uuid NOT NULL,
  "rowVersion" integer NOT NULL,
  "oldValue" jsonb,
  "newValue" jsonb,
  "actorType" text NOT NULL CHECK ("actorType" IN ('user','agent','workflow','webhook','scheduler','system')),
  "actorId" text NOT NULL,
  "actorLabel" text,
  "source" text NOT NULL,
  "clientRequestId" uuid,
  "createdAt" timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_cell_history_row ON "CellHistory" ("rowId", "rowVersion" DESC);
CREATE INDEX IF NOT EXISTS idx_cell_history_table_created ON "CellHistory" ("tableInstanceId", "createdAt" DESC);
CREATE INDEX IF NOT EXISTS idx_cell_history_created ON "CellHistory" ("createdAt");
