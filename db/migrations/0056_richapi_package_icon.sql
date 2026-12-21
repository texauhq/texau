-- The RichAPI connect package had no icon, so the key list showed a letter.
UPDATE public."ActionPackage"
SET "iconUrl" = 'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/richapi.svg'
WHERE "packageKey" = 'richapi' AND "iconUrl" IS NULL;
