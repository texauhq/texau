import { expect, test } from 'vitest';
import { mergeSearchResults, searchTerms } from './actionSearch';

test('work email adds finder synonyms', () => {
  expect(searchTerms('work email')).toContain('email finder');
});
test('plain query stays alone', () => {
  expect(searchTerms('Hunter')).toEqual(['Hunter']);
});
test('no duplicates, max 3', () => {
  const t = searchTerms('phone');
  expect(new Set(t).size).toBe(t.length);
  expect(t.length).toBeLessThanOrEqual(3);
});
test('merge keeps direct first and dedupes', () => {
  const a = { id: '1', displayName: 'A' };
  const b = { id: '2', displayName: 'B' };
  expect(mergeSearchResults([[a], [a, b]], () => 0)).toEqual([a, b]);
});
test('terms dedupe case-insensitively', () => {
  const lower = searchTerms('Phone').map((t) => t.toLowerCase());
  expect(new Set(lower).size).toBe(lower.length);
});
