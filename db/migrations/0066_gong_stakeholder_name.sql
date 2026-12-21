-- The LinkedIn finder and Slack both receive the single name extracted by 0031.
WITH copy AS (
    SELECT 'Send a Stakeholder Name from Gong to Slack' AS title,
           'Find one stakeholder mentioned in a Gong transcript who missed the call. Look up their LinkedIn profile and send only their full name to Slack.' AS summary,
           'Tell the deal team who came up in the call so they can decide whom to contact next.' AS purpose
)
UPDATE public."TableTemplate"
SET "templateName" = title,
    description = summary,
    "useCase" = purpose,
    metadata = metadata || jsonb_build_object('name', title, 'description', summary, 'use_case', purpose),
    nodes = replace(replace(nodes::text, '"name": "Extracted Stakeholders"', '"name": "Stakeholder Name"'),
                    '"name": "Post Multi-Thread Brief to Slack"', '"name": "Post Stakeholder Name to Slack"')::jsonb,
    "graphStructure" = replace(replace("graphStructure"::text, '"name": "Extracted Stakeholders"', '"name": "Stakeholder Name"'),
                               '"name": "Post Multi-Thread Brief to Slack"', '"name": "Post Stakeholder Name to Slack"')::jsonb
                       || jsonb_build_object('workflow', title, 'description', summary),
    "updatedAt" = CURRENT_TIMESTAMP
FROM copy
WHERE "templateKey" = 'streamline-multi-threading-gong-sales-calls'
  AND "isSystemTemplate"
  AND nodes @> '[{"id":"slack_summary","column_config":{"input_mapping":{"text":"stakeholders"}}}]';
