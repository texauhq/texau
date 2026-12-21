-- Switch Lead Search (texau-lead-search) from RichAPI to AI Ark using the user's own AI Ark API key.
-- Idempotent for existing databases; fresh databases receive these definitions from
-- db/seeds/0004_action_packages.sql and db/seeds/0005_action_registry.sql.

INSERT INTO public."ActionPackage" (
  id,
  "packageKey",
  "displayName",
  description,
  "isTexauProvided",
  "iconUrl",
  categories,
  "testConfig",
  "authConfig",
  "isActive",
  "isSystemPackage",
  "createdAt",
  "updatedAt"
) VALUES (
  '019e0001-0000-7000-8000-000000000001',
  'ai-ark',
  'AI Ark',
  'B2B people and company search powered by AI Ark (use your own AI Ark API key).',
  false,
  NULL,
  '{integration,enrichment}',
  '{"method": "GET", "headers": {"X-TOKEN": "{api_key}"}, "endpoint": "https://api.ai-ark.com/api/developer-portal/v1/payments/credits"}'::jsonb,
  '{"type": "api_key", "fields": [{"name": "X-TOKEN", "type": "password", "label": "API Key", "required": true, "placement": "header", "description": "Get your API key from https://app.ai-ark.com", "placeholder": "Enter your AI Ark API key"}]}'::jsonb,
  true,
  true,
  '2026-12-08 00:00:00+00',
  '2026-12-08 00:00:00+00'
) ON CONFLICT DO NOTHING;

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
