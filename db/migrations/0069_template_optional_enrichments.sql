-- Optional enrichments no longer block the final AI step of a template. In each listed node the
-- prompt reads an enrichment column as {{col?}} (empty or failed renders as nothing) and the system
-- prompt tells the model to skip that section. depends_on is left as it is: it only orders runs, and
-- a dependency that the prompt marks optional is allowed to be empty or failed. Required inputs keep
-- their plain {{col}}. Each UPDATE is skipped once its nodes carry the skip sentence.

-- automate-account-research-google-docs-slack: account_brief: recent_news
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'account_brief' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{recent_news}}', '{{recent_news?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{recent_news}}', '{{recent_news?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('account_brief')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- automated-pre-call-research-for-aes: pre_call_brief: recent_news
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'pre_call_brief' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{recent_news}}', '{{recent_news?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{recent_news}}', '{{recent_news?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('pre_call_brief')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- company-names-to-clean-domains: verified_domain: verification_search
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'verified_domain' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{verification_search}}', '{{verification_search?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{verification_search}}', '{{verification_search?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('verified_domain')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- draft-outbound-email-5-unique-personas: persona_emails: website_intel
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'persona_emails' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{website_intel}}', '{{website_intel?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{website_intel}}', '{{website_intel?}}') || ' If a section''s data is empty, skip that section.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'draft-outbound-email-5-unique-personas'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('persona_emails')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- ecommerce-product-pricing-icp-qualifier: unit_price_usd: json_ld_data; store_icp_profile: json_ld_data
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'unit_price_usd' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{json_ld_data}}', '{{json_ld_data?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{json_ld_data}}', '{{json_ld_data?}}') || ' If a section''s data is empty, skip that section.'), false)
          WHEN elem->>'id' = 'store_icp_profile' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{json_ld_data}}', '{{json_ld_data?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{json_ld_data}}', '{{json_ld_data?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('unit_price_usd', 'store_icp_profile')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- enrich-account-list-fundraising-investors: fundraising_summary: funding_results
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'fundraising_summary' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{funding_results}}', '{{funding_results?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{funding_results}}', '{{funding_results?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('fundraising_summary')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- enrich-classify-route-typeform-leads: lead_tier: email_status
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'lead_tier' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{email_status}}', '{{email_status?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{email_status}}', '{{email_status?}}') || ' If a section''s data is empty, skip that section.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'enrich-classify-route-typeform-leads'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('lead_tier')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- enterprise-rfp-account-dossier: exec_brief: news_search
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'exec_brief' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{news_search}}', '{{news_search?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{news_search}}', '{{news_search?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('exec_brief')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- extract-competitor-top-customers-from-url: extracted_customers: customer_sitemap_urls, customer_web_search
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'extracted_customers' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{customer_sitemap_urls}}', '{{customer_sitemap_urls?}}'), '{{customer_web_search}}', '{{customer_web_search?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{customer_sitemap_urls}}', '{{customer_sitemap_urls?}}'), '{{customer_web_search}}', '{{customer_web_search?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('extracted_customers')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- find-champions-at-target-accounts: account_insights: revenue_and_customers_search
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'account_insights' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{revenue_and_customers_search}}', '{{revenue_and_customers_search?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{revenue_and_customers_search}}', '{{revenue_and_customers_search?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('account_insights')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- find-company-funding-stage-and-investors: funding_intelligence_brief: last_funding_type, crunchbase_url, funding_news
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'funding_intelligence_brief' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{last_funding_type}}', '{{last_funding_type?}}'), '{{crunchbase_url}}', '{{crunchbase_url?}}'), '{{funding_news}}', '{{funding_news?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{last_funding_type}}', '{{last_funding_type?}}'), '{{crunchbase_url}}', '{{crunchbase_url?}}'), '{{funding_news}}', '{{funding_news?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('funding_intelligence_brief')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- find-company-lookalikes-from-hubspot: lookalike_companies: lookalike_search
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'lookalike_companies' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{lookalike_search}}', '{{lookalike_search?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{lookalike_search}}', '{{lookalike_search?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('lookalike_companies')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- find-recently-hired-decision-makers: new_hire_outreach: job_start_date, email_status
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'new_hire_outreach' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{job_start_date}}', '{{job_start_date?}}'), '{{email_status}}', '{{email_status?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{job_start_date}}', '{{job_start_date?}}'), '{{email_status}}', '{{email_status?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('new_hire_outreach')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- find-retail-companies-active-promotions: active_promotions_summary: tech_stack, peer_retailers
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'active_promotions_summary' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{tech_stack}}', '{{tech_stack?}}'), '{{peer_retailers}}', '{{peer_retailers?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{tech_stack}}', '{{tech_stack?}}'), '{{peer_retailers}}', '{{peer_retailers?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('active_promotions_summary')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- find-smb-contacts-and-write-compliment: smb_compliment: meta_tags
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'smb_compliment' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{meta_tags}}', '{{meta_tags?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{meta_tags}}', '{{meta_tags?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('smb_compliment')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- icp-competitive-intelligence-briefs: ci_brief: website_intel, recent_news
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'ci_brief' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{website_intel}}', '{{website_intel?}}'), '{{recent_news}}', '{{recent_news?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{website_intel}}', '{{website_intel?}}'), '{{recent_news}}', '{{recent_news?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('ci_brief')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- identify-website-visitors-rb2b-warm-outbound: warm_outreach_email: captured_url, profile_data, company_data
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'warm_outreach_email' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{captured_url}}', '{{captured_url?}}'), '{{profile_data}}', '{{profile_data?}}'), '{{company_data}}', '{{company_data?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{captured_url}}', '{{captured_url?}}'), '{{profile_data}}', '{{profile_data?}}'), '{{company_data}}', '{{company_data?}}') || ' If a section''s data is empty, skip that section.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'identify-website-visitors-rb2b-warm-outbound'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('warm_outreach_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- local-agency-audit-and-pitch: audit_pitch: meta_description
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'audit_pitch' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{meta_description}}', '{{meta_description?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{meta_description}}', '{{meta_description?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('audit_pitch')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- open-roles-and-headcount-from-company-url: hiring_velocity_brief: staff_total, open_roles
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'hiring_velocity_brief' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{staff_total}}', '{{staff_total?}}'), '{{open_roles}}', '{{open_roles?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{staff_total}}', '{{staff_total?}}'), '{{open_roles}}', '{{open_roles?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('hiring_velocity_brief')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- personalize-b2b-outreach-by-tech-stack-sentiment: tech_sentiment: recent_posts; tailored_outreach: tech_stack
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'tech_sentiment' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{recent_posts}}', '{{recent_posts?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{recent_posts}}', '{{recent_posts?}}') || ' If a section''s data is empty, skip that section.'), false)
          WHEN elem->>'id' = 'tailored_outreach' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{tech_stack}}', '{{tech_stack?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{tech_stack}}', '{{tech_stack?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('tech_sentiment', 'tailored_outreach')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- personalize-emails-by-company-icp: icp_and_proof_points: meta_tags
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'icp_and_proof_points' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{meta_tags}}', '{{meta_tags?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{meta_tags}}', '{{meta_tags?}}') || ' If a section''s data is empty, skip that section.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'personalize-emails-by-company-icp'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('icp_and_proof_points')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- personalize-emails-press-customers-jobs: signal_email: press_clips, open_jobs
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'signal_email' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{press_clips}}', '{{press_clips?}}'), '{{open_jobs}}', '{{open_jobs?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{press_clips}}', '{{press_clips?}}'), '{{open_jobs}}', '{{open_jobs?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('signal_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- personalize-outbound-by-prospect-challenges: prospect_challenges: industry_search
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'prospect_challenges' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{industry_search}}', '{{industry_search?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{industry_search}}', '{{industry_search?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('prospect_challenges')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- salesforce-crm-reengagement-table: reengagement_fit: recent_news; reengagement_payload: recent_news
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'reengagement_fit' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{recent_news}}', '{{recent_news?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{recent_news}}', '{{recent_news?}}') || ' If a section''s data is empty, skip that section.'), false)
          WHEN elem->>'id' = 'reengagement_payload' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{recent_news}}', '{{recent_news?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{recent_news}}', '{{recent_news?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('reengagement_fit', 'reengagement_payload')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- score-typeform-submissions-personalized-followup: intent_tier: email_status
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'intent_tier' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{email_status}}', '{{email_status?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{email_status}}', '{{email_status?}}') || ' If a section''s data is empty, skip that section.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'score-typeform-submissions-personalized-followup'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('intent_tier')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- warm-intros-through-close-contacts: icp_fit_verdict: account_research
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'icp_fit_verdict' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{account_research}}', '{{account_research?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{account_research}}', '{{account_research?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('icp_fit_verdict')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- web-traffic-seo-intelligence-enrichment: seo_scorecard: meta_tags, website_intel; sitemap_urls leaves depends_on (the prompt never reads it, so an empty sitemap only blocked the step)
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'seo_scorecard' THEN jsonb_set(jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{meta_tags}}', '{{meta_tags?}}'), '{{website_intel}}', '{{website_intel?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{meta_tags}}', '{{meta_tags?}}'), '{{website_intel}}', '{{website_intel?}}') || ' If a section''s data is empty, skip that section.'), false), '{run_settings,depends_on}', coalesce(elem#>'{run_settings,depends_on}', '[]'::jsonb) - 'sitemap_urls', false)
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
    WHERE e->>'id' IN ('seo_scorecard')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- webhook-inbound-lead-scoring-router: icp_score: is_personal, email_status
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'icp_score' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{is_personal}}', '{{is_personal?}}'), '{{email_status}}', '{{email_status?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{is_personal}}', '{{is_personal?}}'), '{{email_status}}', '{{email_status?}}') || ' If a section''s data is empty, skip that section.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'webhook-inbound-lead-scoring-router'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('icp_score')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );

-- write-permissionless-value-messages-b2b-saas: company_type: website_intel; icp_value_audit: website_intel
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'company_type' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{website_intel}}', '{{website_intel?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{website_intel}}', '{{website_intel?}}') || ' If a section''s data is empty, skip that section.'), false)
          WHEN elem->>'id' = 'icp_value_audit' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{website_intel}}', '{{website_intel?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), '{{website_intel}}', '{{website_intel?}}') || ' If a section''s data is empty, skip that section.'), false)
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
    WHERE e->>'id' IN ('company_type', 'icp_value_audit')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%skip that section.%'
  );
