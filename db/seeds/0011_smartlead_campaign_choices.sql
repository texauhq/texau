-- The campaigns endpoint returns a top-level array. Read each name alongside
-- its id without collecting unrelated ids from nested campaign settings.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
  SELECT jsonb_agg(
    CASE WHEN p->>'name' = 'campaign_id'
              AND p#>>'{selectConfig,labelPath}' = 'name'
              AND p#>>'{selectConfig,valuePath}' = 'campaign_id'
      THEN jsonb_set(jsonb_set(p, '{selectConfig,labelPath}', '"$[*].name"'),
                     '{selectConfig,valuePath}', '"$[*].id"')
      ELSE p
    END ORDER BY ord
  )
  FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(p, ord)
), "updatedAt" = now()
WHERE "actionKey" = 'smartlead-list-campaign-leads'
  AND "inputParameterSchema" @> '[{"name":"campaign_id","selectConfig":{"labelPath":"name","valuePath":"campaign_id"}}]';
