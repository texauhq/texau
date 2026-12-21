-- Migration 0071: Logos for integrations that had none.
-- Files come from thesvg.org (MIT) and live in web/apps/app/public/assets/packages/.
-- Self-host maps the bucket URL to /assets/... (resolveAssetUrl in web/apps/app/lib/publicUrls.ts).

WITH icons(key, url) AS (VALUES
    ('ai-ark',                'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/logo_texau_v3_alt_icon.svg'),
    ('attio-package',         'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/attio.svg'),
    ('gong-package',          'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/gong.svg'),
    ('google-docs-package',   'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/google-docs.svg'),
    ('google-sheets-package', 'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/google-sheets.svg'),
    ('openrouter',            'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/openrouter.svg'),
    ('salesforce-package',    'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/salesforce.svg'),
    ('serpapi-package',       'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/serpapi.svg'),
    ('slack-package',         'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/slack.svg')
), pkg AS (
    UPDATE "ActionPackage" p
    SET "iconUrl" = icons.url, "updatedAt" = CURRENT_TIMESTAMP
    FROM icons
    WHERE p."packageKey" = icons.key
      AND (p."iconUrl" IS NULL OR p."iconUrl" LIKE 'https://logos-api.apistemic.com/%')
    RETURNING p.id
)
UPDATE "ActionRegistry" r
SET "iconUrl" = icons.url
FROM "ActionPackage" p
JOIN icons ON icons.key = p."packageKey"
WHERE r."packageId" = p.id
  AND r."iconUrl" IS NULL;

-- The Versium action showed the Snov.io logo. Use the package logo instead.
UPDATE "ActionRegistry" r
SET "iconUrl" = p."iconUrl"
FROM "ActionPackage" p
WHERE r."packageId" = p.id
  AND p."packageKey" = 'VersiumPackage'
  AND r."iconUrl" LIKE '%/packages/snov-io.svg';
