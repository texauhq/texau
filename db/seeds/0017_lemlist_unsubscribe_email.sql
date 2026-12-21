-- Keep lead_id for existing mappings. Lemlist requires an email for unsubscribe.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = jsonb_set("inputParameterSchema", '{1}',
      ("inputParameterSchema"->1) || '{
        "displayName": "Lead email (ID for Remove)",
        "description": "Enter the lead email to unsubscribe. Use a lead ID only if you select Remove (Force Delete)."
      }'::jsonb),
    "updatedAt" = now()
WHERE "organizationId" IS NULL AND "actionKey" = 'lemlist-delete-or-unsubscribe-lead'
  AND "inputParameterSchema"#>>'{1,name}' = 'lead_id'
  AND "inputParameterSchema"#>>'{1,displayName}' = 'Lead Id';
