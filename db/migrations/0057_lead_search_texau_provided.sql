-- Lead Search runs on the TexAu key on hosted: package ai-ark becomes TexAu-provided,
-- gets a neutral name, and the action is priced per lead. Safe to run twice.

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
