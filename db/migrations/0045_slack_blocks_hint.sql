-- Slack "send channel message": a mapped Blocks column replaces the typed Message Text in Slack,
-- so say so in the field help and keep it clearly optional.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = jsonb_set(
      "inputParameterSchema", '{2,description}',
      '"Advanced. Leave empty to send Message Text. When set, Slack shows these blocks instead and uses Message Text only for notifications. The column must hold a JSON array of blocks."'
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'slack-send-channel-message'
  AND "inputParameterSchema"->2->>'name' = 'blocks';
