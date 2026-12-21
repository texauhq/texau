-- The email finders mapped only success, email and provider, so a catch-all address
-- looked the same as a verified one. RichAPI returns the verification in result
-- (email_status valid/catch_all/..., verified, confidence); the phone finder returns
-- result.phone_status. Add those outputs where they are missing.

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = "outputParameterSchema" || '[
      {"name": "email_status", "type": "string", "optional": false, "outputPath": "$.result.email_status", "displayName": "Email Status", "dataSemanticType": "text"},
      {"name": "verified", "type": "boolean", "optional": true, "outputPath": "$.result.verified", "displayName": "Verified", "dataSemanticType": "boolean"},
      {"name": "confidence", "type": "number", "optional": true, "outputPath": "$.result.confidence", "displayName": "Confidence", "dataSemanticType": "number"}
    ]'::jsonb,
    "updatedAt" = now()
WHERE "actionKey" IN ('texau-email-finder-name-domain', 'texau-email-finder-linkedin')
  AND NOT "outputParameterSchema" @> '[{"name": "email_status"}]'::jsonb;

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = "outputParameterSchema" || '[
      {"name": "phone_status", "type": "string", "optional": false, "outputPath": "$.result.phone_status", "displayName": "Phone Status", "dataSemanticType": "text"}
    ]'::jsonb,
    "updatedAt" = now()
WHERE "actionKey" = 'texau-phone-finder'
  AND NOT "outputParameterSchema" @> '[{"name": "phone_status"}]'::jsonb;

-- RichAPI has no google_maps_reviews_scraper_sync endpoint any more ("Unknown API").
UPDATE public."ActionRegistry"
SET "isActive" = false, "updatedAt" = now()
WHERE "actionKey" = 'texau-google-maps-reviews-scraper-sync' AND "isActive";

-- post_keyword_search has no fromCompany input (it has mentionsCompany), and RichAPI
-- rejects unknown fields, so every run failed. Drop the field and its input.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}', ("actionConfig"->'body') - 'fromCompany'),
    "inputParameterSchema" = (
      SELECT coalesce(jsonb_agg(p), '[]'::jsonb)
      FROM jsonb_array_elements("inputParameterSchema") p
      WHERE p->>'name' <> 'from_company'),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-keyword-search'
  AND ("actionConfig"->'body') ? 'fromCompany';

-- email_verifier returns confidence, free_email, mx_found, smtp_valid and catch_all;
-- the old paths (score, webmail, mx_records, smtp_check, accept_all) never matched, so
-- those columns were always empty.
UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(CASE p->>'name'
          WHEN 'score'          THEN jsonb_set(p, '{outputPath}', '"$.result.confidence"')
          WHEN 'is_webmail'     THEN jsonb_set(p, '{outputPath}', '"$.result.free_email"')
          WHEN 'has_mx_records' THEN jsonb_set(p, '{outputPath}', '"$.result.mx_found"')
          WHEN 'is_smtp_valid'  THEN jsonb_set(p, '{outputPath}', '"$.result.smtp_valid"')
          WHEN 'is_accept_all'  THEN jsonb_set(p, '{outputPath}', '"$.result.catch_all"')
          ELSE p END ORDER BY ord)
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-verify-email'
  AND "outputParameterSchema" @> '[{"name": "is_smtp_valid", "outputPath": "$.result.smtp_check"}]'::jsonb;

-- post_details takes urn, not url ("Unknown input field(s): url" on every run).
-- Keep the input name so existing column mappings still resolve; send it as urn
-- and label it as the URN it has to be.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}',
      (("actionConfig"->'body') - 'url') || '{"urn": "{{url}}"}'::jsonb),
    "inputParameterSchema" = '[{"name": "url", "type": "string", "optional": false, "description": "LinkedIn post URN, e.g. urn:li:activity:7458532524865232896", "displayName": "Post URN", "dataSemanticType": "text"}]'::jsonb,
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-details'
  AND ("actionConfig"->'body') ? 'url';
