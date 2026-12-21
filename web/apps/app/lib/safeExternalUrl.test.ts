import { afterEach, expect, test, vi } from 'vitest';
import { openExternalUrl, safeExternalUrl } from './safeExternalUrl';

afterEach(() => {
  vi.restoreAllMocks();
});

test('safeExternalUrl accepts only http and https', () => {
  expect(safeExternalUrl('https://example.com/a?b=1#c')).toBe('https://example.com/a?b=1#c');
  expect(safeExternalUrl(' http://example.com ')).toBe('http://example.com/');
  for (const bad of [
    'javascript:alert(1)',
    'JavaScript:alert(1)',
    ' javascript:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'file:///etc/passwd',
    'vbscript:x',
    '/relative',
    'example.com',
    '',
    null,
    42,
  ]) {
    expect(safeExternalUrl(bad)).toBeNull();
  }
});

test('openExternalUrl opens safe URLs and ignores the rest', () => {
  const open = vi.spyOn(window, 'open').mockReturnValue(null);
  expect(openExternalUrl('javascript:alert(1)')).toBe(false);
  expect(open).not.toHaveBeenCalled();
  expect(openExternalUrl('https://example.com')).toBe(true);
  expect(open).toHaveBeenCalledWith('https://example.com/', '_blank', 'noopener,noreferrer');
});
