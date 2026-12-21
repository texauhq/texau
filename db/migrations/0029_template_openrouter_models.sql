-- Some databases ran an earlier copy of the 0021, 0024 and 0026 template migrations, in which
-- AI nodes used the direct OpenAI models GPT-4o Mini and GPT-4o. Those AIModel rows are
-- inactive, so the AI columns of those templates fail with "AI model GPT-4o is not active".
-- The current migrations use the OpenRouter rows from 0016. Point the old ids at them.
-- jsonb::text always writes `"key": "value"`, so plain replace() matches every occurrence.
UPDATE public."TableTemplate" SET
  nodes = replace(replace(nodes::text,
    '"model_id": "2ae58e80-9eaa-407e-9458-866a02fa155e"', '"model_id": "b1a2c3d4-e5f6-7890-abcd-600000000001"'),
    '"model_id": "019b44d3-ff16-7445-ba13-25e20b449cb8"', '"model_id": "b1a2c3d4-e5f6-7890-abcd-600000000002"')::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE nodes::text ~ '"model_id": "(2ae58e80-9eaa-407e-9458-866a02fa155e|019b44d3-ff16-7445-ba13-25e20b449cb8)"';
