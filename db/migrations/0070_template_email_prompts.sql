-- Outbound copy never carries placeholders. Every AI node that writes an email, message, note, pitch or
-- intro gets "Never use placeholders or square brackets. Do not add a sign-off name." appended to its
-- system prompt, and nodes whose prompt reads no first, full or contact name column also open without a
-- name (users add their own signature in the sending tool). Internal notes and classifiers are left as
-- they are. E-Commerce also loses the made-up price of 50: an unknown unit price stays empty, the
-- break-even count stays empty, and the ROI email leaves out the ROI sentence. Each UPDATE is skipped
-- once its nodes carry the sentence, so the file can run twice.

-- b2b-saas-churn-winback-enrichment: winback_note
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'winback_note' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'b2b-saas-churn-winback-enrichment'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('winback_note')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- contact-companies-of-former-employees: backfill_outreach
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'backfill_outreach' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('backfill_outreach')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- draft-outbound-email-5-unique-personas: persona_emails
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'persona_emails' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- ecommerce-product-pricing-icp-qualifier: roi_pitch_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'roi_pitch_email' THEN jsonb_set(jsonb_set(elem, '{column_config,prompt_config,user_prompt}', to_jsonb(replace(replace(coalesce(elem#>>'{column_config,prompt_config,user_prompt}', ''), '{{unit_price_usd}}', '{{unit_price_usd?}}'), '{{units_needed_to_break_even}}', '{{units_needed_to_break_even?}}')), false), '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name. If the unit price or the unit count is empty, leave out the ROI sentence.'), false)
          WHEN elem->>'id' = 'unit_price_usd' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(replace(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', ''), 'If unavailable, return 50.', 'If unavailable, return an empty string.')), false)
          WHEN elem->>'id' = 'units_needed_to_break_even' THEN jsonb_set(elem, '{column_config,formula}', to_jsonb(replace(coalesce(elem#>>'{column_config,formula}', ''), 'CEIL(COALESCE({{service_price_usd}}, 0) / MAX(COALESCE({{unit_price_usd}}, 1), 1))', 'IF(COALESCE({{unit_price_usd}}, 0) > 0, CEIL(COALESCE({{service_price_usd}}, 0) / {{unit_price_usd}}), "")')), false)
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
    WHERE e->>'id' IN ('roi_pitch_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- enrich-inbound-leads-personalized-emails: personalized_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'personalized_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'enrich-inbound-leads-personalized-emails'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('personalized_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- find-champions-at-target-accounts: personalized_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'personalized_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('personalized_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- find-local-businesses-google-maps-enrich: local_pitch
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'local_pitch' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('local_pitch')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- find-outreach-companies-hiring-icp: hiring_pitch
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'hiring_pitch' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('hiring_pitch')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- find-recently-hired-decision-makers: new_hire_outreach
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'new_hire_outreach' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- find-smb-contacts-and-write-compliment: smb_compliment
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'smb_compliment' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- identify-website-visitors-rb2b-warm-outbound: warm_outreach_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'warm_outreach_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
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
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- linkedin-post-engagers-outbound: outreach_note
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'outreach_note' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'linkedin-post-engagers-outbound'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('outreach_note')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- local-agency-audit-and-pitch: audit_pitch
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'audit_pitch' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- onboard-new-hires-google-sheets: welcome_intro
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'welcome_intro' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'onboard-new-hires-google-sheets'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('welcome_intro')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- outbound-competitor-displacement-tech-stack: displacement_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'displacement_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('displacement_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- personalize-b2b-outreach-by-tech-stack-sentiment: tailored_outreach
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'tailored_outreach' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('tailored_outreach')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- personalize-emails-by-company-icp: personalized_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'personalized_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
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
    WHERE e->>'id' IN ('personalized_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- personalize-emails-by-target-personas: persona_personalized_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'persona_personalized_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('persona_personalized_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- personalize-emails-press-customers-jobs: signal_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'signal_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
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
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- personalize-outbound-by-prospect-challenges: pain_led_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'pain_led_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('pain_led_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- personalize-outbound-to-former-bosses: former_boss_email_copy
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'former_boss_email_copy' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('former_boss_email_copy')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- podcast-guest-and-host-outreach: pitch_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'pitch_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('pitch_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- prep-prospect-csv-for-smartlead-campaign: ai_icebreaker
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'ai_icebreaker' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'prep-prospect-csv-for-smartlead-campaign'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('ai_icebreaker')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- recruit-github-contributors-rest-http: recruiting_outreach
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recruiting_outreach' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'recruit-github-contributors-rest-http'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('recruiting_outreach')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- recruit-sales-managers-decision-makers: recruiting_outreach
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'recruiting_outreach' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('recruiting_outreach')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- salesforce-crm-reengagement-table: reengagement_payload
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'reengagement_payload' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('reengagement_payload')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- score-typeform-submissions-personalized-followup: personalized_followup
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'personalized_followup' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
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
    WHERE e->>'id' IN ('personalized_followup')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- warm-intros-through-close-contacts: warm_intro_request
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'warm_intro_request' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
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
    WHERE e->>'id' IN ('warm_intro_request')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- write-permissionless-value-messages-b2b-saas: permissionless_value_message
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'permissionless_value_message' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name. Open without a name.'), false)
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
    WHERE e->>'id' IN ('permissionless_value_message')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

-- write-personalized-emails-from-website-data: personalized_email
UPDATE public."TableTemplate"
SET nodes = (
      SELECT jsonb_agg(
        CASE
          WHEN elem->>'id' = 'personalized_email' THEN jsonb_set(elem, '{column_config,prompt_config,system_prompt}', to_jsonb(coalesce(elem#>>'{column_config,prompt_config,system_prompt}', '') || ' Never use placeholders or square brackets. Do not add a sign-off name.'), false)
          ELSE elem
        END
        ORDER BY ord
      )
      FROM jsonb_array_elements(nodes) WITH ORDINALITY AS t(elem, ord)
    ),
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" = 'write-personalized-emails-from-website-data'
  AND jsonb_typeof(nodes) = 'array'
  AND EXISTS (
    SELECT 1
    FROM jsonb_array_elements(nodes) AS e
    WHERE e->>'id' IN ('personalized_email')
      AND coalesce(e#>>'{column_config,prompt_config,system_prompt}', '') NOT LIKE '%Never use placeholders or square brackets.%'
  );

