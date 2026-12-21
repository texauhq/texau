-- A processor can interpolate a column in Term and write multiple matches to
-- a results table. Keep the direct field so existing literal terms still work.
UPDATE public."ActionRegistry"
SET "actionLabels" = "actionLabels" || '{"isProcessorMultiOutput":true}'::jsonb,
    "updatedAt" = now()
WHERE "organizationId" IS NULL AND "outputsMultipleResults"
  AND "actionKey" = 'pipedrive-search-persons'
  AND NOT ("actionLabels" @> '{"isProcessorMultiOutput":true}'::jsonb);
