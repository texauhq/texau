-- Same change as db/migrations/0067_heyreach_fail_on_zero.sql, repeated here because fresh installs run seeds after migrations and 0005 inserts the row without these keys.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('failIfBodyEquals', '["0"]'::jsonb, 'failIfBodyEqualsMessage', 'HeyReach added 0 leads'),
    "updatedAt" = now()
WHERE "actionKey" = 'heyreach-add-leads-to-campaign'
  AND "organizationId" IS NULL
  AND ("actionConfig"->'failIfBodyEquals' IS DISTINCT FROM '["0"]'::jsonb
       OR "actionConfig"->>'failIfBodyEqualsMessage' IS DISTINCT FROM 'HeyReach added 0 leads');
