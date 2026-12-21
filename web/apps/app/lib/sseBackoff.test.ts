import { expect, test } from 'vitest';
import { reconnectDelayMs } from './sseBackoff';

test('the delay doubles from one second and is capped at thirty', () => {
  expect([0, 1, 2, 3, 4, 5, 6, 10].map((n) => reconnectDelayMs(n, 1))).toEqual([
    1000, 2000, 4000, 8000, 16000, 30000, 30000, 30000,
  ]);
});

test('jitter keeps the delay between half and the full ceiling', () => {
  expect(reconnectDelayMs(2, 0)).toBe(2000);
  expect(reconnectDelayMs(2, 0.5)).toBe(3000);
  expect(reconnectDelayMs(2, 1)).toBe(4000);
});
