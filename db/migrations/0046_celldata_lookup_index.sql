-- migrate:no-transaction
-- Keyed LOOKUP() and Write-to-Table dedup lookups on CellData lower("valueText").
-- Hash, not btree: a btree entry is capped near 8 KB and cells can hold longer text
-- ("index row requires 14728 bytes, maximum size is 8191" on QA).
-- A failed CONCURRENTLY build leaves an INVALID index, so drop leftovers first.
-- CREATE/DROP INDEX CONCURRENTLY cannot run inside a transaction.
DROP INDEX CONCURRENTLY IF EXISTS idx_celldata_col_lower_val;
DROP INDEX CONCURRENTLY IF EXISTS idx_celldata_lower_val_hash;
CREATE INDEX CONCURRENTLY idx_celldata_lower_val_hash
  ON "CellData" USING hash (lower("valueText"))
  WHERE "valueText" IS NOT NULL;
