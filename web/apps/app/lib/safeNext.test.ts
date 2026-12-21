import { expect, test } from 'vitest';
import { safeNext } from './safeNext';

test('safeNext keeps a same-site path and rejects the rest', () => {
  expect(safeNext('/workbooks/w1?view=2')).toBe('/workbooks/w1?view=2');
  expect(safeNext(null)).toBe('/workbooks');
  expect(safeNext('/workbooks/w1?view=2#row-3')).toBe('/workbooks/w1?view=2#row-3');
  expect(safeNext('/a?q=x%2520y')).toBe('/a?q=x%20y');
  for (const bad of [
    'https://evil.com',
    '//evil.com',
    '///evil.com',
    '////evil.com',
    '/.//evil.com',
    '/x/..//evil.com',
    '/..//evil.com',
    '/%2e//evil.com',
    '/x/%2e%2e//evil.com',
    '/\\evil.com',
    '/%2F%2Fevil.com',
    '/%2f/evil.com',
    '%2F%2Fevil.com',
    '/%5Cevil.com',
    '\\evil.com',
    '\\\\evil.com',
    'http:evil.com',
    'http:',
    'javascript:alert(1)',
    '/sign-in',
    '/sign-in?redirect_url=/x',
    '/sign-up',
    '/%09/evil.example',
    '/%2509/evil.example',
    '/\n/evil.example',
    '',
  ]) {
    expect(safeNext(bad)).toBe('/workbooks');
  }
});

test('safeNext returns the given fallback for an unsafe value', () => {
  expect(safeNext('https://evil.com', '')).toBe('');
  expect(safeNext(null, '')).toBe('');
  expect(safeNext('/settings', '')).toBe('/settings');
});
