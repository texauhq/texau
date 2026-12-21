import { expect, test } from 'vitest';

import { greeting as greetingFn } from './listCopy';
test('greeting uses the first name when present', () => {
  expect(greetingFn('Ana')).toBe('Welcome, Ana. Start with a template or a blank workbook.');
  expect(greetingFn(undefined)).toBe('Welcome. Start with a template or a blank workbook.');
});
