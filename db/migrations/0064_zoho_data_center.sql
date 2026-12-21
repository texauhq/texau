-- Zoho CRM: support every Zoho data center, not only India.
-- Authorize on accounts.zoho.com (Zoho redirects to the user's DC for multi-DC clients); the
-- callback's accounts-server and the token reply's api_domain are stored on the connection.
-- Connections made before this migration have no stored domain and default to India in code.
-- Idempotent: safe to run more than once.

-- 1. Package OAuth endpoints + multi-DC flag.
UPDATE public."ActionPackage"
SET
  "authConfig" = jsonb_set(
    "authConfig"::jsonb || '{"multiDataCenter": true}'::jsonb,
    '{endpoints}',
    '{"auth": "https://accounts.zoho.com/oauth/v2/auth?access_type=offline&prompt=consent&response_type=code", "token": "https://accounts.zoho.com/oauth/v2/token", "revoke": "https://accounts.zoho.com/oauth/v2/token/revoke"}'::jsonb,
    true
  ),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "packageKey" = 'zoho-crm-package';

-- 2. Action URLs use the connection's API domain instead of the hard-coded India host.
UPDATE public."ActionRegistry" ar
SET
  "actionConfig" = replace(ar."actionConfig"::text, 'https://www.zohoapis.in', '{{zoho_api_domain}}')::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
FROM public."ActionPackage" ap
WHERE ar."packageId" = ap.id
  AND ap."packageKey" = 'zoho-crm-package'
  AND ar."actionConfig"::text LIKE '%https://www.zohoapis.in%';
