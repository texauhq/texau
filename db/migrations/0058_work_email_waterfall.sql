-- Work Email Finder: a hidden LinkedIn-to-email action on the TexAu-provided Lead Search
-- package, plus a system waterfall template (it first, RichAPI second). Safe to run twice.

INSERT INTO public."ActionRegistry" (id, "actionKey", "actionName", "displayName", description, "ragDescription", type, "dataSemanticType", "packageId", "organizationId", "actionConfig", version, "iconUrl", "documentationUrl", categories, "inputParameterSchema", "outputParameterSchema", "pricingConfig", "actionLabels", "outputsMultipleResults", "isAsync", "pollingConfig", "isPublic", "isActive", "maxLatencyMs", "usageCount", "createdAt", "updatedAt") VALUES (
  '019e0056-0000-7000-8000-000000000002',
  'texau-work-email-linkedin',
  'texau-work-email-linkedin',
  'Work Email',
  'Find a work email address from a LinkedIn profile URL.',
  'The texau-work-email-linkedin action finds a work email address for a person from their LinkedIn profile URL. It takes one required input, linkedin_url, and returns email and email_status (valid or catch_all). It is the first provider in the Work Email Finder waterfall.',
  'api',
  '{text,email,url}',
  '019e0001-0000-7000-8000-000000000001',
  NULL,
  '{"url": "https://api.ai-ark.com/api/developer-portal/v1/people/export/single", "body": {"url": "{{linkedin_url}}"}, "method": "POST", "headers": {"Accept": "application/json", "Content-Type": "application/json"}, "retryConfig": {"maxRetries": 3, "retryDelay": 1000, "retryBackoff": "exponential", "maxRetryDelay": 10000, "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"], "backoffMultiplier": 2, "retryOnNetworkError": true, "retryableStatusCodes": [429, 500, 502, 503, 504]}}',
  1,
  NULL,
  NULL,
  '{integration}',
  '[{"name": "linkedin_url", "type": "string", "optional": false, "displayName": "LinkedIn Url", "dataSemanticType": "url"}]',
  '[{"name": "email", "type": "string", "optional": false, "outputPath": "$.email.output[0].address", "displayName": "Email", "valueMustExist": true, "dataSemanticType": "email"}, {"name": "email_status", "type": "string", "optional": true, "outputPath": "$.email.output[0].domainType", "displayName": "Email Status", "dataSemanticType": "text", "transform": [{"function": "IF(''CATCH_ALL'',''catch_all'',''valid'')"}]}]',
  '{"credits": {"basic": 1, "success_only": true}, "rate_limit_per_minute": 300}',
  '{"tags": ["LinkedIn", "Email", "Work Email"], "type": "Enrich Data"}',
  false, false, NULL, true, true, 2000, 0, now(), now()
) ON CONFLICT DO NOTHING;

INSERT INTO public."WaterfallTemplate" (id, "templateKey", "templateName", description, "isSystemTemplate", "isPublic", category, version, "stopOnFirstSuccess", "aggregatedInputMapping", "aggregatedOutputMapping", "actionSequence", "actionOutputFields", "creditCostEstimate", "isActive", "createdAt", "updatedAt") VALUES (
  '019e0056-0000-7000-8000-000000000001',
  'work-email-finder',
  'Work Email Finder',
  'Find a work email from a LinkedIn URL. Tries the first provider, then falls back to the second.',
  true, true, 'email', 1, true,
  '[{"name": "linkedin_url", "optional": false}, {"name": "company", "optional": true}]',
  '[{"name":"email_status","displayName":"Email Status","type":"text","optional":true}]',
  ARRAY['019e0056-0000-7000-8000-000000000002','019dde20-d7b3-70f5-b9d0-67e9d065a885'],
  '{"019e0056-0000-7000-8000-000000000002": "email", "019dde20-d7b3-70f5-b9d0-67e9d065a885": "email"}',
  1000, true, now(), now()
) ON CONFLICT (id) DO NOTHING;
