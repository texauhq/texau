-- 0025: (1) rewrite salesforce-batch-upsert actionConfig (seeded by 0022 in a shape the
-- workflow executor does not read) and (2) drop the CellData -> TableRow.updatedAt trigger
-- added by 0023, which row-locks TableRow on every cell write product-wide.
-- Runs once per DB; the migration runner wraps each file in a transaction.

-- 1. Executor reads top-level "mode" == "proxy" plus top-level endpoint/method/headers/body
--    (services/workflow/processor/engines/processor/composio_executor.go,
--    services/workflow/processor/executor.go defaultBatchOutputFunc).
--    0022 wrote "executionMode": "composio_proxy" with everything nested under "proxy".
UPDATE public."ActionRegistry"
SET
  "actionConfig" = ("actionConfig" - 'executionMode' - 'proxy') || jsonb_build_object(
    'mode', 'proxy',
    'endpoint', "actionConfig"#>>'{proxy,endpoint}',
    'method', "actionConfig"#>>'{proxy,method}',
    'headers', COALESCE("actionConfig"#>'{proxy,headers}', '{}'::jsonb),
    'body', COALESCE("actionConfig"#>'{proxy,body}', '{}'::jsonb)
  ),
  "updatedAt" = now()
WHERE "actionKey" = 'salesforce-batch-upsert'
  AND "actionConfig" ? 'proxy';

-- 2. Remove the per-cell TableRow touch trigger (contention during enrichment).
DROP TRIGGER IF EXISTS trg_cell_data_touch_table_row_updated_at ON public."CellData";
DROP FUNCTION IF EXISTS public.touch_table_row_updated_at();
