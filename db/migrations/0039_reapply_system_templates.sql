-- Migrations 0021, 0024 and 0026 were edited after some databases had already applied them
-- (#908, #909 on 2026-12-10). Those databases kept the older template copies: for example
-- the Enrich Company columns map the website to a "domain" input that the action does not
-- have, so they fail on every row with "The required parameter 'company_linkedin_url' is
-- missing or empty". Fresh installs are not affected.
--
-- Re-apply the current template upserts (ON CONFLICT ("templateKey") DO UPDATE), then the
-- later template fixes, in their original order. Every included statement is an upsert or
-- an idempotent UPDATE, so this is a no-op on a fresh install.

-- The older copy used another key for this template, so the upsert would hit the id instead.
UPDATE public."TableTemplate" SET "templateKey" = 'prep-prospect-csv-for-smartlead-campaign'
WHERE id = '019e0021-0000-7000-8000-000000000010' AND "templateKey" <> 'prep-prospect-csv-for-smartlead-campaign';

\ir 0021_ws6_oss_wave1_templates.sql
\ir 0024_ws6_oss_wave2_templates.sql
\ir 0026_ws6_oss_wave3_templates.sql
\ir 0027_template_semantic_types.sql
\ir 0029_template_openrouter_models.sql
\ir 0030_template_qa_action_and_template_fixes.sql
\ir 0031_template_live_run_fixes.sql
\ir 0032_deactivate_pagespeed_template.sql
\ir 0033_deactivate_broken_richapi_templates.sql
