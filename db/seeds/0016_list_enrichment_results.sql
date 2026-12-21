-- These list actions also run as enrichments. Let users select a results table
-- and let the workflow expand the response instead of keeping the first item.
UPDATE public."ActionRegistry"
SET "actionLabels" = "actionLabels" || '{"isProcessorMultiOutput":true}'::jsonb,
    "updatedAt" = now()
WHERE "organizationId" IS NULL AND "outputsMultipleResults"
  AND "actionKey" IN ('pipedrive-get-persons', 'pipedrive-get-organizations', 'lemlist-get-many-campaigns')
  AND NOT ("actionLabels" @> '{"isProcessorMultiOutput":true}'::jsonb);
