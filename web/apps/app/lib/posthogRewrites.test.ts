import { expect, test } from 'vitest';
import { posthogRewrites } from '@repo/next-config';

const hosted = posthogRewrites({
  NEXT_PUBLIC_POSTHOG_HOST: 'https://us.i.posthog.com',
});

test('hosted keeps the ingest rewrites when the key is unset', () => {
  expect(posthogRewrites({})).toEqual(hosted);
  expect(hosted.map((rule) => rule.source)).toEqual([
    '/ingest/static/:path*',
    '/ingest/:path*',
    '/ingest/decide',
  ]);
});

test('oss omits the ingest rewrites unless the key is set', () => {
  expect(
    posthogRewrites({ NEXT_PUBLIC_TEXAU_EDITION: 'oss' })
  ).toEqual([]);
  expect(
    posthogRewrites({
      NEXT_PUBLIC_TEXAU_EDITION: 'oss',
      NEXT_PUBLIC_POSTHOG_KEY: 'phc_test',
      NEXT_PUBLIC_POSTHOG_HOST: 'https://eu.i.posthog.com',
    }).map((rule) => rule.destination)
  ).toEqual([
    'https://eu-assets.i.posthog.com/static/:path*',
    'https://eu.i.posthog.com/:path*',
    'https://eu.i.posthog.com/decide',
  ]);
});
