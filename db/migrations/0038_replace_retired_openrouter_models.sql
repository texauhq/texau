-- OpenRouter no longer serves anthropic/claude-3.5-sonnet or google/gemini-2.0-flash-001
-- (404 "no provider serves this model anymore"), so every AI cell on those two models fails.
-- Keep the row ids, so existing AI columns and saved prompts keep working, and point them
-- at current models. Sonnet 4.6 costs the same as 3.5 Sonnet did. Gemini 3.5 Flash costs
-- more than 2.0 Flash, so its credit estimate goes up; Gemini 2.5 Flash Lite stays the
-- cheap Gemini option.
UPDATE public."AIModel" SET
  name = 'Claude Sonnet 4.6 (via OpenRouter)',
  "modelKey" = 'anthropic/claude-sonnet-4.6',
  description = 'Anthropic Claude Sonnet 4.6 accessed via OpenRouter.',
  "maxTokens" = 1000000,
  "maxInputCharacter" = 4000000,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE id = 'b1a2c3d4-e5f6-7890-abcd-600000000003' AND "modelKey" = 'anthropic/claude-3.5-sonnet';

UPDATE public."AIModel" SET
  name = 'Gemini 3.5 Flash (via OpenRouter)',
  "modelKey" = 'google/gemini-3.5-flash',
  description = 'Google Gemini 3.5 Flash accessed via OpenRouter.',
  "creditCostEstimate" = 5,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE id = 'b1a2c3d4-e5f6-7890-abcd-600000000004' AND "modelKey" = 'google/gemini-2.0-flash-001';
