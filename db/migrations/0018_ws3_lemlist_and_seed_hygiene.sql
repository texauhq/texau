-- WS3: Activate & fix Lemlist, clean seed catalog anomalies, and normalize GTM
-- package testConfig / retryConfig hygiene.
--
-- Idempotent: every UPDATE guards on the target state so re-running the
-- migration is a no-op on already-converged databases.

-- 1. Lemlist (lemlist-package): fix misspelled endpoint key in testConfig while
--    preserving method/headers/auth, and activate the package.
--    Note: storedAPIKey in services/backend/services/integration_service.go
--    pre-encodes Lemlist's API key as "Basic " + base64(":" + key) before
--    validation and storage in Secrets Manager, so "Authorization": "{api_key}"
--    already sends "Basic <b64>" without adding a duplicate "Basic " prefix.
UPDATE public."ActionPackage"
SET
  "testConfig" = '{"method": "GET", "endpoint": "https://api.lemlist.com/api/team", "headers": {"Authorization": "{api_key}"}}'::jsonb,
  "isActive" = true,
  "updatedAt" = now()
WHERE "packageKey" = 'lemlist-package'
  AND (
    "isActive" IS DISTINCT FROM true
    OR "testConfig"->>'endpoint' IS DISTINCT FROM 'https://api.lemlist.com/api/team'
  );

-- 2. Lemlist core verified actions: activate and publish list campaigns, add
--    lead to campaign, get lead, update lead, and unsubscribe/remove lead.
UPDATE public."ActionRegistry"
SET
  "isActive" = true,
  "isPublic" = true,
  "updatedAt" = now()
WHERE "actionKey" IN (
    'lemlist-get-many-campaigns',
    'lemlist-create-lead-in-campaign',
    'lemlist-get-lead-by-email-or-id',
    'lemlist-update-lead-in-campaign',
    'lemlist-delete-or-unsubscribe-lead'
  )
  AND (
    "isActive" IS DISTINCT FROM true
    OR "isPublic" IS DISTINCT FROM true
  );

-- 3. Seed catalog hygiene: deactivate ApifyPackage (0/19 active actions) so an
--    empty package is not shown in the UI until its actions are audited.
UPDATE public."ActionPackage"
SET
  "isActive" = false,
  "updatedAt" = now()
WHERE "packageKey" = 'ApifyPackage'
  AND "isActive" IS DISTINCT FROM false;

-- 4. Seed catalog hygiene: activate CustomFunctionsPackage so its 4 active
--    utility actions (custom-clean-domain, extract-urls-emails-texau,
--    custom-predict-gender, encode-uri-components-texau) have an active parent.
UPDATE public."ActionPackage"
SET
  "isActive" = true,
  "updatedAt" = now()
WHERE "packageKey" = 'CustomFunctionsPackage'
  AND "isActive" IS DISTINCT FROM true;

-- 5. HeyReach (hey-reach-package): point testConfig at HeyReach's dedicated
--    CheckApiKey verification endpoint.
UPDATE public."ActionPackage"
SET
  "testConfig" = '{"method": "GET", "endpoint": "https://api.heyreach.io/api/public/auth/CheckApiKey", "headers": {"X-API-KEY": "{api_key}"}}'::jsonb,
  "updatedAt" = now()
WHERE "packageKey" = 'hey-reach-package'
  AND (
    "testConfig"->>'endpoint' IS DISTINCT FROM 'https://api.heyreach.io/api/public/auth/CheckApiKey'
    OR "testConfig"->>'method' IS DISTINCT FROM 'GET'
  );

-- 6. Smartlead / Instantly / HeyReach / Lemlist active action retryConfig
--    hygiene: ensure all active actions have canonical 429/5xx retryConfig
--    (normalizing smartlead-list-campaign-leads and smartlead-add-campaign-leads
--    which omit retryableErrors, backoffMultiplier, and retryOnNetworkError)
--    while preserving any existing per-action retryConfig keys and skipping
--    rows with NULL actionConfig.
UPDATE public."ActionRegistry" AS ar
SET
  "actionConfig" = jsonb_set(
    ar."actionConfig",
    '{retryConfig}',
    (
      '{"maxRetries": 3, "retryDelay": 1000, "retryBackoff": "exponential", "maxRetryDelay": 10000, "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"], "backoffMultiplier": 2, "retryOnNetworkError": true, "retryableStatusCodes": [429, 500, 502, 503, 504]}'::jsonb
      || COALESCE(ar."actionConfig"->'retryConfig', '{}'::jsonb)
      || CASE
           WHEN ar."actionConfig"->'retryConfig'->'retryableStatusCodes' IS NULL
                OR NOT (ar."actionConfig"->'retryConfig'->'retryableStatusCodes' @> '[429, 500, 502, 503, 504]'::jsonb)
           THEN jsonb_build_object('retryableStatusCodes', '[429, 500, 502, 503, 504]'::jsonb)
           ELSE '{}'::jsonb
         END
    ),
    true
  ),
  "updatedAt" = now()
FROM public."ActionPackage" AS ap
WHERE ar."packageId" = ap.id
  AND ap."packageKey" IN ('SmartleadPackage', 'InstantlyPackage', 'hey-reach-package', 'lemlist-package')
  AND ar."isActive" = true
  AND ar."actionConfig" IS NOT NULL
  AND (
    ar."actionConfig"->'retryConfig' IS NULL
    OR ar."actionConfig"->'retryConfig'->'retryableStatusCodes' IS NULL
    OR NOT (ar."actionConfig"->'retryConfig'->'retryableStatusCodes' @> '[429, 500, 502, 503, 504]'::jsonb)
    OR ar."actionConfig"->'retryConfig'->'retryableErrors' IS NULL
    OR ar."actionConfig"->'retryConfig'->'backoffMultiplier' IS NULL
    OR ar."actionConfig"->'retryConfig'->'retryOnNetworkError' IS NULL
  );
