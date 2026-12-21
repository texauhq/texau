-- Shared checks for reference data in both editions.
DO $$
DECLARE
    leaked text;
BEGIN
    IF EXISTS (SELECT 1 FROM public."AIModel" WHERE name ILIKE 'TexAu %') THEN
        RAISE EXCEPTION 'TexAu-branded AI models must not be in the public seed';
    END IF;

    SELECT string_agg(DISTINCT src, ', ') INTO leaked FROM (
        SELECT 'ActionRegistry:' || "actionKey" AS src FROM public."ActionRegistry" r
            WHERE r::text ~* 'https?://([a-z0-9-]+\.)*texau\.(com|in|app)\M'
        UNION ALL
        SELECT 'ActionPackage:' || "packageKey" FROM public."ActionPackage" p
            WHERE p::text ~* 'https?://([a-z0-9-]+\.)*texau\.(com|in|app)\M'
        UNION ALL
        SELECT 'TableTemplate:' || "templateKey" FROM public."TableTemplate" t
            WHERE t::text ~* 'https?://([a-z0-9-]+\.)*texau\.(com|in|app)\M'
        UNION ALL
        SELECT 'Plan:' || key FROM public."Plan"
            WHERE "stripePriceIdMonthly" IS NOT NULL OR "stripePriceIdYearly" IS NOT NULL OR "stripeProductId" IS NOT NULL
    ) s;
    IF leaked IS NOT NULL THEN
        RAISE EXCEPTION 'seed filter left TexAu-specific data in: %', leaked;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM public."ActionPackage" WHERE "packageKey" = 'richapi') THEN
        RAISE EXCEPTION 'richapi package is required';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM public."ActionPackage"
        WHERE "packageKey" = 'richapi'
          AND "testConfig"->>'endpoint' = 'https://api.richapi.ai/api/v1/usage/allowance'
    ) THEN
        RAISE EXCEPTION 'richapi key check must use /api/v1/usage/allowance';
    END IF;

    IF EXISTS (
        SELECT 1 FROM public."ActionRegistry"
        WHERE "actionConfig"::text ~ 'apify_api_[A-Za-z0-9]{8}'
    ) THEN
        RAISE EXCEPTION 'seed filter left an embedded provider token in ActionRegistry';
    END IF;

    IF EXISTS (SELECT 1 FROM public."ActionRegistry" WHERE NOT "isActive" AND "actionKey" <> 'b2b-enrichment-enrich-contact') THEN
        RAISE EXCEPTION 'inactive ActionRegistry rows must not ship';
    END IF;
    IF EXISTS (
        SELECT 1 FROM public."ActionPackage" p
        WHERE "packageKey" NOT IN ('ApifyPackage', 'richapi', 'openrouter')
          AND NOT EXISTS (SELECT 1 FROM public."ActionRegistry" r WHERE r."packageId" = p.id)
    ) THEN
        RAISE EXCEPTION 'ActionPackage without actions must not ship';
    END IF;

    -- Wholesale rates never ship. One credit per model, except the models that migrations
    -- 0016_openrouter_provider.sql and 0038_replace_retired_openrouter_models.sql price on purpose.
    IF EXISTS (
        SELECT 1 FROM public."AIModel"
        WHERE "inRate" IS NOT NULL
           OR "outRate" IS NOT NULL
           OR "unitRate" IS NOT NULL
           OR "fixedSubscriptionUsd" IS NOT NULL
           OR "expectedMonthlyUnits" IS NOT NULL
           OR "creditUsd" IS NOT NULL
           OR margin IS NOT NULL
           OR ("creditCostEstimate" IS DISTINCT FROM 1
               AND "modelKey" NOT IN ('openai/gpt-4o', 'anthropic/claude-sonnet-4.6', 'google/gemini-3.5-flash'))
    ) THEN
        RAISE EXCEPTION 'AIModel cost columns must be null and creditCostEstimate must be 1 (seed models)';
    END IF;

    -- The export filter writes one credit per action. Fresh installs also apply
    -- native integrations, migration 0057 and seed 0014. Match their public defaults.
    IF EXISTS (
        SELECT 1 FROM public."ActionRegistry"
        WHERE "pricingConfig"#>>'{credits,basic}' IS DISTINCT FROM '1'
          AND ("actionKey", "pricingConfig"->'credits') IS DISTINCT FROM
              ('texau-lead-search', '{"basic":0,"per_record":1,"success_only":false}'::jsonb)
          AND ("actionKey", "pricingConfig"->'credits') IS DISTINCT FROM
              ('slack-list-channel-members', '{"basic":0,"success_only":false}'::jsonb)
          AND "actionKey" NOT IN (
            'attio-add-list-entry', 'attio-assert-record', 'attio-create-note', 'attio-get-record',
            'attio-query-records', 'gong-get-calls-extensive', 'gong-get-call-transcript', 'gong-list-calls',
            'google-docs-append-text', 'google-docs-create-document', 'google-docs-get-document',
            'google-docs-replace-placeholders', 'google-sheets-append-rows', 'google-sheets-get-metadata',
            'google-sheets-read-range', 'google-sheets-update-range', 'intercom-add-contact-note',
            'intercom-get-conversation', 'intercom-search-contacts', 'intercom-tag-contact',
            'intercom-update-contact', 'salesforce-batch-upsert', 'salesforce-create-lead',
            'salesforce-get-record', 'salesforce-soql-query', 'salesforce-update-record',
            'salesforce-upsert-contact', 'slack-list-channels', 'slack-lookup-user-by-email',
            'slack-reply-in-thread', 'slack-send-channel-message'
          )
    ) THEN
        RAISE EXCEPTION 'ActionRegistry credits.basic must be 1 for seeded actions (real prices must not ship)';
    END IF;

    IF EXISTS (
        SELECT 1 FROM public."ActionRegistry" r
        WHERE EXISTS (
            SELECT 1
            FROM jsonb_object_keys(coalesce(r."pricingConfig", '{}'::jsonb)) AS k
            WHERE lower(k) NOT IN ('credits', 'rate_limit_per_minute', 'rate_limit_per_day')
        )
    ) THEN
        RAISE EXCEPTION 'pricingConfig has a key outside the public allowlist';
    END IF;

    IF EXISTS (
        SELECT 1 FROM public."ActionRegistry" r
        WHERE jsonb_typeof(r."pricingConfig"->'credits') = 'object'
          AND EXISTS (
            SELECT 1
            FROM jsonb_object_keys(r."pricingConfig"->'credits') AS k
            WHERE lower(k) NOT IN ('basic', 'success_only')
              AND (r."actionKey", r."pricingConfig"->'credits') IS DISTINCT FROM
                  ('texau-lead-search', '{"basic":0,"per_record":1,"success_only":false}'::jsonb)
          )
    ) THEN
        RAISE EXCEPTION 'credits object has a key outside basic and success_only';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM public."ActionRegistry" r
        CROSS JOIN LATERAL regexp_matches(lower(r::text), 'linkedin\.com/in/([a-z0-9_%.-]+)', 'g') AS m
        WHERE m[1] NOT IN ('janedoe', 'johnsmith', 'johndoe', 'john', 'jane', 'username')
    ) THEN
        RAISE EXCEPTION 'ActionRegistry contains a non-example LinkedIn profile slug';
    END IF;
END $$;
