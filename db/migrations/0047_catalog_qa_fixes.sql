-- Catalog QA fixes discovered by TestActionCatalog_EffectiveCatalogClean:
-- Five active ActionRegistry entries declared outputPath expressions that fail
-- github.com/ohler55/ojg/jp.ParseString at runtime (preventing output extraction
-- during workflow execution):
--   1. heyreach-add-leads-to-campaign: "raw_response" used "$." (trailing dot) instead of "$".
--   2. zoho-create-account: "approval_state" used unquoted ".$approval_state" instead of "['$approval_state']".
--   3. zoho-search-contacts: "is_duplicate_flag" used unquoted ".$is_duplicate" instead of "['$is_duplicate']".
--   4. texau-get-web-meta-tags: 3 hyphenated keys ("msapplication-config", "msapplication-tilecolor",
--      "theme-color") used unquoted dot access instead of bracket notation.
--   5. texau-get-web-json-ld: "item_context" had a stray escaped quote inside brackets (['"@context"])
--      and "item_type" used unquoted ".@type" instead of "['@type']".
--   6. pipedrive-create-deal & pipedrive-update-deal: drop stale Authorization Bearer header
--      from actionConfig.headers (PipedrivePackage uses x-api-token header).
--   7. pipedrive-create-deal & pipedrive-update-deal: change label_id schema type from
--      "text"/"string" to "number" so body.label_ids: ["{{label_id}}"] serializes [1] instead of ["1"].
--   8. gohighlevel-search-contacts & gohighlevel-search-opportunities: remove unresolved
--      searchAfter: ["{{after}}"] from actionConfig.body.
--
-- Idempotent: every UPDATE guards on the old broken path/header so re-running is a no-op.

-- 1. heyreach-add-leads-to-campaign: "$." -> "$"
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'raw_response' THEN jsonb_set(p, '{outputPath}', '"$"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'heyreach-add-leads-to-campaign'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND "outputParameterSchema" @> '[{"name": "raw_response", "outputPath": "$."}]'::jsonb;

-- 2. zoho-create-account: "$..data[0].details.$approval_state" -> "$..data[0].details['$approval_state']"
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'approval_state' THEN jsonb_set(p, '{outputPath}', '"$..data[0].details[''$approval_state'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'zoho-create-account'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND "outputParameterSchema" @> '[{"name": "approval_state", "outputPath": "$..data[0].details.$approval_state"}]'::jsonb;

-- 3. zoho-search-contacts: "$.data[*].$is_duplicate" -> "$.data[*]['$is_duplicate']"
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'is_duplicate_flag' THEN jsonb_set(p, '{outputPath}', '"$.data[*][''$is_duplicate'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'zoho-search-contacts'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND "outputParameterSchema" @> '[{"name": "is_duplicate_flag", "outputPath": "$.data[*].$is_duplicate"}]'::jsonb;

-- 4. texau-get-web-meta-tags: bracket-quote hyphenated keys under $.data.other
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'other_msapplication_config' THEN jsonb_set(p, '{outputPath}', '"$.data.other[''msapplication-config'']"'::jsonb)
          WHEN 'other_msapplication_tilecolor' THEN jsonb_set(p, '{outputPath}', '"$.data.other[''msapplication-tilecolor'']"'::jsonb)
          WHEN 'other_theme_color' THEN jsonb_set(p, '{outputPath}', '"$.data.other[''theme-color'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-get-web-meta-tags'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND (
    "outputParameterSchema" @> '[{"name": "other_msapplication_config", "outputPath": "$.data.other.msapplication-config"}]'::jsonb
    OR "outputParameterSchema" @> '[{"name": "other_msapplication_tilecolor", "outputPath": "$.data.other.msapplication-tilecolor"}]'::jsonb
    OR "outputParameterSchema" @> '[{"name": "other_theme_color", "outputPath": "$.data.other.theme-color"}]'::jsonb
  );

-- 5. texau-get-web-json-ld: fix item_context stray quote and bracket-quote @type
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'item_context' THEN jsonb_set(p, '{outputPath}', '"$.data.items[*][''@context'']"'::jsonb)
          WHEN 'item_type' THEN jsonb_set(p, '{outputPath}', '"$.data.items[*][''@type'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-get-web-json-ld'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND (
    "outputParameterSchema" @> '[{"name": "item_context", "outputPath": "$.data.items[*][''\"@context\"]"}]'::jsonb
    OR "outputParameterSchema" @> '[{"name": "item_type", "outputPath": "$.data.items[*].@type"}]'::jsonb
  );

-- 6. pipedrive-create-deal & pipedrive-update-deal: remove stale Authorization header
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(
      "actionConfig",
      '{headers}',
      ("actionConfig"->'headers') - 'Authorization'
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('pipedrive-create-deal', 'pipedrive-update-deal')
  AND "actionConfig" @> '{"headers": {"Authorization": "Bearer {{api_key}}"}}'::jsonb;

-- 7. pipedrive-create-deal & pipedrive-update-deal: label_id must have type "number"
--    so substitution emits integer elements in body.label_ids: [1].
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN p->>'name' = 'label_id' AND (p->>'type' = 'text' OR p->>'type' = 'string')
          THEN jsonb_set(p, '{type}', '"number"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('pipedrive-create-deal', 'pipedrive-update-deal')
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND (
    "inputParameterSchema" @> '[{"name": "label_id", "type": "text"}]'::jsonb
    OR "inputParameterSchema" @> '[{"name": "label_id", "type": "string"}]'::jsonb
  );

-- 8. gohighlevel-search-contacts & gohighlevel-search-opportunities: remove unresolved
--    searchAfter: ["{{after}}"] from actionConfig.body.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(
      "actionConfig",
      '{body}',
      ("actionConfig"->'body') - 'searchAfter'
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('gohighlevel-search-contacts', 'gohighlevel-search-opportunities')
  AND ("actionConfig"->'body') ? 'searchAfter';
