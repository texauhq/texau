-- RichAPI website actions reject a bare domain ("stripe.com") with
-- "url must be a valid HTTP or HTTPS URL". Several templates feed a domain column
-- into these inputs, so the columns failed on every row.
-- Give the url input the same transform texau-web-pixels and texau-get-web-meta-tags
-- already use: strip any scheme, then add https://.
-- Fresh installs receive the same change from db/seeds/0005_action_registry.sql.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'url' AND NOT (elem ? 'transform') THEN
            elem || jsonb_build_object('transform', jsonb_build_array(
              jsonb_build_object('function', 'REPLACE_ALL(''https://'','''')'),
              jsonb_build_object('function', 'REPLACE_ALL(''http://'','''')'),
              jsonb_build_object('function', 'CONCATLEFT(''https://'')')
            ))
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" IN (
        'texau-web-tech-stack',
        'texau-website-intelligence-stringified',
        'texau-web-scrape',
        'texau-web-emails',
        'texau-web-social-links',
        'texau-get-web-json-ld'
      )
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
        SELECT 1 FROM jsonb_array_elements("inputParameterSchema") e
        WHERE e->>'name' = 'url' AND NOT (e ? 'transform')
      );

-- texau-profile-posts sent "size" and "useCache"; RichAPI now rejects unknown fields
-- ("Unknown input field(s): size, useCache"), so the column failed on every row.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}', ("actionConfig"->'body') - 'size' - 'useCache'),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-profile-posts'
  AND ("actionConfig"->'body') ?| ARRAY['size', 'useCache'];

-- texau-post-comments sent "page" and "size"; RichAPI accepts urn, type, limit and
-- paginationToken only. Page through it with the cursor, the same way as texau-profile-posts.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('body', (("actionConfig"->'body') - 'page' - 'size') || '{"paginationToken": "{{cursor}}"}'::jsonb)
      || jsonb_build_object('pagination', '{"type": "cursor", "max_count": 2500, "page_size": 50, "next_value_path": "$.paginationToken"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-comments'
  AND ("actionConfig"->'body') ?| ARRAY['page', 'size'];

-- web-traffic-seo-intelligence-enrichment :: seo_scorecard put the whole sitemap into the
-- AI prompt. One sitemap (stripe.com) is over 600,000 characters, above the 500,000 limit,
-- so the column failed with "AI prompt input is too large". The sitemap stays in its own
-- column; the summary uses the meta tags and the website intelligence report.
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'seo_scorecard'
          THEN jsonb_set(
            elem,
            '{column_config,prompt_config,user_prompt}',
            to_jsonb('Audit {{clean_domain}} using its meta tags ({{meta_tags}}) and website intelligence ({{website_intel}}). Return a concise SEO score (1-10) and top 3 quick-win recommendations.'::text),
            false
          )
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'web-traffic-seo-intelligence-enrichment'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' = 'seo_scorecard'
      AND e#>>'{column_config,prompt_config,user_prompt}' LIKE '%{{sitemap_urls}}%'
  );

-- Request bodies that referenced a placeholder no input fills. The engine sent the
-- literal text ("{{picture}}") to the vendor.
-- lemlist: no picture or timezone input exists, so drop both fields.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}', ("actionConfig"->'body') - 'picture' - 'timezone'),
    "updatedAt" = now()
WHERE "actionKey" = 'lemlist-create-lead-in-campaign'
  AND ("actionConfig"->'body') ?| ARRAY['picture', 'timezone'];

-- HubSpot create company: the name came from {{unique_name}}; the input is company_name.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body,properties,name}', '"{{company_name}}"'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'hubspot-create-company'
  AND "actionConfig"#>>'{body,properties,name}' = '{{unique_name}}';

-- Zoho update lead: Owner had no input (Zoho also wants an object there, not text).
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body,data,0}', ("actionConfig"#>'{body,data,0}') - 'Owner'),
    "updatedAt" = now()
WHERE "actionKey" = 'zoho-update-lead'
  AND ("actionConfig"#>'{body,data,0}') ? 'Owner';

-- texau-post-comments: RichAPI accepts only "urn:li:activity:<id>" (or ugcPost/share),
-- but the template input is "LinkedIn Post URL". Turn the two pasted URL forms
-- (".../feed/update/urn:li:activity:<id>" and ".../posts/<slug>-activity-<id>-<code>")
-- into the URN.
-- texau-linkedin-company-employees-search: job search returns company links that end
-- in "/life", which RichAPI rejects ("company_url must be a valid LinkedIn company URL").
UPDATE public."ActionRegistry" r
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE WHEN elem->>'name' = v.input THEN elem || jsonb_build_object('transform', v.chain) ELSE elem END
        ORDER BY ord
      )
      FROM jsonb_array_elements(r."inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = now()
FROM (VALUES
  ('texau-post-comments', 'urn', '[
     {"function": "REMOVEAFTER(''?'')"},
     {"function": "REMOVEBEFORE(''activity-'')"},
     {"function": "REPLACE_ALL(''activity-'',''urn:li:activity:'')"},
     {"function": "REMOVEBEFORE(''urn:li:'')"},
     {"function": "REMOVEAFTER(''-'')"},
     {"function": "REMOVEAFTER(''/'')"}
   ]'::jsonb),
  ('texau-linkedin-company-employees-search', 'company_linkedin_url', '[
     {"function": "CONCATRIGHT(''|'')"},
     {"function": "REPLACE_ALL(''/life|'','''')"},
     {"function": "REPLACE_ALL(''/|'','''')"},
     {"function": "REPLACE_ALL(''|'','''')"}
   ]'::jsonb)
) AS v(action_key, input, chain)
WHERE r."actionKey" = v.action_key
  AND jsonb_typeof(r."inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(r."inputParameterSchema") e
    WHERE e->>'name' = v.input AND NOT (e ? 'transform')
  );

-- streamline-multi-threading-gong-sales-calls :: stakeholders feeds full_name of the
-- LinkedIn URL finder, but the prompt asked for name, role and reasoning, so the finder
-- searched for a whole paragraph and found nothing. Ask for the name only.
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'stakeholders'
          THEN jsonb_set(
            elem,
            '{column_config,prompt_config,user_prompt}',
            to_jsonb('From the Gong transcript ({{call_transcript}}) for {{company_name}}, identify the key stakeholder mentioned who was not on the call. Return only their full name, with no other text. If no one is named, return an empty response.'::text),
            false
          )
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'streamline-multi-threading-gong-sales-calls'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' = 'stakeholders'
      AND e#>>'{column_config,prompt_config,user_prompt}' LIKE '%why they matter%'
  );

-- Google Sheets "values" is a list of rows. Mark it, so the engine sends a text column
-- as [["text"]] instead of a plain string that Sheets rejects with a 400.
UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE WHEN elem->>'name' = 'values' THEN elem || '{"array_depth": 2}'::jsonb ELSE elem END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('google-sheets-append-rows', 'google-sheets-update-range')
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements("inputParameterSchema") e
    WHERE e->>'name' = 'values' AND NOT (e ? 'array_depth')
  );
