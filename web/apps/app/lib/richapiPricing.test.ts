import { expect, test } from 'vitest';
import { richApiPublishedRateLabel } from './richapiPricing';

test('labels rates published for exact RichAPI call and result endpoints', () => {
  expect(richApiPublishedRateLabel('texau-profile-comments', true)).toBe('RichAPI rate: 2 credits per call');
  expect(richApiPublishedRateLabel('texau-post-keyword-search', true)).toBe('RichAPI rate: 0.1 credits per result');
  expect(richApiPublishedRateLabel('texau-normalize-company', true)).toBe('RichAPI rate: 0.5 credits per call');
});

test('hides hosted, undocumented alias, and conditional rates', () => {
  expect(richApiPublishedRateLabel('texau-profile-comments', false)).toBeNull();
  expect(richApiPublishedRateLabel('texau-company-enricher', true)).toBeNull();
  expect(richApiPublishedRateLabel('texau-enrich-profile', true)).toBeNull();
  expect(richApiPublishedRateLabel('unknown-action', true)).toBeNull();
});
