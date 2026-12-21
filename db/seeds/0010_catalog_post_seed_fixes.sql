-- 0010_catalog_post_seed_fixes.sql
--
-- Re-applies idempotent post-seed catalog UPDATE fixes on ActionPackage,
-- ActionRegistry, and AIModel (from migrations 0009..0047) after db/seeds/0003..0005
-- run, so fresh databases (where scripts/db/migrate.sh runs migrations before seeds)
-- converge identically to upgraded databases. Hand-written; idempotent.

-- =============================================================================
-- From 0009_richapi_key_check_endpoint.sql
-- =============================================================================

UPDATE public."ActionPackage"
SET "testConfig" = jsonb_set("testConfig", '{endpoint}', '"https://api.richapi.ai/api/v1/usage/allowance"'),
    "updatedAt" = now()
WHERE "packageKey" = 'richapi'
  AND "testConfig"->>'endpoint' = 'https://api.richapi.ai/me?consumer=texau';

-- =============================================================================
-- From 0012_catalog_copy_cleanup.sql
-- =============================================================================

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

-- =============================================================================
-- From 0015_heyreach_choices_fix.sql
-- =============================================================================

UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
  SELECT jsonb_agg(
    CASE
      WHEN elem->>'name' = 'campaign_id' AND elem->'selectConfig'->>'valuePath' = 'campaign_ids'
      THEN jsonb_set(
        CASE
          WHEN elem->'selectConfig'->>'labelPath' = 'campaign_names'
          THEN jsonb_set(elem, '{selectConfig,labelPath}', '"campaign_name"'::jsonb)
          ELSE elem
        END,
        '{selectConfig,valuePath}',
        '"campaign_id"'::jsonb
      )
      WHEN elem->>'name' = 'campaign_id' AND elem->'selectConfig'->>'labelPath' = 'campaign_names'
      THEN jsonb_set(elem, '{selectConfig,labelPath}', '"campaign_name"'::jsonb)
      ELSE elem
    END
    ORDER BY ord
  )
  FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
),
"updatedAt" = now()
WHERE "actionKey" IN ('heyreach-get-leads-from-campaign', 'heyreach-add-leads-to-campaign')
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'campaign_id'
      AND (
        e->'selectConfig'->>'labelPath' = 'campaign_names'
        OR e->'selectConfig'->>'valuePath' = 'campaign_ids'
      )
  );

-- =============================================================================
-- From 0017_ai_ark_lead_search.sql
-- =============================================================================

UPDATE public."ActionRegistry"
SET
  "packageId" = '019e0001-0000-7000-8000-000000000001',
  "displayName" = 'Lead Search',
  description = 'Search 400M+ B2B decision-makers by job title, location, seniority, company, industry, and keywords using your own AI Ark API key.',
  "ragDescription" = 'The texau-lead-search action searches AI Ark''s B2B database of 400M+ person profiles and 70M+ companies using user-friendly contact and account filters including job title, location, seniority level, company name, company domain, industry, keywords, and result limit. It executes via the user''s own AI Ark API key (0 TexAu credits charged) with zero-based pagination and returns structured lead profile and company fields such as LinkedIn URL, full name, first name, last name, job title, headline, location, company name, domain, website, and seniority.',
  "dataSemanticType" = '{text,url}',
  "iconUrl" = NULL,
  categories = '{integration,enrichment}',
  "outputsMultipleResults" = true,
  "actionConfig" = '{"url": "https://api.ai-ark.com/api/developer-portal/v1/people", "body": {"page": "{{page}}", "size": "{{limit}}", "account": {"name": {"any": {"include": {"mode": "SMART", "content": ["{{company_name}}"]}}}, "domain": {"any": {"include": ["{{company_domain}}"]}}, "keyword": {"any": {"include": {"content": ["{{keywords}}"], "sources": [{"mode": "SMART", "source": "DESCRIPTION"}, {"mode": "SMART", "source": "SEO"}, {"mode": "SMART", "source": "INDUSTRY"}]}}}, "industries": {"any": {"include": {"mode": "SMART", "content": ["{{industry}}"]}}}}, "contact": {"location": {"any": {"include": ["{{location}}"]}}, "seniority": {"any": {"include": ["{{seniority}}"]}}, "experience": {"current": {"title": {"any": {"include": {"mode": "SMART", "content": ["{{title}}"]}}}}}}}, "method": "POST", "headers": {"Accept": "application/json", "Content-Type": "application/json"}, "pagination": {"type": "page", "max_count": 1000, "page_size": 25, "zero_based_index": true}, "retryConfig": {"maxRetries": 3, "retryDelay": 1000, "retryBackoff": "exponential", "maxRetryDelay": 10000, "retryableErrors": ["ECONNRESET", "ETIMEDOUT", "ENOTFOUND"], "backoffMultiplier": 2, "retryOnNetworkError": true, "retryableStatusCodes": [429, 500, 502, 503, 504]}}'::jsonb,
  "inputParameterSchema" = '[{"name": "title", "type": "string", "optional": false, "splitOnComma": true, "description": "Job titles to search for (comma-separated for multiple, e.g. CTO, VP Engineering).", "displayName": "Job Title", "dataSemanticType": "jobTitle"}, {"name": "limit", "type": "number", "optional": false, "description": "Maximum number of leads to retrieve (up to 1000).", "displayName": "Max Results", "defaultValue": 25, "dataSemanticType": "number"}, {"name": "location", "type": "string", "optional": true, "splitOnComma": true, "description": "Person locations such as country, state, or city (comma-separated, e.g. United States, Germany).", "displayName": "Location", "dataSemanticType": "text"}, {"name": "seniority", "type": "string", "optional": true, "splitOnComma": true, "description": "Seniority levels (comma-separated: founder, owner, partner, c_suite, vp, director, head, manager, senior, mid_level, entry, intern).", "displayName": "Seniority", "dataSemanticType": "text"}, {"name": "company_name", "type": "string", "optional": true, "splitOnComma": true, "description": "Current company names (comma-separated).", "displayName": "Company Name", "dataSemanticType": "companyName"}, {"name": "company_domain", "type": "string", "optional": true, "splitOnComma": true, "description": "Company website domains (comma-separated, e.g. stripe.com, openai.com).", "displayName": "Company Domain", "dataSemanticType": "companyDomain"}, {"name": "industry", "type": "string", "optional": true, "splitOnComma": true, "description": "Company industries (comma-separated, e.g. software development, financial services).", "displayName": "Industry", "dataSemanticType": "companyIndustry"}, {"name": "keywords", "type": "string", "optional": true, "splitOnComma": true, "description": "Company keywords matched across description, SEO, and industry (comma-separated).", "displayName": "Keywords", "dataSemanticType": "text"}]'::jsonb,
  "outputParameterSchema" = '[{"name": "linkedin_url", "type": "string", "optional": false, "outputPath": "$.content[*].link.linkedin", "displayName": "LinkedIn URL", "dataSemanticType": "url"}, {"name": "full_name", "type": "string", "optional": true, "outputPath": "$.content[*].profile.full_name", "displayName": "Full Name", "dataSemanticType": "fullName"}, {"name": "first_name", "type": "string", "optional": true, "outputPath": "$.content[*].profile.first_name", "displayName": "First Name", "dataSemanticType": "firstName"}, {"name": "last_name", "type": "string", "optional": true, "outputPath": "$.content[*].profile.last_name", "displayName": "Last Name", "dataSemanticType": "lastName"}, {"name": "job_title", "type": "string", "optional": true, "outputPath": "$.content[*].profile.title", "displayName": "Job Title", "dataSemanticType": "jobTitle"}, {"name": "company_name", "type": "string", "optional": true, "outputPath": "$.content[*].company.summary.name", "displayName": "Company Name", "dataSemanticType": "companyName"}, {"name": "location", "type": "string", "optional": true, "outputPath": "$.content[*].location.default", "displayName": "Location", "dataSemanticType": "text"}, {"name": "headline", "type": "string", "optional": true, "outputPath": "$.content[*].profile.headline", "displayName": "Headline", "dataSemanticType": "text"}, {"name": "company_domain", "type": "string", "optional": true, "outputPath": "$.content[*].company.link.domain", "displayName": "Company Domain", "dataSemanticType": "text"}, {"name": "company_website", "type": "string", "optional": true, "outputPath": "$.content[*].company.link.website", "displayName": "Company Website", "dataSemanticType": "url"}, {"name": "seniority", "type": "string", "optional": true, "outputPath": "$.content[*].department.seniority", "displayName": "Seniority", "dataSemanticType": "text"}]'::jsonb,
  "pricingConfig" = '{"credits": {"basic": 0, "success_only": false}, "rate_limit_per_day": 10000, "rate_limit_per_minute": 300}'::jsonb,
  "actionLabels" = '{"tags": ["AI Ark", "LinkedIn", "Search", "Leads", "People Search"], "type": "Extract Data", "isNew": true, "direction": "incoming", "isPopular": true, "categories": ["Enrichment", "Search", "Leads"], "requiresApiKey": true, "isProcessorMultiOutput": true}'::jsonb,
  "updatedAt" = now()
