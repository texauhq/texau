-- Slack "send channel message": pick the channel from the connected workspace
-- (slack-list-channels) instead of mapping a column, and let the message be typed
-- text with {{column}} values (input_type direct is expanded by the workflow engine).

UPDATE public."ActionRegistry"
SET "inputParameterSchema" = '[
      {"name": "channel", "type": "dynamic_select", "optional": false, "input_type": "direct", "description": "Pick a channel, or type a channel ID such as C0123456789.", "displayName": "Channel", "selectConfig": {"actionId": "019e0019-0003-7000-8000-000000000004", "valuePath": "channel_id", "labelPath": "name"}, "dataSemanticType": "id"},
      {"name": "text", "type": "string", "optional": false, "input_type": "direct", "description": "Message text. Type text and press / to insert column values. Supports Slack mrkdwn.", "displayName": "Message Text", "dataSemanticType": "messageBody"},
      {"name": "blocks", "type": "array", "optional": true, "input_type": "column", "description": "Optional Slack Block Kit JSON blocks array.", "displayName": "Blocks", "dataSemanticType": "jsonData"},
      {"name": "unfurl_links", "type": "boolean", "optional": true, "input_type": "direct", "defaultValue": false, "description": "Whether to unfurl links in the message.", "displayName": "Unfurl Links", "dataSemanticType": "boolean"}
    ]'::jsonb,
    "updatedAt" = now()
WHERE "actionKey" = 'slack-send-channel-message';
