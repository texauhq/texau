import { expect, test } from 'vitest';
import { sameOriginPath, safeReturnUrl } from './sameOriginPath';

const BAD = [
  '/%09/evil.example',
  '/%2509/evil.example',
  '/%252509/evil.example',
  '/%0a/evil.example',
  '/\n/evil.example',
  '/\r/evil.example',
  '/\t/evil.example',
  '/ /evil.example',
  '/\u007f/evil.example',
  '//evil.example',
  '///evil.example',
  '////evil.example',
  '/.//evil.com',
  '/x/..//evil.com',
  '/..//evil.com',
  '/%2e//evil.com',
  '/x/%2e%2e//evil.com',
  '/%2F/evil.example',
  '/%2f/evil.example',
  '/%2F%2Fevil.example',
  '/%252F/evil.example',
  '/\\evil.example',
  '/%5Cevil.example',
  '\\evil.example',
  '\\\\evil.example',
  'https://evil.example/x',
  'http://evil.example/x',
  'http:evil.example',
  'http:',
  'javascript:alert(1)',
  'evil.example',
  '',
];

test('sameOriginPath rejects off-site, control-character and backslash values', () => {
  for (const bad of BAD) {
    expect(sameOriginPath(bad, '/fallback')).toBe('/fallback');
  }
  expect(sameOriginPath(null, '/fallback')).toBe('/fallback');
  expect(sameOriginPath(undefined, '/fallback')).toBe('/fallback');
});

test('sameOriginPath keeps normal paths with query and hash', () => {
  expect(sameOriginPath('/workbooks', '/f')).toBe('/workbooks');
  expect(sameOriginPath('/workbooks/w1?view=2&x=a%20b#row-3', '/f')).toBe(
    '/workbooks/w1?view=2&x=a%20b#row-3'
  );
  expect(sameOriginPath('/search?q=100%', '/f')).toBe('/search?q=100%');
  expect(sameOriginPath('/sign-in?redirect_url=%2Fworkbooks', '/f')).toBe(
    '/sign-in?redirect_url=%2Fworkbooks'
  );
});

test('safeReturnUrl accepts relative app paths and rejects unsafe or auth routes', () => {
  expect(safeReturnUrl('/workbooks/wb1/t1?view=2')).toBe(
    '/workbooks/wb1/t1?view=2'
  );
  expect(safeReturnUrl('/landing?next=%2Fworkbooks%2Fwb1%2Ft1', '/landing')).toBe(
    '/landing?next=%2Fworkbooks%2Fwb1%2Ft1'
  );
  for (const bad of [...BAD, '/sign-in', '/sign-in?redirect_url=/x', '/sign-up', '/sign-up/verify']) {
    expect(safeReturnUrl(bad)).toBe('');
    expect(safeReturnUrl(bad, '/landing')).toBe('/landing');
  }
});
