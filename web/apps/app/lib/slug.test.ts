import { expect, test } from 'vitest';
import { autoSlug, isSlugShape, slugFrom } from './slug';

test('slugFrom turns a workspace name into a url slug', () => {
  expect(slugFrom('Acme Growth Inc.')).toBe('acme-growth-inc');
  expect(slugFrom('  ')).toBe('');
  expect(slugFrom('Été 2026')).toBe('ete-2026');
});

test('slugFrom caps the slug at 40 characters without a trailing dash', () => {
  expect(slugFrom('a'.repeat(50))).toBe('a'.repeat(40));
  expect(slugFrom(`${'a'.repeat(39)} bcd`)).toBe('a'.repeat(39));
});

test('autoSlug and isSlugShape follow the backend rule', () => {
  expect(autoSlug('A')).toBe('a-workspace');
  expect(autoSlug('日本語')).toBe('');
  expect(isSlugShape('acme-growth')).toBe(true);
  for (const bad of ['ab', 'acme-', '-acme', 'a--b', 'Acme', 'a'.repeat(41)]) {
    expect(isSlugShape(bad)).toBe(false);
  }
});
