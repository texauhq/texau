-- The PageSpeed template fails without a Google API key; turn it off for the OSS launch.
UPDATE public."TableTemplate"
SET "isActive" = false,
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'ecom-seo-ads-prospecting-pagespeed-http'
  AND "isSystemTemplate" = true;
