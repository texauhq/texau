-- T50: Chunked Apify/Sheets batching metadata + Attio/Pipedrive CRM parity.
-- Safe, idempotent migration that preserves the 21-package / 202-action catalog contract.

-- 1. Google Sheets batching bounds (max 500 rows / 2 MiB per chunk).
UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set(
    "actionConfig",
    '{batchConfig}',
    '{"maxItemsPerChunk": 500, "maxBytesPerChunk": 2097152}'::jsonb,
    true
  ),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN (
  'google-sheets-append-rows',
  'google-sheets-update-range',
  'google-sheets-read-range'
);

-- 2. Attio & Pipedrive CRM lookup parity metadata (non-null zero-match envelope).
UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set(
    "actionConfig",
    '{zeroMatchEnvelope}',
    'true'::jsonb,
    true
  ),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN (
  'attio-get-record',
  'attio-query-records',
  'pipedrive-get-person',
  'pipedrive-get-persons',
  'pipedrive-search-persons',
  'pipedrive-get-organization',
  'pipedrive-get-organizations',
  'pipedrive-search-organizations',
  'pipedrive-get-deal-details',
  'pipedrive-get-deals',
  'pipedrive-search-deals',
  'pipedrive-get-lead-details',
  'pipedrive-get-all-leads',
  'pipedrive-search-leads',
  'pipedrive-list-users'
);