WHERE id = '019df74c-bcc3-71f0-af88-76b0b0d96ddb'
  AND (
    "packageId" IS DISTINCT FROM '019e0001-0000-7000-8000-000000000001'
    OR "outputsMultipleResults" IS DISTINCT FROM true
    OR categories IS DISTINCT FROM '{integration,enrichment}'
    OR "actionConfig"->>'url' IS DISTINCT FROM 'https://api.ai-ark.com/api/developer-portal/v1/people'
  );

-- =============================================================================
-- From 0018_ws3_lemlist_and_seed_hygiene.sql
-- =============================================================================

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

UPDATE public."ActionPackage"
SET
  "isActive" = false,
  "updatedAt" = now()
WHERE "packageKey" = 'ApifyPackage'
  AND "isActive" IS DISTINCT FROM false;

UPDATE public."ActionPackage"
SET
  "isActive" = true,
  "updatedAt" = now()
WHERE "packageKey" = 'CustomFunctionsPackage'
  AND "isActive" IS DISTINCT FROM true;

UPDATE public."ActionPackage"
SET
  "testConfig" = '{"method": "GET", "endpoint": "https://api.heyreach.io/api/public/auth/CheckApiKey", "headers": {"X-API-KEY": "{api_key}"}}'::jsonb,
  "updatedAt" = now()
WHERE "packageKey" = 'hey-reach-package'
  AND (
    "testConfig"->>'endpoint' IS DISTINCT FROM 'https://api.heyreach.io/api/public/auth/CheckApiKey'
    OR "testConfig"->>'method' IS DISTINCT FROM 'GET'
  );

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

-- =============================================================================
-- From 0020_ws2_native_intercom_and_sheets.sql
-- =============================================================================

UPDATE public."ActionPackage"
SET
  description = 'Connect to Intercom to search and update contacts, add contact notes, read conversations, and apply tags.',
  "testConfig" = '{"method": "GET", "endpoint": "https://api.intercom.io/me", "headers": {"Accept": "application/json", "Authorization": "Bearer {api_key}", "Intercom-Version": "2.14"}}'::jsonb,
  "authConfig" = '{"type": "bearer_token", "fields": [{"name": "Authorization", "type": "password", "label": "Access Token", "required": true, "placement": "header", "description": "Create an Intercom Access Token in the Developer Hub under Your App → Configure → Authentication.", "placeholder": "Enter your Intercom Access Token"}], "oauth2": {"client": {"idEnv": "INTERCOM_CLIENT_ID", "secretEnv": "INTERCOM_CLIENT_SECRET"}, "endpoints": {"auth": "https://app.intercom.com/oauth", "token": "https://api.intercom.io/auth/eagle/token"}, "scopes": []}}'::jsonb,
  "isActive" = true,
  "isSystemPackage" = true,
  "updatedAt" = now()
WHERE "packageKey" = 'IntercomPackage'
  AND (
    "isActive" IS DISTINCT FROM true
    OR "isSystemPackage" IS DISTINCT FROM true
    OR "testConfig"->>'endpoint' IS DISTINCT FROM 'https://api.intercom.io/me'
    OR "authConfig"->>'type' IS DISTINCT FROM 'bearer_token'
  );

-- =============================================================================
-- From 0025_fix_salesforce_batch_upsert_config_drop_cell_trigger.sql
-- =============================================================================

