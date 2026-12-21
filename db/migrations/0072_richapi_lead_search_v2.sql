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
