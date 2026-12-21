-- Every list action in a template says whether its results become new rows (expand_results true)
-- or stay in one cell as arrays (false). Enrichments (search, tech stack, emails, JSON-LD, transcripts,
-- profile posts, job search by company) keep one row per input row; people/place/comment/call lists keep
-- creating rows. Only the expand_results key of each named node is written.

-- automate-account-research-google-docs-slack: recent_news=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recent_news' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'automate-account-research-google-docs-slack'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('recent_news')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- automated-pre-call-research-for-aes: recent_news=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recent_news' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'automated-pre-call-research-for-aes'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('recent_news')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- build-account-list-score-firmographic-technographic: lead_search=true, tech_stack=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'lead_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'tech_stack' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'build-account-list-score-firmographic-technographic'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('lead_search','tech_stack')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- company-names-to-clean-domains: verification_search=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'verification_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'company-names-to-clean-domains'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('verification_search')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- contact-companies-of-former-employees: recent_movers=true, former_company_contacts=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recent_movers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'former_company_contacts' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'contact-companies-of-former-employees'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('recent_movers','former_company_contacts')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- ecommerce-product-pricing-icp-qualifier: json_ld_data=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'json_ld_data' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'ecommerce-product-pricing-icp-qualifier'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('json_ld_data')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- enrich-account-list-fundraising-investors: funding_results=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'funding_results' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'enrich-account-list-fundraising-investors'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('funding_results')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- enterprise-rfp-account-dossier: news_search=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'news_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'enterprise-rfp-account-dossier'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('news_search')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- extract-competitor-top-customers-from-url: customer_web_search=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'customer_web_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'extract-competitor-top-customers-from-url'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('customer_web_search')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-champions-at-target-accounts: revenue_and_customers_search=false, champions=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'revenue_and_customers_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          WHEN elem->>'id' = 'champions' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-champions-at-target-accounts'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('revenue_and_customers_search','champions')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-company-funding-stage-and-investors: funding_news=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'funding_news' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-company-funding-stage-and-investors'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('funding_news')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-company-lookalikes-from-hubspot: lookalike_search=false, lookalike_buyers=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'lookalike_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          WHEN elem->>'id' = 'lookalike_buyers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-company-lookalikes-from-hubspot'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('lookalike_search','lookalike_buyers')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-key-decision-makers-from-website: decision_makers=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'decision_makers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-key-decision-makers-from-website'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('decision_makers')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-local-businesses-google-maps-enrich: maps_places=true, website_emails=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'maps_places' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'website_emails' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-local-businesses-google-maps-enrich'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('maps_places','website_emails')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-outreach-companies-hiring-icp: hiring_jobs=true, decision_makers=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'hiring_jobs' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'decision_makers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-outreach-companies-hiring-icp'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('hiring_jobs','decision_makers')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-recently-hired-decision-makers: candidate_matches=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'candidate_matches' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-recently-hired-decision-makers'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('candidate_matches')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-retail-companies-active-promotions: tech_stack=false, peer_retailers=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'tech_stack' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          WHEN elem->>'id' = 'peer_retailers' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-retail-companies-active-promotions'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('tech_stack','peer_retailers')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- find-smb-contacts-and-write-compliment: extracted_email=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'extracted_email' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'find-smb-contacts-and-write-compliment'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('extracted_email')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- gong-transcripts-salesforce-update: gong_details=true, gong_transcript=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'gong_details' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'gong_transcript' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'gong-transcripts-salesforce-update'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('gong_details','gong_transcript')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- icp-competitive-intelligence-briefs: recent_news=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recent_news' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'icp-competitive-intelligence-briefs'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('recent_news')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- investor-portfolio-company-prospecting: exec_contacts=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'exec_contacts' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'investor-portfolio-company-prospecting'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('exec_contacts')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- local-agency-audit-and-pitch: contact_email=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'contact_email' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'local-agency-audit-and-pitch'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('contact_email')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- open-roles-and-headcount-from-company-url: open_roles=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'open_roles' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'open-roles-and-headcount-from-company-url'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('open_roles')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- outbound-competitor-displacement-tech-stack: tech_stack=false, decision_makers=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'tech_stack' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          WHEN elem->>'id' = 'decision_makers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'outbound-competitor-displacement-tech-stack'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('tech_stack','decision_makers')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- personalize-b2b-outreach-by-tech-stack-sentiment: tech_stack=false, recent_posts=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'tech_stack' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          WHEN elem->>'id' = 'recent_posts' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'personalize-b2b-outreach-by-tech-stack-sentiment'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('tech_stack','recent_posts')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- personalize-emails-by-target-personas: prospect_matches=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'prospect_matches' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'personalize-emails-by-target-personas'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('prospect_matches')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- personalize-emails-press-customers-jobs: press_clips=false, open_jobs=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'press_clips' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          WHEN elem->>'id' = 'open_jobs' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'personalize-emails-press-customers-jobs'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('press_clips','open_jobs')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- personalize-outbound-by-prospect-challenges: industry_search=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'industry_search' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'personalize-outbound-by-prospect-challenges'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('industry_search')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- personalize-outbound-to-former-bosses: job_movers=true, former_bosses=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'job_movers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'former_bosses' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'personalize-outbound-to-former-bosses'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('job_movers','former_bosses')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- podcast-guest-and-host-outreach: contact_email=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'contact_email' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'podcast-guest-and-host-outreach'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('contact_email')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- recruit-sales-managers-decision-makers: candidate_matches=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'candidate_matches' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'recruit-sales-managers-decision-makers'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('candidate_matches')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- salesforce-crm-reengagement-table: recent_news=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recent_news' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'salesforce-crm-reengagement-table'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('recent_news')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- salesforce-generate-leads-from-closed-deals: account_employees=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'account_employees' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'salesforce-generate-leads-from-closed-deals'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('account_employees')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- scrape-viral-linkedin-post-comments-heyreach: post_comments=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'post_comments' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'scrape-viral-linkedin-post-comments-heyreach'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('post_comments')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- streamline-multi-threading-gong-sales-calls: call_transcript=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'call_transcript' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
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
    WHERE e->>'id' IN ('call_transcript')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- warm-intros-through-close-contacts: target_champions=true, account_research=false
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'target_champions' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          WHEN elem->>'id' = 'account_research' THEN jsonb_set(elem, '{column_config,expand_results}', 'false'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'warm-intros-through-close-contacts'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('target_champions','account_research')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- website-visitor-to-buying-committee: matched_buyers=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'matched_buyers' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'website-visitor-to-buying-committee'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('matched_buyers')
      AND e#>'{column_config,expand_results}' IS NULL
  );

-- write-permissionless-value-messages-b2b-saas: target_contacts=true
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'target_contacts' THEN jsonb_set(elem, '{column_config,expand_results}', 'true'::jsonb, true)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'write-permissionless-value-messages-b2b-saas'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('target_contacts')
      AND e#>'{column_config,expand_results}' IS NULL
  );
