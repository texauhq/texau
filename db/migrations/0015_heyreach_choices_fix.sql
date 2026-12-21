-- Fix HeyReach dynamic_select selectConfig paths for campaign_id parameters.
-- heyreach-get-all-campaigns outputs campaign_name and campaign_id (singular),
-- while heyreach-get-leads-from-campaign and heyreach-add-leads-to-campaign
-- referenced campaign_names and campaign_ids (plural).
--
-- Idempotent: only updates rows that still reference the old plural paths.
-- Fresh databases get the corrected values from db/seeds/0005_action_registry.sql.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
  SELECT jsonb_agg(
    CASE
      WHEN elem->>'name' = 'campaign_id' AND elem->'selectConfig'->>'valuePath' = 'campaign_ids'
      THEN jsonb_set(
        CASE
          WHEN elem->'selectConfig'->>'labelPath' = 'campaign_names'
          THEN jsonb_set(elem, '{selectConfig,labelPath}', '"campaign_name"'::jsonb)
          ELSE elem
        END,
        '{selectConfig,valuePath}',
        '"campaign_id"'::jsonb
      )
      WHEN elem->>'name' = 'campaign_id' AND elem->'selectConfig'->>'labelPath' = 'campaign_names'
      THEN jsonb_set(elem, '{selectConfig,labelPath}', '"campaign_name"'::jsonb)
      ELSE elem
    END
    ORDER BY ord
  )
  FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
),
"updatedAt" = now()
WHERE "actionKey" IN ('heyreach-get-leads-from-campaign', 'heyreach-add-leads-to-campaign')
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'campaign_id'
      AND (
        e->'selectConfig'->>'labelPath' = 'campaign_names'
        OR e->'selectConfig'->>'valuePath' = 'campaign_ids'
      )
  );
