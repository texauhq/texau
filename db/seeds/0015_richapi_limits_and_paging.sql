-- Leave limits unset for saved columns. The worker caps the accumulated rows
-- and only shrinks a request when the provider supports a variable page size.
UPDATE public."ActionRegistry" a
SET "inputParameterSchema" = a."inputParameterSchema" || jsonb_build_array(
      '{"name":"limit","type":"number","pattern":"^[1-9]\\d*$","optional":true,"displayName":"Limit","dataSemanticType":"number"}'::jsonb
      || jsonb_build_object('description', CASE WHEN a."actionKey" = 'texau-search-bing'
        THEN 'Total results to save across pages. TexAu requests 50 results per page, even for a smaller limit.'
        ELSE 'Total results to request across all pages.' END)),
    "updatedAt" = now()
WHERE a."organizationId" IS NULL
  AND a."actionKey" IN ('texau-profile-comments', 'texau-profile-reactions', 'texau-post-reactions', 'texau-search-bing')
  AND NOT EXISTS (
    SELECT 1 FROM jsonb_array_elements(a."inputParameterSchema") AS field
    WHERE field->>'name' = 'limit'
  );

-- Show the distinction at the input where users choose a limit. Preserve
-- the existing required flags, defaults, transforms and parameter order.
WITH changes(key, param, patch) AS (
  VALUES
    ('texau-directory-yellowpages', 'page', '{"type":"number","dataSemanticType":"number","pattern":"^[1-9]\\d*$","description":"Page number, starting at 1."}'::jsonb),
    ('texau-linkedin-job-search', 'limit', '{"description":"Total jobs to save. RichAPI may charge for a full page of 25 jobs even if you save fewer."}'::jsonb),
    ('texau-linkedin-company-employees-search', 'limit', '{"description":"Total profiles to save. RichAPI may charge for a full page of 10 profiles even if you save fewer."}'::jsonb),
    ('texau-post-keyword-search', 'limit', '{"description":"Total posts to save. TexAu requests 50 posts per page, even for a smaller limit."}'::jsonb),
    ('texau-post-comments', 'limit', '{"description":"Total comments to request across all pages."}'::jsonb),
    ('texau-profile-posts', 'limit', '{"description":"Total posts to request across all pages."}'::jsonb)
)
UPDATE public."ActionRegistry" a
SET "inputParameterSchema" = (
      SELECT jsonb_agg(CASE WHEN field->>'name' = c.param THEN field || c.patch ELSE field END ORDER BY ordinal)
      FROM jsonb_array_elements(a."inputParameterSchema") WITH ORDINALITY AS fields(field, ordinal)
    ),
    "updatedAt" = now()
FROM changes c
WHERE a."organizationId" IS NULL AND a."actionKey" = c.key
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(a."inputParameterSchema") AS field
    WHERE field->>'name' = c.param AND NOT (field @> c.patch)
  );
