INSERT INTO public."ActionRegistry" (
  id, "actionKey", "actionName", "displayName", description, "ragDescription", type, "dataSemanticType",
  "packageId", "organizationId", "actionConfig", version, "documentationUrl", categories,
  "inputParameterSchema", "outputParameterSchema", "pricingConfig", "actionLabels",
  "outputsMultipleResults", "isAsync", "isPublic", "isActive", "maxLatencyMs"
) VALUES (
  '019e0019-0003-7000-8000-000000000005',
  'slack-list-channel-members',
  'slack-list-channel-members',
  'Get Slack Channel Members (IDs)',
  'List member IDs for a Slack channel that your connected Slack account can read. Up to 1000 IDs per run.',
  'List Slack member IDs for a channel using the native Slack connection. Supply a channel ID.',
  'api',
  '{id}',
  '019e0019-0000-7000-8000-000000000003',
  NULL,
  '{
    "url": "https://slack.com/api/conversations.members",
    "method": "GET",
    "headers": {"Accept": "application/json", "Authorization": "Bearer {{api_key}}"},
    "query": {"channel": "{{channel}}", "limit": "{{limit}}", "cursor": "{{cursor}}"},
    "pagination": {"type": "cursor", "pagination_param": "cursor", "limit_param": "limit", "page_size": 100, "max_count": 1000, "next_value_path": "$.response_metadata.next_cursor", "dedup_key": "member_id", "identity_path": "$.members[*]", "auto_fetch": true}
  }'::jsonb,
  1,
  'https://docs.slack.dev/reference/methods/conversations.members/',
  '{communication,integration}',
  '[
    {"name":"channel","type":"string","optional":false,"input_type":"both","defaultInputType":"direct","description":"Slack channel ID. The Slack connection needs read access to that channel type.","displayName":"Channel ID","dataSemanticType":"id"},
    {"name":"limit","type":"number","optional":true,"input_type":"direct","description":"Maximum number of member IDs to import across all pages, up to 1000.","displayName":"Total Member Limit","dataSemanticType":"number"}
  ]'::jsonb,
  '[{"name":"member_id","type":"string","optional":false,"outputPath":"$.members[*]","displayName":"Member ID","dataSemanticType":"id"}]'::jsonb,
  '{"credits":{"basic":0,"success_only":false},"rate_limit_per_day":5000,"rate_limit_per_minute":20}'::jsonb,
  '{"tags":["Slack","Channels","Members"],"type":"Extract Data","direction":"incoming","requiresApiKey":true,"isProcessorMultiOutput":true}'::jsonb,
  true,
  false,
  true,
  true,
  2000
) ON CONFLICT DO NOTHING;
