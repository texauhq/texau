import { expect, test } from 'vitest';
import { edition, isHosted } from './edition';

test('edition', () => {
  const key = 'NEXT_PUBLIC_TEXAU_EDITION';
  const previous = process.env[key];
  try {
    delete process.env[key];
    expect(edition()).toBe('hosted');
    expect(isHosted()).toBe(true);
    process.env[key] = 'oss';
    expect(edition()).toBe('oss');
    expect(isHosted()).toBe(false);
    process.env[key] = 'OSS';
    expect(edition()).toBe('hosted');
    process.env[key] = 'hosted';
    expect(edition()).toBe('hosted');
    process.env[key] = '';
    expect(edition()).toBe('hosted');
    process.env[key] = ' oss';
    expect(edition()).toBe('hosted');
  } finally {
    if (previous === undefined) {
      delete process.env[key];
    } else {
      process.env[key] = previous;
    }
  }
});
