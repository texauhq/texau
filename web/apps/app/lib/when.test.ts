import { expect, test } from 'vitest';
import { shortDate, when } from './when';

const now = new Date(2026, 10, 17, 12);

test('shortDate says Today, Yesterday, or day and month', () => {
  expect(shortDate(new Date(2026, 10, 17, 1), now)).toBe('Today');
  expect(shortDate(new Date(2026, 10, 16, 23), now)).toBe('Yesterday');
  expect(shortDate(new Date(2026, 11, 4), now)).toBe('4 Dec');
  expect(shortDate('not a date', now)).toBe('');
});

test('when adds the 24-hour time like the prototype', () => {
  expect(when(new Date(2026, 10, 17, 10, 42), now)).toBe('Today 10:42');
  expect(when(new Date(2026, 10, 16, 9, 5), now)).toBe('Yesterday 09:05');
  expect(when(new Date(2026, 10, 14, 23, 59), now)).toBe('14 Nov 23:59');
  expect(when('not a date', now)).toBe('');
});