UPDATE public."ActionRegistry"
SET
  "actionConfig" = ("actionConfig" - 'executionMode' - 'proxy') || jsonb_build_object(
    'mode', 'proxy',
    'endpoint', "actionConfig"#>>'{proxy,endpoint}',
    'method', "actionConfig"#>>'{proxy,method}',
    'headers', COALESCE("actionConfig"#>'{proxy,headers}', '{}'::jsonb),
    'body', COALESCE("actionConfig"#>'{proxy,body}', '{}'::jsonb)
  ),
  "updatedAt" = now()
WHERE "actionKey" = 'salesforce-batch-upsert'
  AND "actionConfig" ? 'proxy';

-- =============================================================================
-- From 0028_richapi_finder_fields.sql
-- =============================================================================

UPDATE public."ActionRegistry"
SET "actionConfig" = replace("actionConfig"::text, '"company": "{{company}}"', '"company_name": "{{company}}"')::jsonb,
    "updatedAt" = CURRENT_TIMESTAMP
WHERE id IN ('019dde20-d7b3-70f5-b9d0-67e9d065a885', '019dde1c-c8b0-7683-840d-f80c5ad6d6db')
  AND "actionConfig"::text LIKE '%"company": "{{company}}"%';

UPDATE public."ActionRegistry"
SET "actionConfig" = replace("actionConfig"::text, '"email": "{{email}}", "company": "{{company}}"', '"domain": "{{company}}"')::jsonb,
    "inputParameterSchema" = replace("inputParameterSchema"::text,
      '{"name": "company", "type": "string", "optional": true, "displayName": "Company", "dataSemanticType": "text"}, {"name": "email", "type": "string", "optional": true, "displayName": "Email", "dataSemanticType": "email"}, ',
      '{"name": "company", "type": "string", "optional": true, "displayName": "Company Domain", "dataSemanticType": "companyDomain"}, ')::jsonb,
    "updatedAt" = CURRENT_TIMESTAMP
WHERE id = '019dde5b-eb03-7a2f-bd08-b33164935f74'
  AND "actionConfig"::text LIKE '%"email": "{{email}}", "company": "{{company}}"%';

-- =============================================================================
-- From 0030_template_qa_action_and_template_fixes.sql (ActionRegistry updates)
-- =============================================================================

UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'limit' THEN
            CASE
              WHEN "actionKey" = 'texau-profile-posts' AND NOT (elem ? 'defaultValue') THEN
                jsonb_set(
                  jsonb_set(elem, '{pattern}', to_jsonb('^[1-9]\d*$'::text), true),
                  '{defaultValue}', '50'::jsonb, true
                )
              ELSE
                jsonb_set(elem, '{pattern}', to_jsonb('^[1-9]\d*$'::text), true)
            END
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN (
    'texau-post-keyword-search',
    'texau-profile-posts',
    'texau-post-comments',
    'zoho-search-leads',
    'zoho-search-accounts',
    'zoho-search-contacts',
    'zoho-get-leads',
    'gohighlevel-search-contacts',
    'zoho-crm-list-contacts',
    'zoho-get-deals',
    'zoho-get-accounts',
    'zoho-search-deals'
  )
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'limit'
      AND (
        e->>'pattern' IS DISTINCT FROM '^[1-9]\d*$'
        OR ("actionKey" = 'texau-profile-posts' AND NOT (e ? 'defaultValue'))
      )
  );

UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'url' THEN
            jsonb_set(
              elem,
              '{pattern}',
              to_jsonb('^(https?:\/\/)?([a-zA-Z0-9-]+\.)+[a-zA-Z]{2,}(\/.*)?$'::text),
              true
            )
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE id IN (
    '019d4331-4a37-7305-87ad-ed29ecb50148',
    '019d3d87-d114-77a4-b510-10cb810d8f17'
  )
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'url'
      AND e->>'pattern' IS DISTINCT FROM '^(https?:\/\/)?([a-zA-Z0-9-]+\.)+[a-zA-Z]{2,}(\/.*)?$'
  );

UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'name' = 'messy_url' THEN elem - 'pattern'
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'custom-clean-domain'
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements("inputParameterSchema") AS e
    WHERE e->>'name' = 'messy_url'
      AND e ? 'pattern'
  );

-- =============================================================================
-- From 0031_template_live_run_fixes.sql (ActionRegistry updates)
-- =============================================================================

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

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}', ("actionConfig"->'body') - 'size' - 'useCache'),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-profile-posts'
  AND ("actionConfig"->'body') ?| ARRAY['size', 'useCache'];

UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('body', (("actionConfig"->'body') - 'page' - 'size') || '{"paginationToken": "{{cursor}}"}'::jsonb)
      || jsonb_build_object('pagination', '{"type": "cursor", "max_count": 2500, "page_size": 50, "next_value_path": "$.paginationToken"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-comments'
  AND ("actionConfig"->'body') ?| ARRAY['page', 'size'];

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}', ("actionConfig"->'body') - 'picture' - 'timezone'),
    "updatedAt" = now()
WHERE "actionKey" = 'lemlist-create-lead-in-campaign'
  AND ("actionConfig"->'body') ?| ARRAY['picture', 'timezone'];

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body,properties,name}', '"{{company_name}}"'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'hubspot-create-company'
  AND "actionConfig"#>>'{body,properties,name}' = '{{unique_name}}';

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body,data,0}', ("actionConfig"#>'{body,data,0}') - 'Owner'),
    "updatedAt" = now()
WHERE "actionKey" = 'zoho-update-lead'
  AND ("actionConfig"#>'{body,data,0}') ? 'Owner';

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

-- =============================================================================
-- From 0038_replace_retired_openrouter_models.sql (AIModel updates)
-- =============================================================================

UPDATE public."AIModel" SET
  name = 'Claude Sonnet 4.6 (via OpenRouter)',
  "modelKey" = 'anthropic/claude-sonnet-4.6',
  description = 'Anthropic Claude Sonnet 4.6 accessed via OpenRouter.',
  "maxTokens" = 1000000,
  "maxInputCharacter" = 4000000,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE id = 'b1a2c3d4-e5f6-7890-abcd-600000000003' AND "modelKey" = 'anthropic/claude-3.5-sonnet';

UPDATE public."AIModel" SET
  name = 'Gemini 3.5 Flash (via OpenRouter)',
  "modelKey" = 'google/gemini-3.5-flash',
  description = 'Google Gemini 3.5 Flash accessed via OpenRouter.',
  "creditCostEstimate" = 5,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE id = 'b1a2c3d4-e5f6-7890-abcd-600000000004' AND "modelKey" = 'google/gemini-2.0-flash-001';

-- =============================================================================
-- From 0040_fix_linkedin_activity_actions.sql
-- =============================================================================

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}',
      (("actionConfig"->'body') - 'paginationToken') || '{"pagination_token": "{{cursor}}"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-profile-posts'
  AND ("actionConfig"->'body') ? 'paginationToken';

UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('body', ("actionConfig"->'body') || '{"limit": "{{limit}}", "pagination_token": "{{cursor}}"}'::jsonb)
      || jsonb_build_object('pagination', '{"type": "cursor", "max_count": 1000, "page_size": 50, "next_value_path": "$.paginationToken"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" IN ('texau-profile-comments', 'texau-profile-reactions')
  AND NOT (("actionConfig"->'body') ? 'limit');

UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('body', ("actionConfig"->'body') || '{"limit": "{{limit}}", "paginationToken": "{{cursor}}"}'::jsonb)
      || jsonb_build_object('pagination', '{"type": "cursor", "max_count": 2500, "page_size": 50, "next_value_path": "$.paginationToken"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-reactions'
  AND NOT (("actionConfig"->'body') ? 'limit');

-- =============================================================================
-- From 0041_richapi_action_fixes.sql
-- =============================================================================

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

UPDATE public."ActionRegistry"
SET "isActive" = false, "updatedAt" = now()
WHERE "actionKey" = 'texau-google-maps-reviews-scraper-sync' AND "isActive";

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}', ("actionConfig"->'body') - 'fromCompany'),
    "inputParameterSchema" = (
      SELECT coalesce(jsonb_agg(p), '[]'::jsonb)
      FROM jsonb_array_elements("inputParameterSchema") p
      WHERE p->>'name' <> 'from_company'),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-keyword-search'
  AND ("actionConfig"->'body') ? 'fromCompany';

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

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}',
      (("actionConfig"->'body') - 'url') || '{"urn": "{{url}}"}'::jsonb),
    "inputParameterSchema" = '[{"name": "url", "type": "string", "optional": false, "description": "LinkedIn post URN, e.g. urn:li:activity:7458532524865232896", "displayName": "Post URN", "dataSemanticType": "text"}]'::jsonb,
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-details'
  AND ("actionConfig"->'body') ? 'url';

