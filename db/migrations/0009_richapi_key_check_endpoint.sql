-- The RichAPI package verified keys against https://api.richapi.ai/me?consumer=texau.
-- RichAPI does not serve that path (404), so connecting a RichAPI key always failed
-- with "Resource not found". Point the check at /api/v1/usage/allowance, RichAPI's
-- documented key check: free, x-api-key header, 401 for a bad key.
--
-- Only the known-bad value is replaced, so an endpoint an operator changed by hand is
-- left alone. A fresh database has no rows yet; seed 0004 carries the new value.
-- The backend caches packages in Redis (packageid:<id>) for an hour; delete that key
-- to apply the change at once.
UPDATE public."ActionPackage"
SET "testConfig" = jsonb_set("testConfig", '{endpoint}', '"https://api.richapi.ai/api/v1/usage/allowance"'),
    "updatedAt" = now()
WHERE "packageKey" = 'richapi'
  AND "testConfig"->>'endpoint' = 'https://api.richapi.ai/me?consumer=texau';
