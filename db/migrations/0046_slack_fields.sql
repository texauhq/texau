-- Slack "send channel message": optional "Fields" input (label and column pairs). The workflow
-- service turns it into Block Kit blocks just before the request is sent.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body,fields}', '"{{fields}}"'),
    "inputParameterSchema" = "inputParameterSchema" || '[{"name": "fields", "type": "string", "optional": true, "input_type": "direct", "displayName": "Fields to include", "description": "Columns to show as label and value pairs under the message text.", "dataSemanticType": "jsonData"}]'::jsonb,
    "updatedAt" = now()
WHERE "actionKey" = 'slack-send-channel-message'
  AND NOT ("inputParameterSchema" @> '[{"name": "fields"}]'::jsonb);

UPDATE public."ActionRegistry" a
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE WHEN e->>'name' = 'text'
             THEN jsonb_set(e, '{description}', '"Message title. Shown at the top of the message and in the notification. Press / to insert column values. Supports Slack mrkdwn."')
             ELSE e END
        ORDER BY ord)
      FROM jsonb_array_elements(a."inputParameterSchema") WITH ORDINALITY AS t(e, ord)
    ),
    "updatedAt" = now()
WHERE a."actionKey" = 'slack-send-channel-message';
