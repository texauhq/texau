-- Configure paging only on the built-in actions that support it.

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"offset","pagination_param":"offset","limit_param":"limit","page_size":100,"max_count":1000,"dedup_key":"record_id","auto_fetch":true,"identity_path":"$.data[*].id.record_id"}'::jsonb)
WHERE "actionKey" = 'attio-query-records' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(jsonb_set("actionConfig", '{query,skip}', '"{{offset}}"'), '{pagination}',
  '{"type":"offset","pagination_param":"skip","limit_param":"limit","page_size":100,"max_count":1000,"dedup_key":"business_id","auto_fetch":true,"identity_path":"$.businesses[*].id"}'::jsonb)
WHERE "actionKey" = 'gohighlevel-get-businesses-by-location' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"cursor","pagination_param":"cursor","page_size":100,"max_count":1000,"dedup_key":"call_id","next_value_path":"$.records.cursor","auto_fetch":true,"identity_path":"$.calls[*].id"}'::jsonb)
WHERE "actionKey" = 'gong-list-calls' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"cursor","pagination_param":"cursor","page_size":100,"max_count":1000,"dedup_key":"call_id","next_value_path":"$.records.cursor","auto_fetch":true,"identity_path":"$.calls[*].metaData.id"}'::jsonb)
WHERE "actionKey" = 'gong-get-calls-extensive' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"cursor","pagination_param":"cursor","page_size":100,"max_count":1000,"dedup_key":"call_id","next_value_path":"$.records.cursor","auto_fetch":true,"identity_path":"$.callTranscripts[*].callId"}'::jsonb)
WHERE "actionKey" = 'gong-get-call-transcript' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"offset","pagination_param":"offset","limit_param":"limit","page_size":100,"max_count":1000,"dedup_key":"campaign_id","auto_fetch":true,"identity_path":"$.items[*].id","total_count_path":"$.totalCount"}'::jsonb)
WHERE "actionKey" = 'heyreach-get-all-campaigns' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"offset","pagination_param":"offset","limit_param":"limit","page_size":100,"max_count":1000,"dedup_key":"lead_id","auto_fetch":true,"identity_path":"$.items[*].id","total_count_path":"$.totalCount"}'::jsonb)
WHERE "actionKey" = 'heyreach-get-leads-from-campaign' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(jsonb_set(jsonb_set("actionConfig", '{body,pagination,per_page}', '"{{limit}}"'), '{body,pagination,starting_after}', '"{{cursor}}"'), '{pagination}',
  '{"type":"cursor","pagination_param":"starting_after","limit_param":"per_page","page_size":100,"max_count":1000,"dedup_key":"contact_id","next_value_path":"$.pages.next.starting_after","auto_fetch":true,"identity_path":"$.data[*].id"}'::jsonb)
WHERE "actionKey" = 'intercom-search-contacts' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{pagination}',
  '{"type":"cursor","pagination_param":"cursor","limit_param":"limit","page_size":100,"max_count":1000,"dedup_key":"channel_id","next_value_path":"$.response_metadata.next_cursor","auto_fetch":true,"identity_path":"$.channels[*].id"}'::jsonb)
WHERE "actionKey" = 'slack-list-channels' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(jsonb_set("actionConfig", '{query}', coalesce("actionConfig"->'query', '{}'::jsonb) || '{"per_page":"{{limit}}","page_token":"{{cursor}}"}'::jsonb), '{pagination}',
  '{"type":"cursor","pagination_param":"page_token","limit_param":"per_page","page_size":100,"max_count":1000,"dedup_key":"campaign_id","next_value_path":"$.info.next_page_token","auto_fetch":true,"identity_path":"$.data[*].id"}'::jsonb)
WHERE "actionKey" = 'zoho-get-campaigns' AND "organizationId" IS NULL AND NOT ("actionConfig" ? 'pagination');

UPDATE public."ActionRegistry" a
SET "inputParameterSchema" = (
  SELECT jsonb_agg(
    CASE WHEN input->>'name' IN ('limit', 'per_page')
      THEN input || '{"displayName":"Total Record Limit","description":"Maximum number of records to import across all pages, up to 1000."}'::jsonb
      ELSE input
    END ORDER BY ordinal
  )
  FROM jsonb_array_elements(a."inputParameterSchema") WITH ORDINALITY AS inputs(input, ordinal)
)
WHERE a."organizationId" IS NULL AND a."actionKey" IN (
  'attio-query-records', 'slack-list-channels', 'gohighlevel-get-businesses-by-location',
  'heyreach-get-all-campaigns', 'heyreach-get-leads-from-campaign', 'intercom-search-contacts'
);

UPDATE public."ActionRegistry"
SET description = 'List users from the single response returned by Pipedrive. Up to 1000 users can be imported in one run.'
WHERE "actionKey" = 'pipedrive-list-users' AND "organizationId" IS NULL;

UPDATE public."ActionRegistry"
SET description = 'Run a Salesforce SOQL query. This connection imports the first response of up to 2,000 records. Use a narrower query when Salesforce reports more results.'
WHERE "actionKey" = 'salesforce-soql-query' AND "organizationId" IS NULL;
