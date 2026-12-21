-- Live runs on 2026-12-11 showed two templates that cannot produce output:
-- the Maps reviews endpoint (google_maps_reviews_scraper_sync) returns 404 from RichAPI,
-- and the YouTube video action returns no captions. Turn both off until the provider is fixed.
UPDATE public."TableTemplate"
SET "isActive" = false,
    "updatedAt" = CURRENT_TIMESTAMP
WHERE "templateKey" IN (
    'google-maps-local-businesses-sales-pitches',
    'youtube-video-transcripts-ai-insights'
)
AND "isSystemTemplate" = true;
