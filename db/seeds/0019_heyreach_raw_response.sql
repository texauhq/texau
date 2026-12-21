-- HeyReach returns a count or an object. Substituting digits corrupts both.
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = jsonb_set("outputParameterSchema", '{0,transform}', '[]'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'heyreach-add-leads-to-campaign'
  AND "organizationId" IS NULL
  AND "outputParameterSchema"#>>'{0,name}' = 'raw_response'
  AND "outputParameterSchema"#>'{0,transform}' = '[{"function":"REPLACE(''0'',''failed'')"},{"function":"REPLACE(''1'',''success'')"}]'::jsonb;
