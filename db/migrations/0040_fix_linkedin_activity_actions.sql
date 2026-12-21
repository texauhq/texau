-- RichAPI rejected six LinkedIn activity actions on every row (provider replies from QA):
--   profile_activities: "Unknown input field(s): paginationToken" (it takes pagination_token)
--   profile_activities and post_activities without limit: "limit must be at least 1."

-- Profile Posts: snake_case pagination token.
UPDATE public."ActionRegistry"
SET "actionConfig" = jsonb_set("actionConfig", '{body}',
      (("actionConfig"->'body') - 'paginationToken') || '{"pagination_token": "{{cursor}}"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-profile-posts'
  AND ("actionConfig"->'body') ? 'paginationToken';

-- Profile Comments and Profile Reactions: send a page size and page with the token.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('body', ("actionConfig"->'body') || '{"limit": "{{limit}}", "pagination_token": "{{cursor}}"}'::jsonb)
      || jsonb_build_object('pagination', '{"type": "cursor", "max_count": 1000, "page_size": 50, "next_value_path": "$.paginationToken"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" IN ('texau-profile-comments', 'texau-profile-reactions')
  AND NOT (("actionConfig"->'body') ? 'limit');

-- Post Reactions: same, with the camelCase token post_activities takes.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig"
      || jsonb_build_object('body', ("actionConfig"->'body') || '{"limit": "{{limit}}", "paginationToken": "{{cursor}}"}'::jsonb)
      || jsonb_build_object('pagination', '{"type": "cursor", "max_count": 2500, "page_size": 50, "next_value_path": "$.paginationToken"}'::jsonb),
    "updatedAt" = now()
WHERE "actionKey" = 'texau-post-reactions'
  AND NOT (("actionConfig"->'body') ? 'limit');
