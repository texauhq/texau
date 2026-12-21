import { expect, test } from 'vitest';
import {
  catalogDescription,
  runsOnTexauCredits,
  TEXAU_SERVICE_PACKAGES,
} from './texauServices';

test('RichAPI, AI Ark and the AI providers run on TexAu credits on hosted only', () => {
  for (const key of [
    'richapi',
    'texau-v3-package',
    'ai-ark',
    'openrouter',
    'openai',
    'anthropic',
    'gemini',
    'perplexity',
  ]) {
    expect(TEXAU_SERVICE_PACKAGES.has(key)).toBe(true);
    expect(runsOnTexauCredits(key, false)).toBe(true);
    expect(runsOnTexauCredits(key, true)).toBe(false);
  }
});

test('the key check ignores case, and other tools keep their own key', () => {
  expect(runsOnTexauCredits('OpenRouter', false)).toBe(true);
  for (const key of ['HubspotPackage', 'SmartleadPackage', 'lemlist-package', '', undefined, null]) {
    expect(runsOnTexauCredits(key, false)).toBe(false);
  }
});

test.each([
  [
    'Search decision-makers by job title and keywords using your own AI Ark API key.',
    'Search decision-makers by job title and keywords.',
  ],
  [
    'B2B people and company search powered by AI Ark (use your own AI Ark API key).',
    'B2B people and company search powered by AI Ark.',
  ],
  [
    'Connect your RichAPI account to run enrichments using your own RichAPI key (no TexAu credits charged).',
    'Connect your RichAPI account to run enrichments.',
  ],
])('hosted drops the own-key claim of a catalog description: %s', (text, want) => {
  expect(catalogDescription(text, false)).toBe(want);
  expect(catalogDescription(text, true)).toBe(text);
});

test('other descriptions stay as they are', () => {
  const text = 'List member IDs with your own HubSpot API key.';
  expect(catalogDescription(text, false)).toBe(text);
  expect(catalogDescription(undefined, false)).toBeUndefined();
});
