/**
 * Verified RichAPI rates for catalog actions whose request URLs exactly match
 * a path in the provider's OpenAPI pricing extensions. Refresh against the
 * provider OpenAPI document and the exported ActionRegistry URLs.
 */
type PublishedRate = { credits: number; unit: 'call' | 'result' };

const PATH_RATE: Record<string, PublishedRate> = {
  '/directory_yellowpages': { credits: 0.01, unit: 'result' },
  '/email_finder': { credits: 5, unit: 'call' },
  '/enrich_company': { credits: 1, unit: 'call' },
  '/extract_urls_emails': { credits: 0.5, unit: 'call' },
  '/find_personal_email': { credits: 5, unit: 'call' },
  '/find_redirect': { credits: 1, unit: 'call' },
  '/find_sitemap_urls': { credits: 1, unit: 'call' },
  '/find_website_by_company_name': { credits: 1, unit: 'call' },
  '/web_json_ld': { credits: 1, unit: 'call' },
  '/web_meta_tags': { credits: 1, unit: 'call' },
  '/google_maps_places_scraper_keyword': { credits: 0.1, unit: 'result' },
  '/google_maps_places_scraper_sync_using_url': { credits: 0.1, unit: 'result' },
  '/identify_email_type': { credits: 0.5, unit: 'call' },
  '/normalize_company': { credits: 0.5, unit: 'call' },
  '/normalize_phone': { credits: 0.5, unit: 'call' },
  '/phone_finder': { credits: 25, unit: 'call' },
  '/post_activities': { credits: 3, unit: 'call' },
  '/post_details': { credits: 1, unit: 'call' },
  '/post_keyword_search': { credits: 0.1, unit: 'result' },
  '/predict_gender': { credits: 1, unit: 'call' },
  '/profile_activities': { credits: 2, unit: 'call' },
  '/search_bing': { credits: 1, unit: 'call' },
  '/slack_channel_members': { credits: 2, unit: 'call' },
  '/email_verifier': { credits: 2, unit: 'call' },
  '/web_emails': { credits: 2, unit: 'call' },
  '/web_pixels': { credits: 1, unit: 'call' },
  '/web_scrape': { credits: 1, unit: 'call' },
  '/website_intelligence': { credits: 5, unit: 'call' },
  '/web_social_links': { credits: 1, unit: 'call' },
  '/web_tech_stack': { credits: 1, unit: 'call' },
  '/youtube_channel': { credits: 1, unit: 'call' },
  '/youtube_channel_videos': { credits: 2, unit: 'call' },
  '/youtube_search': { credits: 1, unit: 'call' },
  '/youtube_video': { credits: 1, unit: 'call' },
};

// Maps only exact action URL paths from actions.jsonl after removing `/api/v1`.
// This intentionally excludes undocumented aliases and the conditional
// `/enrich_profile` rate, which varies with requested optional components.
const ACTION_PATH: Record<string, string> = {
  'texau-directory-yellowpages': '/directory_yellowpages',
  'texau-email-finder-linkedin': '/email_finder',
  'texau-email-finder-name-domain': '/email_finder',
  'texau-enrich-company': '/enrich_company',
  'texau-extract-urls-emails': '/extract_urls_emails',
  'texau-find-personal-email': '/find_personal_email',
  'texau-find-redirect': '/find_redirect',
  'texau-find-sitemap-urls': '/find_sitemap_urls',
  'texau-find-website-by-company-name': '/find_website_by_company_name',
  'texau-get-web-json-ld': '/web_json_ld',
  'texau-get-web-meta-tags': '/web_meta_tags',
  'texau-google-maps-places-scraper-sync': '/google_maps_places_scraper_keyword',
  'texau-google-maps-places-scraper-sync-using-url': '/google_maps_places_scraper_sync_using_url',
  'texau-identify-emails-type': '/identify_email_type',
  'texau-normalize-company': '/normalize_company',
  'texau-normalize-phone': '/normalize_phone',
  'texau-phone-finder': '/phone_finder',
  'texau-post-comments': '/post_activities',
  'texau-post-details': '/post_details',
  'texau-post-keyword-search': '/post_keyword_search',
  'texau-post-reactions': '/post_activities',
  'texau-predict-gender': '/predict_gender',
  'texau-profile-comments': '/profile_activities',
  'texau-profile-posts': '/profile_activities',
  'texau-profile-reactions': '/profile_activities',
  'texau-search-bing': '/search_bing',
  'texau-slack-channel-members': '/slack_channel_members',
  'texau-verify-email': '/email_verifier',
  'texau-web-emails': '/web_emails',
  'texau-web-pixels': '/web_pixels',
  'texau-web-scrape': '/web_scrape',
  'texau-website-intelligence-stringified': '/website_intelligence',
  'texau-web-social-links': '/web_social_links',
  'texau-web-tech-stack': '/web_tech_stack',
  'texau-youtube-channel': '/youtube_channel',
  'texau-youtube-channel-videos': '/youtube_channel_videos',
  'texau-youtube-search': '/youtube_search',
  'texau-youtube-video-details': '/youtube_video',
};

export function richApiPublishedRateLabel(
  actionKey: string | null | undefined,
  richApiRequired: boolean,
): string | null {
  if (!richApiRequired || !actionKey) return null;
  const path = ACTION_PATH[actionKey];
  if (!path) return null;
  const rate = PATH_RATE[path];
  if (!rate) return null;
  const creditLabel = rate.credits === 1 ? 'credit' : 'credits';
  return `RichAPI rate: ${rate.credits} ${creditLabel} per ${rate.unit}`;
}
