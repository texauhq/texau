-- HeyReach "Add Leads to Campaign" answers 200 with the body 0 when it added nothing. The engine
-- now fails an action whose body matches one of actionConfig.failIfBodyEquals. Only these two keys are written.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('failIfBodyEquals', '["0"]'::jsonb, 'failIfBodyEqualsMessage', 'HeyReach added 0 leads'),
    "updatedAt" = now()
WHERE "actionKey" = 'heyreach-add-leads-to-campaign'
  AND "organizationId" IS NULL
  AND ("actionConfig"->'failIfBodyEquals' IS DISTINCT FROM '["0"]'::jsonb
       OR "actionConfig"->>'failIfBodyEqualsMessage' IS DISTINCT FROM 'HeyReach added 0 leads');
