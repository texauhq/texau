-- Catalog copy fixes from the 2026-12-03 UI review.
-- Integrations page: "Hubspot" misspelled, thin descriptions, Reply.io tagged CRM and
-- Smartlead tagged Enrichment. Enrichment catalog: "Linkedin" spelling, an internal
-- endpoint name in a description, and one action with no icon.
--
-- Each UPDATE only touches the known old value, so an operator's own edit is kept.
-- A fresh database has no rows yet; seeds 0004 and 0005 carry the new values.
-- The backend caches packages in Redis (packageid:<id>) for an hour.
UPDATE public."ActionPackage" SET "displayName" = 'HubSpot', description = 'Read, create and update HubSpot contacts and companies.', "updatedAt" = now()
WHERE "packageKey" = 'HubspotPackage' AND "displayName" = 'Hubspot';

UPDATE public."ActionPackage" SET description = 'Read and update Pipedrive persons, organizations and deals.', "updatedAt" = now()
WHERE "packageKey" = 'PipedrivePackage' AND description = 'Pipedrive CRM API';

UPDATE public."ActionPackage" SET description = 'Add leads to Instantly email campaigns.', "updatedAt" = now()
WHERE "packageKey" = 'InstantlyPackage' AND description = 'Email outreach and automation platform';

UPDATE public."ActionPackage" SET categories = '{automation,integration}', "updatedAt" = now()
WHERE "packageKey" = 'reply-io-package' AND categories = '{crm}';

UPDATE public."ActionPackage" SET categories = '{automation,integration}', "updatedAt" = now()
WHERE "packageKey" = 'SmartleadPackage' AND categories = '{enrichment,automation,integration}';

UPDATE public."ActionRegistry" SET "displayName" = replace("displayName", 'Linkedin', 'LinkedIn'), "updatedAt" = now()
WHERE "displayName" LIKE '%Linkedin%';

UPDATE public."ActionRegistry" SET description = replace(description, ' using the TexAu V3 Web Meta Tags endpoint', ''), "updatedAt" = now()
WHERE description LIKE '% using the TexAu V3 Web Meta Tags endpoint%';

UPDATE public."ActionRegistry" SET "iconUrl" = 'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/logo_texau_v3_alt_icon.svg', "updatedAt" = now()
WHERE "actionKey" = 'texau-get-web-meta-tags' AND "iconUrl" IS NULL;
