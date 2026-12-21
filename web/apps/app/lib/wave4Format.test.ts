import { expect, test } from 'vitest';
import {
  fillRatePercent,
  formatDuration,
  personName,
  purgeDays,
  purgeLabel,
} from './wave4Format';

const item = (actionId: string, attempts: number, found: number, notFound: number, fillRate: number) => ({
  actionId, actionKey: actionId, actionName: actionId, attempts, found, notFound, failed: 0, fillRate,
});

test('formatDuration', () => {
  expect(formatDuration('2026-01-01T00:00:00Z')).toBe('');
  expect(formatDuration('2026-01-01T00:00:00Z', '2026-01-01T00:00:42Z')).toBe('42s');
  expect(formatDuration('2026-01-01T00:00:00Z', '2026-01-01T00:01:05Z')).toBe('1m 05s');
  expect(formatDuration('2026-01-01T00:00:00Z', '2026-01-01T02:03:00Z')).toBe('2h 03m');
  expect(formatDuration('2026-01-01T01:00:00Z', '2026-01-01T00:00:00Z')).toBe('');
});

test('purge days round up and clamp', () => {
  const now = Date.parse('2026-01-01T00:00:00Z');
  expect(purgeDays('2026-01-31T00:00:00Z', now)).toBe(30);
  expect(purgeDays('2026-01-01T06:00:00Z', now)).toBe(1);
  expect(purgeDays('2025-12-01T00:00:00Z', now)).toBe(0);
  expect(purgeLabel('2026-01-02T00:00:00Z', now)).toBe('Purges in 1 day');
  expect(purgeLabel('2026-01-11T00:00:00Z', now)).toBe('Purges in 10 days');
  expect(purgeLabel('2025-12-01T00:00:00Z', now)).toBe('Purges today');
});

test('fill rate prefers workspace, falls back to global, else null', () => {
  const ws = [item('a', 10, 7, 3, 0.7), item('b', 0, 0, 0, 0), item('d', 5, 0, 0, 0)];
  const gl = [item('a', 100, 50, 50, 0.5), item('b', 100, 72, 28, 0.72), item('d', 30, 3, 27, 0.1)];
  expect(fillRatePercent('a', ws, gl)).toBe(70);
  expect(fillRatePercent('b', ws, gl)).toBe(72);
  expect(fillRatePercent('d', ws, gl)).toBe(10);
  expect(fillRatePercent('zzz', ws, gl)).toBeNull();
  expect(fillRatePercent('a', undefined, undefined)).toBeNull();
});

test('personName', () => {
  expect(personName(undefined)).toBe('—');
  expect(personName({ email: 'a@b.c', firstName: '', lastName: '' })).toBe('a@b.c');
  expect(personName({ email: 'a@b.c', firstName: 'Ada', lastName: 'L' })).toBe('Ada L');
});