-- =============================================================================
-- From 0047_catalog_qa_fixes.sql
-- =============================================================================

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'raw_response' THEN jsonb_set(p, '{outputPath}', '"$"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'heyreach-add-leads-to-campaign'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND "outputParameterSchema" @> '[{"name": "raw_response", "outputPath": "$."}]'::jsonb;

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'approval_state' THEN jsonb_set(p, '{outputPath}', '"$..data[0].details[''$approval_state'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'zoho-create-account'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND "outputParameterSchema" @> '[{"name": "approval_state", "outputPath": "$..data[0].details.$approval_state"}]'::jsonb;

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'is_duplicate_flag' THEN jsonb_set(p, '{outputPath}', '"$.data[*][''$is_duplicate'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'zoho-search-contacts'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND "outputParameterSchema" @> '[{"name": "is_duplicate_flag", "outputPath": "$.data[*].$is_duplicate"}]'::jsonb;

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'other_msapplication_config' THEN jsonb_set(p, '{outputPath}', '"$.data.other[''msapplication-config'']"'::jsonb)
          WHEN 'other_msapplication_tilecolor' THEN jsonb_set(p, '{outputPath}', '"$.data.other[''msapplication-tilecolor'']"'::jsonb)
          WHEN 'other_theme_color' THEN jsonb_set(p, '{outputPath}', '"$.data.other[''theme-color'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-get-web-meta-tags'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND (
    "outputParameterSchema" @> '[{"name": "other_msapplication_config", "outputPath": "$.data.other.msapplication-config"}]'::jsonb
    OR "outputParameterSchema" @> '[{"name": "other_msapplication_tilecolor", "outputPath": "$.data.other.msapplication-tilecolor"}]'::jsonb
    OR "outputParameterSchema" @> '[{"name": "other_theme_color", "outputPath": "$.data.other.theme-color"}]'::jsonb
  );

UPDATE public."ActionRegistry"
SET "outputParameterSchema" = (
      SELECT jsonb_agg(
        CASE p->>'name'
          WHEN 'item_context' THEN jsonb_set(p, '{outputPath}', '"$.data.items[*][''@context'']"'::jsonb)
          WHEN 'item_type' THEN jsonb_set(p, '{outputPath}', '"$.data.items[*][''@type'']"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("outputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-get-web-json-ld'
  AND jsonb_typeof("outputParameterSchema") = 'array'
  AND (
    "outputParameterSchema" @> '[{"name": "item_context", "outputPath": "$.data.items[*][''\"@context\"]"}]'::jsonb
    OR "outputParameterSchema" @> '[{"name": "item_type", "outputPath": "$.data.items[*].@type"}]'::jsonb
  );

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(
      "actionConfig",
      '{headers}',
      ("actionConfig"->'headers') - 'Authorization'
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('pipedrive-create-deal', 'pipedrive-update-deal')
  AND "actionConfig" @> '{"headers": {"Authorization": "Bearer {{api_key}}"}}'::jsonb;

UPDATE public."ActionRegistry"
SET "inputParameterSchema" = (
      SELECT jsonb_agg(
        CASE
          WHEN p->>'name' = 'label_id' AND (p->>'type' = 'text' OR p->>'type' = 'string')
          THEN jsonb_set(p, '{type}', '"number"'::jsonb)
          ELSE p
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements("inputParameterSchema") WITH ORDINALITY AS t(p, ord)
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('pipedrive-create-deal', 'pipedrive-update-deal')
  AND jsonb_typeof("inputParameterSchema") = 'array'
  AND (
    "inputParameterSchema" @> '[{"name": "label_id", "type": "text"}]'::jsonb
    OR "inputParameterSchema" @> '[{"name": "label_id", "type": "string"}]'::jsonb
  );

UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set(
      "actionConfig",
      '{body}',
      ("actionConfig"->'body') - 'searchAfter'
    ),
    "updatedAt" = now()
WHERE "actionKey" IN ('gohighlevel-search-contacts', 'gohighlevel-search-opportunities')
  AND ("actionConfig"->'body') ? 'searchAfter';

-- =============================================================================
-- From 0054_batch_connector_parity.sql (ActionRegistry batchConfig & CRM parity)
-- =============================================================================

UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set(
    "actionConfig",
    '{batchConfig}',
    '{"maxItemsPerChunk": 500, "maxBytesPerChunk": 2097152}'::jsonb,
    true
  ),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN (
  'google-sheets-append-rows',
  'google-sheets-update-range',
  'google-sheets-read-range'
);

UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set(
    "actionConfig",
    '{zeroMatchEnvelope}',
    'true'::jsonb,
    true
  ),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN (
  'attio-get-record',
  'attio-query-records',
  'pipedrive-get-person',
  'pipedrive-get-persons',
  'pipedrive-search-persons',
  'pipedrive-get-organization',
  'pipedrive-get-organizations',
  'pipedrive-search-organizations',
  'pipedrive-get-deal-details',
  'pipedrive-get-deals',
  'pipedrive-search-deals',
  'pipedrive-get-lead-details',
  'pipedrive-get-all-leads',
  'pipedrive-search-leads',
  'pipedrive-list-users'
);

-- =============================================================================
-- From 0057_lead_search_texau_provided.sql
-- =============================================================================

UPDATE public."ActionPackage"
SET
  "isTexauProvided" = true,
  "displayName" = 'TexAu Lead Search',
  description = 'B2B people and company search across 400M+ decision-makers, run by TexAu on hosted.',
  "updatedAt" = now()
WHERE "packageKey" = 'ai-ark';

UPDATE public."ActionRegistry"
SET
  description = 'Search 400M+ B2B decision-makers by job title, location, seniority, company, industry, and keywords.',
  "ragDescription" = 'The texau-lead-search action searches a B2B database of 400M+ person profiles and 70M+ companies using user-friendly contact and account filters including job title, location, seniority level, company name, company domain, industry, keywords, and result limit. It uses zero-based pagination and returns structured lead profile and company fields such as LinkedIn URL, full name, first name, last name, job title, headline, location, company name, domain, website, and seniority.',
  "pricingConfig" = jsonb_set("pricingConfig", '{credits}', '{"basic": 0, "per_record": 1, "success_only": false}'::jsonb),
  "actionLabels" = jsonb_set("actionLabels", '{tags}', '["LinkedIn", "Search", "Leads", "People Search"]'::jsonb),
  "updatedAt" = now()
WHERE "actionKey" = 'texau-lead-search';

-- =============================================================================
-- From 0063_action_api_drift.sql
-- =============================================================================

-- 1. Instantly list campaigns: cursor paging (starting_after / next_starting_after). The old
--    offset param is ignored by Instantly, so every page repeated. The outputs are typed array,
--    so identity_path is what makes one row per campaign and lets dedup_key work.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "query": {"limit": "{{limit}}", "search": "{{search}}", "starting_after": "{{cursor}}"},
    "pagination": {"type": "cursor", "max_count": 10000, "page_size": 50, "limit_param": "limit", "dedup_key": "campaign_id", "identity_path": "$.items[*].id", "next_value_path": "$.next_starting_after", "pagination_param": "starting_after"}
  }'::jsonb,
  "inputParameterSchema" = (
    SELECT coalesce(jsonb_agg(p), '[]'::jsonb)
    FROM jsonb_array_elements("inputParameterSchema") p
    WHERE p->>'name' <> 'starting_after'
  ),
  "updatedAt" = now()
WHERE "actionKey" = 'instantly-list-campaigns';

-- 2. Smartlead list campaigns: send limit/offset (max 100 per page). Campaign dropdowns read
--    only the first page, so use the full 100.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "query": {"limit": "{{limit}}", "offset": "{{offset}}"},
    "pagination": {"type": "offset", "max_count": 10000, "page_size": 100, "limit_param": "limit", "dedup_key": "campaign_id", "pagination_param": "offset"}
  }'::jsonb,
  "updatedAt" = now()
WHERE "actionKey" = 'smartlead-list-campaigns';

-- 3. Pipedrive get all leads: GET /api/v2/leads does not exist, use GET /v1/leads (start/limit).
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "url": "https://api.pipedrive.com/v1/leads",
    "query": {"sort": "{{sort_by}}", "limit": "{{limit}}", "start": "{{offset}}"},
    "pagination": {"type": "offset", "dedup_key": "id", "max_count": 10000, "page_size": 50, "limit_param": "limit", "pagination_param": "start"}
  }'::jsonb,
  "updatedAt" = now()
WHERE "actionKey" = 'pipedrive-get-all-leads';

-- 4. HubSpot associations: legacy /crm-associations/v1 -> /crm/v4. The choices carry the v4
--    associationTypeId. For company pairs that is the unlabeled type (279, 280, 341, 342, 340,
--    339); the v1 ids 1, 2, 5, 6, 25, 26 mean "Primary" in v4. Engagement types are gone: v4
--    has no generic engagement object. The choices are marked number so the body sends a JSON
--    number.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "url": "https://api.hubapi.com/crm/v4/objects/{{from_object_type}}/{{from_object_id}}/associations/{{to_object_type}}/{{to_object_id}}",
    "method": "PUT",
    "body": [{"associationCategory": "HUBSPOT_DEFINED", "associationTypeId": "{{definition_id}}"}]
  }'::jsonb,
  "description" = 'Associate two CRM objects together in HubSpot (e.g., a contact with a company, or a deal with a contact). Set the object types (contacts, companies, deals, tickets, line_items) and pick the association type.',
  "inputParameterSchema" = '[{"name": "from_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the primary object (contacts, companies, deals, tickets, line_items).", "displayName": "From Object Type", "dataSemanticType": "text"}, {"name": "to_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the object to associate with (contacts, companies, deals, tickets, line_items).", "displayName": "To Object Type", "dataSemanticType": "text"}, {"name": "from_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the object being associated (e.g., the Contact ID).", "displayName": "From Object Id", "dataSemanticType": "id"}, {"name": "to_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the object the ''from'' object is being associated with (e.g., the Company ID).", "displayName": "To Object Id", "dataSemanticType": "id"}, {"name": "definition_id", "type": "select", "choices": [{"label": "Contact to Company", "value": "279", "type": "number"}, {"label": "Company to Contact", "value": "280", "type": "number"}, {"label": "Deal to Contact", "value": "3", "type": "number"}, {"label": "Contact to Deal", "value": "4", "type": "number"}, {"label": "Deal to Company", "value": "341", "type": "number"}, {"label": "Company to Deal", "value": "342", "type": "number"}, {"label": "Parent Company to Child Company", "value": "13", "type": "number"}, {"label": "Child Company to Parent Company", "value": "14", "type": "number"}, {"label": "Contact to Ticket", "value": "15", "type": "number"}, {"label": "Ticket to Contact", "value": "16", "type": "number"}, {"label": "Deal to Line Item", "value": "19", "type": "number"}, {"label": "Line Item to Deal", "value": "20", "type": "number"}, {"label": "Company to Ticket", "value": "340", "type": "number"}, {"label": "Ticket to Company", "value": "339", "type": "number"}, {"label": "Deal to Ticket", "value": "27", "type": "number"}, {"label": "Ticket to Deal", "value": "28", "type": "number"}], "optional": false, "input_type": "column", "description": "The ID of the type of association you want to create.", "displayName": "Definition Id"}]'::jsonb,
  "outputParameterSchema" = '[
    {"name": "from_object_id", "type": "text", "optional": true, "outputPath": "$.fromObjectId", "displayName": "From Object Id", "dataSemanticType": "id"},
    {"name": "to_object_id", "type": "text", "optional": true, "outputPath": "$.toObjectId", "displayName": "To Object Id", "dataSemanticType": "id"},
    {"name": "labels", "type": "array", "optional": true, "outputPath": "$.labels", "displayName": "Labels", "dataSemanticType": "text"}
  ]'::jsonb,
  "updatedAt" = now()
WHERE "actionKey" = 'hubspot-create-crm-association';

-- Delete removes every association between the two records (all labels). HubSpot replies 204
-- with no body; the engine turns that into {"status": "success", "success": true}.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "url": "https://api.hubapi.com/crm/v4/objects/{{from_object_type}}/{{from_object_id}}/associations/{{to_object_type}}/{{to_object_id}}",
    "method": "DELETE",
    "body": {}
  }'::jsonb,
  "description" = 'Remove the association between two HubSpot CRM objects (e.g., remove a contact from a company). Set the object types (contacts, companies, deals, tickets, line_items). All association labels between the two records are removed.',
  "inputParameterSchema" = '[{"name": "from_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the primary object (contacts, companies, deals, tickets, line_items).", "displayName": "From Object Type", "dataSemanticType": "text"}, {"name": "to_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the object to remove the association from (contacts, companies, deals, tickets, line_items).", "displayName": "To Object Type", "dataSemanticType": "text"}, {"name": "from_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the primary object in the association (e.g., the Contact ID).", "displayName": "From Object Id", "dataSemanticType": "id"}, {"name": "to_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the object you want to remove the association from (e.g., the Company ID).", "displayName": "To Object Id", "dataSemanticType": "id"}]'::jsonb,
  "outputParameterSchema" = '[{"name": "success", "type": "boolean", "optional": true, "outputPath": "$.success", "displayName": "Success", "dataSemanticType": "boolean"}]'::jsonb,
  "updatedAt" = now()
WHERE "actionKey" = 'hubspot-delete-crm-association';

-- 5. Zoho search (leads, accounts, deals, contacts): `page` is 1-based, but it got the raw offset
--    (0, 25, 50). Send {{page}} with page paging, which never shortens the last page, so the page
--    number stays right. Zoho search returns at most 2000 records.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set("actionConfig", '{query,page}', '"{{page}}"')
    || jsonb_build_object('pagination', ("actionConfig"->'pagination') || '{"type": "page", "max_count": 2000, "page_size": 25}'::jsonb),
  "updatedAt" = now()
WHERE "actionKey" IN ('zoho-search-leads', 'zoho-search-accounts', 'zoho-search-deals', 'zoho-search-contacts');

-- 6. GoHighLevel search contacts / opportunities: the body had no paging value since 0047 removed
--    searchAfter, so page 2 repeated page 1. Use the documented `page` (1-based, up to 10000
--    records) and drop duplicate IDs. identity_path counts the records on a page, so the page
--    number does not depend on which outputs are mapped (tags, custom fields are nested lists).
UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set("actionConfig", '{body,page}', '"{{page}}"')
    || jsonb_build_object('pagination', jsonb_build_object(
         'type', 'page', 'max_count', 10000, 'page_size', 25,
         'dedup_key', CASE "actionKey" WHEN 'gohighlevel-search-contacts' THEN 'contact_id' ELSE 'opportunity_id' END,
         'identity_path', CASE "actionKey" WHEN 'gohighlevel-search-contacts' THEN '$.contacts[*].id' ELSE '$.opportunities[*].id' END)),
  "updatedAt" = now()
WHERE "actionKey" IN ('gohighlevel-search-contacts', 'gohighlevel-search-opportunities');

-- =============================================================================
-- From 0064_zoho_data_center.sql
-- =============================================================================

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

-- =============================================================================
-- From 0065_attio_get_record_no_body.sql
-- =============================================================================
-- Attio get-record carried an empty "body", so the engine sent "{}" on a GET.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig" - 'body', "updatedAt" = now()
WHERE "actionKey" = 'attio-get-record' AND "organizationId" IS NULL AND "actionConfig" ? 'body';

-- =============================================================================
-- From 0072_richapi_lead_search_v2.sql
-- =============================================================================

-- Switch Lead Search (texau-lead-search) to RichAPI people_search_v2 (flat inputs)
-- for both hosted and self-hosted installs. Uses the RichAPI package (x-api-key) and
-- exposes all 29 flat filter fields. Idempotent and safe to run twice.

UPDATE public."ActionRegistry"
SET
  "packageId" = '019d3d64-059c-73b0-8b6a-2db299b4a009',
  "displayName" = 'Lead Search',
  description = 'Search 400M+ B2B decision-makers by job title, seniority, department, location, skills, keywords, company, industry, technologies, size, revenue, and founding year via RichAPI.',
  "ragDescription" = 'The texau-lead-search action searches B2B person profiles via RichAPI people_search_v2 using flat contact and company filters including job_titles, seniority, departments, locations, full_names, skills, keywords, company_domains, company_names, company_urls, industries, company_locations, company_types, technologies, exclude filters, employee size/revenue/founded year ranges, match_mode, and result limit. It uses zero-based pagination and returns structured lead profile and company fields such as LinkedIn URL, full name, first name, last name, job title, headline, location, company name, domain, website, and seniority.',
  "dataSemanticType" = '{text,url}',
  categories = '{enrichment}',
  "outputsMultipleResults" = true,
  "actionConfig" = '{"url":"https://api.richapi.ai/api/v1/people_search_v2","method":"POST","headers":{"Accept":"application/json","Content-Type":"application/json"},"body":{"page":"{{page}}","limit":"{{limit}}","job_titles":["{{job_titles}}"],"exclude_job_titles":["{{exclude_job_titles}}"],"seniority":["{{seniority}}"],"exclude_seniority":["{{exclude_seniority}}"],"departments":["{{departments}}"],"exclude_departments":["{{exclude_departments}}"],"locations":["{{locations}}"],"exclude_locations":["{{exclude_locations}}"],"full_names":["{{full_names}}"],"skills":["{{skills}}"],"keywords":["{{keywords}}"],"company_domains":["{{company_domains}}"],"exclude_company_domains":["{{exclude_company_domains}}"],"company_names":["{{company_names}}"],"company_urls":["{{company_urls}}"],"industries":["{{industries}}"],"exclude_industries":["{{exclude_industries}}"],"company_locations":["{{company_locations}}"],"company_types":["{{company_types}}"],"technologies":["{{technologies}}"],"employee_size_min":"{{employee_size_min}}","employee_size_max":"{{employee_size_max}}","revenue_min":"{{revenue_min}}","revenue_max":"{{revenue_max}}","founded_year_min":"{{founded_year_min}}","founded_year_max":"{{founded_year_max}}","match_mode":"{{match_mode}}"},"pagination":{"type":"page","page_size":25,"max_count":1000,"zero_based_index":true},"retryConfig":{"maxRetries":3,"retryDelay":1000,"retryBackoff":"exponential","maxRetryDelay":10000,"backoffMultiplier":2,"retryOnNetworkError":true,"retryableErrors":["ECONNRESET","ETIMEDOUT","ENOTFOUND"],"retryableStatusCodes":[429,500,502,503,504]}}'::jsonb,
  "inputParameterSchema" = '[{"name":"limit","type":"number","optional":false,"displayName":"Max Results","description":"Maximum number of leads to retrieve (1 to 1000; 1 to 100 per page).","dataSemanticType":"number","defaultValue":25},{"name":"job_titles","type":"string","optional":true,"splitOnComma":true,"displayName":"Job Titles","description":"Current job titles to include (comma-separated, e.g. CTO, VP Engineering).","dataSemanticType":"jobTitle"},{"name":"exclude_job_titles","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Job Titles","description":"Current job titles to exclude (comma-separated).","dataSemanticType":"jobTitle"},{"name":"seniority","type":"string","optional":true,"splitOnComma":true,"displayName":"Seniority","description":"Seniority levels to include (comma-separated: founder, c_suite, vp, director, head, manager, senior, mid_level, entry, intern).","dataSemanticType":"text"},{"name":"exclude_seniority","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Seniority","description":"Seniority levels to exclude (comma-separated).","dataSemanticType":"text"},{"name":"departments","type":"string","optional":true,"splitOnComma":true,"displayName":"Departments","description":"Departments or functions to include (comma-separated, e.g. engineering, sales, product_management, marketing).","dataSemanticType":"text"},{"name":"exclude_departments","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Departments","description":"Departments or functions to exclude (comma-separated).","dataSemanticType":"text"},{"name":"locations","type":"string","optional":true,"splitOnComma":true,"displayName":"Locations","description":"Person locations to include (comma-separated country, state, city, or region).","dataSemanticType":"text"},{"name":"exclude_locations","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Locations","description":"Person locations to exclude (comma-separated).","dataSemanticType":"text"},{"name":"full_names","type":"string","optional":true,"splitOnComma":true,"displayName":"Full Names","description":"Person full names to search (comma-separated).","dataSemanticType":"fullName"},{"name":"skills","type":"string","optional":true,"splitOnComma":true,"displayName":"Skills","description":"Profile skills to include (comma-separated).","dataSemanticType":"text"},{"name":"keywords","type":"string","optional":true,"splitOnComma":true,"displayName":"Keywords","description":"Keywords matched against profile headline and summary (comma-separated).","dataSemanticType":"text"},{"name":"company_domains","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Domains","description":"Employer website domains to include (comma-separated, e.g. stripe.com).","dataSemanticType":"companyDomain"},{"name":"exclude_company_domains","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Company Domains","description":"Employer website domains to exclude (comma-separated).","dataSemanticType":"companyDomain"},{"name":"company_names","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Names","description":"Employer company names to include (comma-separated).","dataSemanticType":"companyName"},{"name":"company_urls","type":"string","optional":true,"splitOnComma":true,"displayName":"Company URLs","description":"Employer company profile URLs to include (comma-separated).","dataSemanticType":"url"},{"name":"industries","type":"string","optional":true,"splitOnComma":true,"displayName":"Industries","description":"Employer industries to include (comma-separated).","dataSemanticType":"companyIndustry"},{"name":"exclude_industries","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Industries","description":"Employer industries to exclude (comma-separated).","dataSemanticType":"companyIndustry"},{"name":"company_locations","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Locations","description":"Employer headquarter locations to include (comma-separated).","dataSemanticType":"text"},{"name":"company_types","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Types","description":"Company types to include (comma-separated, e.g. PRIVATELY_HELD, PUBLIC_COMPANY, NON_PROFIT).","dataSemanticType":"text"},{"name":"technologies","type":"string","optional":true,"splitOnComma":true,"displayName":"Technologies","description":"Technologies used by the employer (comma-separated).","dataSemanticType":"text"},{"name":"employee_size_min","type":"number","optional":true,"displayName":"Min Employee Size","description":"Minimum company employee count.","dataSemanticType":"number"},{"name":"employee_size_max","type":"number","optional":true,"displayName":"Max Employee Size","description":"Maximum company employee count.","dataSemanticType":"number"},{"name":"revenue_min","type":"number","optional":true,"displayName":"Min Revenue","description":"Minimum annual company revenue.","dataSemanticType":"number"},{"name":"revenue_max","type":"number","optional":true,"displayName":"Max Revenue","description":"Maximum annual company revenue.","dataSemanticType":"number"},{"name":"founded_year_min","type":"number","optional":true,"displayName":"Min Founded Year","description":"Earliest company founding year.","dataSemanticType":"number"},{"name":"founded_year_max","type":"number","optional":true,"displayName":"Max Founded Year","description":"Latest company founding year.","dataSemanticType":"number"},{"name":"match_mode","type":"string","optional":true,"displayName":"Match Mode","description":"Text matching mode for titles, names, skills, industries, and keywords: SMART (default), WORD, or STRICT.","dataSemanticType":"text"}]'::jsonb,
  "outputParameterSchema" = '[{"name":"linkedin_url","type":"string","optional":false,"outputPath":"$.content[*].link.linkedin","displayName":"LinkedIn URL","dataSemanticType":"url"},{"name":"full_name","type":"string","optional":true,"outputPath":"$.content[*].profile.full_name","displayName":"Full Name","dataSemanticType":"fullName"},{"name":"first_name","type":"string","optional":true,"outputPath":"$.content[*].profile.first_name","displayName":"First Name","dataSemanticType":"firstName"},{"name":"last_name","type":"string","optional":true,"outputPath":"$.content[*].profile.last_name","displayName":"Last Name","dataSemanticType":"lastName"},{"name":"job_title","type":"string","optional":true,"outputPath":"$.content[*].profile.title","displayName":"Job Title","dataSemanticType":"jobTitle"},{"name":"company_name","type":"string","optional":true,"outputPath":"$.content[*].company.summary.name","displayName":"Company Name","dataSemanticType":"companyName"},{"name":"location","type":"string","optional":true,"outputPath":"$.content[*].location.default","displayName":"Location","dataSemanticType":"text"},{"name":"headline","type":"string","optional":true,"outputPath":"$.content[*].profile.headline","displayName":"Headline","dataSemanticType":"text"},{"name":"company_domain","type":"string","optional":true,"outputPath":"$.content[*].company.link.domain","displayName":"Company Domain","dataSemanticType":"text"},{"name":"company_website","type":"string","optional":true,"outputPath":"$.content[*].company.link.website","displayName":"Company Website","dataSemanticType":"url"},{"name":"seniority","type":"string","optional":true,"outputPath":"$.content[*].department.seniority","displayName":"Seniority","dataSemanticType":"text"}]'::jsonb,
  "pricingConfig" = '{"credits": {"basic": 0, "per_record": 1, "success_only": false}, "rate_limit_per_day": 10000, "rate_limit_per_minute": 300}'::jsonb,
  "actionLabels" = '{"tags": ["LinkedIn", "Search", "Leads", "People Search"], "type": "Extract Data", "isNew": true, "direction": "incoming", "isPopular": true, "categories": ["Enrichment", "Search", "Leads"], "requiresApiKey": true, "isProcessorMultiOutput": true}'::jsonb,
  "updatedAt" = now()
WHERE id = '019df74c-bcc3-71f0-af88-76b0b0d96ddb'
  AND (
    "packageId" IS DISTINCT FROM '019d3d64-059c-73b0-8b6a-2db299b4a009'
    OR "actionConfig"->>'url' IS DISTINCT FROM 'https://api.richapi.ai/api/v1/people_search_v2'
    OR categories IS DISTINCT FROM '{enrichment}'
    OR "inputParameterSchema" IS DISTINCT FROM '[{"name":"limit","type":"number","optional":false,"displayName":"Max Results","description":"Maximum number of leads to retrieve (1 to 1000; 1 to 100 per page).","dataSemanticType":"number","defaultValue":25},{"name":"job_titles","type":"string","optional":true,"splitOnComma":true,"displayName":"Job Titles","description":"Current job titles to include (comma-separated, e.g. CTO, VP Engineering).","dataSemanticType":"jobTitle"},{"name":"exclude_job_titles","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Job Titles","description":"Current job titles to exclude (comma-separated).","dataSemanticType":"jobTitle"},{"name":"seniority","type":"string","optional":true,"splitOnComma":true,"displayName":"Seniority","description":"Seniority levels to include (comma-separated: founder, c_suite, vp, director, head, manager, senior, mid_level, entry, intern).","dataSemanticType":"text"},{"name":"exclude_seniority","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Seniority","description":"Seniority levels to exclude (comma-separated).","dataSemanticType":"text"},{"name":"departments","type":"string","optional":true,"splitOnComma":true,"displayName":"Departments","description":"Departments or functions to include (comma-separated, e.g. engineering, sales, product_management, marketing).","dataSemanticType":"text"},{"name":"exclude_departments","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Departments","description":"Departments or functions to exclude (comma-separated).","dataSemanticType":"text"},{"name":"locations","type":"string","optional":true,"splitOnComma":true,"displayName":"Locations","description":"Person locations to include (comma-separated country, state, city, or region).","dataSemanticType":"text"},{"name":"exclude_locations","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Locations","description":"Person locations to exclude (comma-separated).","dataSemanticType":"text"},{"name":"full_names","type":"string","optional":true,"splitOnComma":true,"displayName":"Full Names","description":"Person full names to search (comma-separated).","dataSemanticType":"fullName"},{"name":"skills","type":"string","optional":true,"splitOnComma":true,"displayName":"Skills","description":"Profile skills to include (comma-separated).","dataSemanticType":"text"},{"name":"keywords","type":"string","optional":true,"splitOnComma":true,"displayName":"Keywords","description":"Keywords matched against profile headline and summary (comma-separated).","dataSemanticType":"text"},{"name":"company_domains","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Domains","description":"Employer website domains to include (comma-separated, e.g. stripe.com).","dataSemanticType":"companyDomain"},{"name":"exclude_company_domains","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Company Domains","description":"Employer website domains to exclude (comma-separated).","dataSemanticType":"companyDomain"},{"name":"company_names","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Names","description":"Employer company names to include (comma-separated).","dataSemanticType":"companyName"},{"name":"company_urls","type":"string","optional":true,"splitOnComma":true,"displayName":"Company URLs","description":"Employer company profile URLs to include (comma-separated).","dataSemanticType":"url"},{"name":"industries","type":"string","optional":true,"splitOnComma":true,"displayName":"Industries","description":"Employer industries to include (comma-separated).","dataSemanticType":"companyIndustry"},{"name":"exclude_industries","type":"string","optional":true,"splitOnComma":true,"displayName":"Exclude Industries","description":"Employer industries to exclude (comma-separated).","dataSemanticType":"companyIndustry"},{"name":"company_locations","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Locations","description":"Employer headquarter locations to include (comma-separated).","dataSemanticType":"text"},{"name":"company_types","type":"string","optional":true,"splitOnComma":true,"displayName":"Company Types","description":"Company types to include (comma-separated, e.g. PRIVATELY_HELD, PUBLIC_COMPANY, NON_PROFIT).","dataSemanticType":"text"},{"name":"technologies","type":"string","optional":true,"splitOnComma":true,"displayName":"Technologies","description":"Technologies used by the employer (comma-separated).","dataSemanticType":"text"},{"name":"employee_size_min","type":"number","optional":true,"displayName":"Min Employee Size","description":"Minimum company employee count.","dataSemanticType":"number"},{"name":"employee_size_max","type":"number","optional":true,"displayName":"Max Employee Size","description":"Maximum company employee count.","dataSemanticType":"number"},{"name":"revenue_min","type":"number","optional":true,"displayName":"Min Revenue","description":"Minimum annual company revenue.","dataSemanticType":"number"},{"name":"revenue_max","type":"number","optional":true,"displayName":"Max Revenue","description":"Maximum annual company revenue.","dataSemanticType":"number"},{"name":"founded_year_min","type":"number","optional":true,"displayName":"Min Founded Year","description":"Earliest company founding year.","dataSemanticType":"number"},{"name":"founded_year_max","type":"number","optional":true,"displayName":"Max Founded Year","description":"Latest company founding year.","dataSemanticType":"number"},{"name":"match_mode","type":"string","optional":true,"displayName":"Match Mode","description":"Text matching mode for titles, names, skills, industries, and keywords: SMART (default), WORD, or STRICT.","dataSemanticType":"text"}]'::jsonb
  );

-- Rename legacy texau-lead-search input_mapping keys inside TableTemplate nodes
-- to match RichAPI people_search_v2 flat input names.
UPDATE public."TableTemplate" t
SET nodes = (
  SELECT jsonb_agg(
    CASE
      WHEN n->'column_config'->>'action_id' = '019df74c-bcc3-71f0-af88-76b0b0d96ddb'
       AND jsonb_typeof(n->'column_config'->'input_mapping') = 'object'
      THEN jsonb_set(
        n,
        '{column_config,input_mapping}',
        -- jsonb_object_agg over an empty mapping is NULL, which would null the whole node.
        COALESCE((
          SELECT jsonb_object_agg(
            CASE k
              WHEN 'title' THEN 'job_titles'
              WHEN 'location' THEN 'locations'
              WHEN 'company_name' THEN 'company_names'
              WHEN 'company_domain' THEN 'company_domains'
              WHEN 'industry' THEN 'industries'
              ELSE k
            END,
            v
          )
          FROM jsonb_each(n->'column_config'->'input_mapping') AS kv(k, v)
        ), '{}'::jsonb)
      )
      ELSE n
    END
  )
  FROM jsonb_array_elements(t.nodes) AS n
),
"updatedAt" = now()
WHERE jsonb_typeof(t.nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(t.nodes) AS n
    WHERE n->'column_config'->>'action_id' = '019df74c-bcc3-71f0-af88-76b0b0d96ddb'
      AND jsonb_typeof(n->'column_config'->'input_mapping') = 'object'
      AND (
        (n->'column_config'->'input_mapping') ? 'title'
        OR (n->'column_config'->'input_mapping') ? 'location'
        OR (n->'column_config'->'input_mapping') ? 'company_name'
        OR (n->'column_config'->'input_mapping') ? 'company_domain'
        OR (n->'column_config'->'input_mapping') ? 'industry'
      )
  );

-- Same rename for lead-search columns already in users' tables, so their saved filters
-- are not dropped on the next run.
UPDATE public."TableColumn" tc
SET "datasourceConfig" = jsonb_set(
  tc."datasourceConfig",
  '{input_mapping}',
  COALESCE((
    SELECT jsonb_object_agg(
      CASE k
        WHEN 'title' THEN 'job_titles'
        WHEN 'location' THEN 'locations'
        WHEN 'company_name' THEN 'company_names'
        WHEN 'company_domain' THEN 'company_domains'
        WHEN 'industry' THEN 'industries'
        ELSE k
      END,
      v
    )
    FROM jsonb_each(tc."datasourceConfig"->'input_mapping') AS kv(k, v)
  ), '{}'::jsonb)
),
"updatedAt" = now()
WHERE (tc."actionId" = '019df74c-bcc3-71f0-af88-76b0b0d96ddb'
       OR tc."datasourceConfig"->>'action_id' = '019df74c-bcc3-71f0-af88-76b0b0d96ddb')
  AND jsonb_typeof(tc."datasourceConfig"->'input_mapping') = 'object'
  AND tc."datasourceConfig"->'input_mapping' ?| ARRAY['title', 'location', 'company_name', 'company_domain', 'industry'];
