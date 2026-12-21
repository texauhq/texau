-- Action Registry & Template QA fixes for already-migrated databases.
-- Fresh installs receive the same fixes directly from 0005_action_registry.sql and
-- migrations 0021, 0024 and 0026.

-- 1. Relax modulo-50 / modulo-25 limit regexes on 12 actions to accept any positive integer,
--    and ensure texau-profile-posts defines defaultValue: 50 on its limit parameter.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'limit' THEN
            CASE
              WHEN "actionKey" = 'texau-profile-posts' AND NOT (elem ? 'defaultValue') THEN
                jsonb_set(
                  jsonb_set(elem, '{pattern}', to_jsonb('^[1-9]\d*$'::text), true),
                  '{defaultValue}', '50'::jsonb, true
                )
              ELSE
                jsonb_set(elem, '{pattern}', to_jsonb('^[1-9]\d*$'::text), true)
            END
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN (
    'texau-post-keyword-search',
    'texau-profile-posts',
    'texau-post-comments',
    'zoho-search-leads',
    'zoho-search-accounts',
    'zoho-search-contacts',
    'zoho-get-leads',
    'gohighlevel-search-contacts',
    'zoho-crm-list-contacts',
    'zoho-get-deals',
    'zoho-get-accounts',
    'zoho-search-deals'
  )
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'limit'
      AND (
        e->>'pattern' IS DISTINCT FROM '^[1-9]\d*$'
        OR ("actionKey" = 'texau-profile-posts' AND NOT (e ? 'defaultValue'))
      )
  );

-- 2. Relax url regex on texau-web-pixels and texau-get-web-meta-tags to allow optional path/query.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'url' THEN
            jsonb_set(
              elem,
              '{pattern}',
              to_jsonb('^(https?:\/\/)?([a-zA-Z0-9-]+\.)+[a-zA-Z]{2,}(\/.*)?$'::text),
              true
            )
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE id IN (
    '019d4331-4a37-7305-87ad-ed29ecb50148', -- texau-web-pixels
    '019d3d87-d114-77a4-b510-10cb810d8f17'  -- texau-get-web-meta-tags
  )
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'url'
      AND e->>'pattern' IS DISTINCT FROM '^(https?:\/\/)?([a-zA-Z0-9-]+\.)+[a-zA-Z]{2,}(\/.*)?$'
  );

-- 3. Remove any stale pattern key from custom-clean-domain's messy_url parameter.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'messy_url' THEN elem - 'pattern'
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'custom-clean-domain'
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'messy_url'
      AND e ? 'pattern'
  );

-- 4. Switch enrich-account-list-fundraising-investors :: fundraising_summary from Perplexity to OpenRouter.
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'fundraising_summary'
           AND elem#>>'{column_config,prompt_config,model_id}' = 'b1a2c3d4-e5f6-7890-abcd-100000000001'
          THEN jsonb_set(
            elem,
            '{column_config,prompt_config,model_id}',
            '"b1a2c3d4-e5f6-7890-abcd-600000000001"'::jsonb,
            false
          )
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'enrich-account-list-fundraising-investors'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' = 'fundraising_summary'
      AND e#>>'{column_config,prompt_config,model_id}' = 'b1a2c3d4-e5f6-7890-abcd-100000000001'
  );

-- 5. Set prompt_config.output_type = "json" on the 3 Wave 2 JSON AI nodes.
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' IN ('reengagement_payload', 'sf_custom_fields', 'meddpicc_fields')
           AND elem->>'data_type' = 'json'
           AND elem#>>'{column_config,prompt_config,output_type}' IS DISTINCT FROM 'json'
          THEN jsonb_set(elem, '{column_config,prompt_config,output_type}', '"json"'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" IN (
    'salesforce-crm-reengagement-table',
    'sync-hubspot-to-salesforce',
    'gong-transcripts-salesforce-update'
  )
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('reengagement_payload', 'sf_custom_fields', 'meddpicc_fields')
      AND e->>'data_type' = 'json'
      AND e#>>'{column_config,prompt_config,output_type}' IS DISTINCT FROM 'json'
  );

-- 6. Harden ecommerce-product-pricing-icp-qualifier :: units_needed_to_break_even with COALESCE.
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'units_needed_to_break_even'
           AND elem#>>'{column_config,formula}' = 'CEIL({{service_price_usd}} / MAX({{unit_price_usd}}, 1))'
          THEN jsonb_set(
            elem,
            '{column_config,formula}',
            to_jsonb('CEIL(COALESCE({{service_price_usd}}, 0) / MAX(COALESCE({{unit_price_usd}}, 1), 1))'::text),
            false
          )
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'ecommerce-product-pricing-icp-qualifier'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' = 'units_needed_to_break_even'
      AND e#>>'{column_config,formula}' = 'CEIL({{service_price_usd}} / MAX({{unit_price_usd}}, 1))'
  );
