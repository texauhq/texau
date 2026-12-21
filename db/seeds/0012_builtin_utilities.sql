-- Keep existing action IDs, request mappings and output paths when switching providers.
UPDATE public."ActionRegistry" AS a
SET type = 'custom_function',
    "packageId" = '019ab53b-65de-79c0-afee-72370da6de1b',
    "actionConfig" = a."actionConfig" || jsonb_build_object(
      'url', utility.endpoint,
      'method', 'POST',
      'headers', '{"Content-Type":"application/json"}'::jsonb
    ),
    "actionLabels" = a."actionLabels" || '{"requiresApiKey":false}'::jsonb,
    "updatedAt" = now()
FROM (VALUES
  ('texau-count-occurrences', 'http://backend:8080/api/v1/custom-functions/count-occurrences'),
  ('texau-format-datetime', 'http://backend:8080/api/v1/custom-functions/format-date-time'),
  ('texau-normalize-list', 'http://backend:8080/api/v1/custom-functions/normalize-deduplicate-list'),
  ('texau-remove-whitespace', 'http://backend:8080/api/v1/custom-functions/remove-extra-whitespace')
) AS utility(key, endpoint)
WHERE a."actionKey" = utility.key
  AND a."organizationId" IS NULL
  -- Also match rows this seed already moved, so a later edit to it reaches them.
  AND a."packageId" IN ('019d3d64-059c-73b0-8b6a-2db299b4a009', '019ab53b-65de-79c0-afee-72370da6de1b');
