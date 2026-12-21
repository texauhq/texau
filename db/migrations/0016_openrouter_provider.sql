-- Add OpenRouter as a BYOK AI integration ActionPackage and seed active OpenRouter AIModel rows.
-- Idempotent (ON CONFLICT DO NOTHING) for existing databases; fresh databases receive these rows
-- from db/seeds/0003_ai_models.sql and db/seeds/0004_action_packages.sql.

INSERT INTO public."ActionPackage" (
  id,
  "packageKey",
  "displayName",
  description,
  "isTexauProvided",
  "iconUrl",
  categories,
  "testConfig",
  "authConfig",
  "isActive",
  "isSystemPackage",
  "createdAt",
  "updatedAt"
) VALUES (
  '019e0001-0000-7000-8000-000000000002',
  'openrouter',
  'OpenRouter',
  'Connect your OpenRouter account to run AI columns and formula generation with your own OpenRouter API key.',
  false,
  NULL,
  '{ai}',
  '{"method": "GET", "headers": {"Authorization": "Bearer {api_key}"}, "endpoint": "https://openrouter.ai/api/v1/auth/key"}',
  '{"type": "api_key", "fields": [{"name": "api_key", "type": "password", "label": "API Key", "required": true, "placement": "header", "description": "Get your API key from https://openrouter.ai/keys", "placeholder": "sk-or-v1-..."}]}',
  true,
  true,
  '2026-12-08 00:00:00+00',
  '2026-12-08 00:00:00+00'
) ON CONFLICT DO NOTHING;

INSERT INTO public."AIModel" (
  id,
  name,
  provider,
  "modelKey",
  description,
  "creditCostEstimate",
  "modelType",
  "maxTokens",
  "maxInputCharacter",
  "maxOutputTokens",
  "inRate",
  "outRate",
  "unitRate",
  "fixedSubscriptionUsd",
  "expectedMonthlyUnits",
  "creditUsd",
  margin,
  "isWebSearchAvailable",
  "isActive",
  "createdAt",
  "updatedAt"
) VALUES
  ('b1a2c3d4-e5f6-7890-abcd-600000000001', 'GPT-4o Mini (via OpenRouter)', 'openrouter', 'openai/gpt-4o-mini', 'Fast, cost-effective OpenAI GPT-4o Mini accessed via OpenRouter.', 1, 'token', 128000, 500000, 16384, NULL, NULL, NULL, NULL, NULL, NULL, NULL, true, true, '2026-12-08 00:00:00', '2026-12-08 00:00:00'),
  ('b1a2c3d4-e5f6-7890-abcd-600000000002', 'GPT-4o (via OpenRouter)', 'openrouter', 'openai/gpt-4o', 'OpenAI GPT-4o accessed via OpenRouter.', 6, 'token', 128000, 500000, 16384, NULL, NULL, NULL, NULL, NULL, NULL, NULL, true, true, '2026-12-08 00:00:00', '2026-12-08 00:00:00'),
  ('b1a2c3d4-e5f6-7890-abcd-600000000003', 'Claude 3.5 Sonnet (via OpenRouter)', 'openrouter', 'anthropic/claude-3.5-sonnet', 'Anthropic Claude 3.5 Sonnet accessed via OpenRouter.', 8, 'token', 200000, 800000, 8192, NULL, NULL, NULL, NULL, NULL, NULL, NULL, true, true, '2026-12-08 00:00:00', '2026-12-08 00:00:00'),
  ('b1a2c3d4-e5f6-7890-abcd-600000000004', 'Gemini 2.0 Flash (via OpenRouter)', 'openrouter', 'google/gemini-2.0-flash-001', 'Google Gemini 2.0 Flash accessed via OpenRouter.', 1, 'token', 1048576, 4000000, 8192, NULL, NULL, NULL, NULL, NULL, NULL, NULL, true, true, '2026-12-08 00:00:00', '2026-12-08 00:00:00'),
  ('b1a2c3d4-e5f6-7890-abcd-600000000005', 'Gemini 2.5 Flash Lite (via OpenRouter)', 'openrouter', 'google/gemini-2.5-flash-lite', 'Google Gemini 2.5 Flash Lite accessed via OpenRouter.', 1, 'token', 1048576, 4000000, 8192, NULL, NULL, NULL, NULL, NULL, NULL, NULL, true, true, '2026-12-08 00:00:00', '2026-12-08 00:00:00')
ON CONFLICT DO NOTHING;
