import { describe, expect, it } from 'vitest';
import { formatLongDate } from './dateUtils';

describe('formatLongDate', () => {
    it.each([
        [1, '1st'], [2, '2nd'], [3, '3rd'], [4, '4th'], [11, '11th'], [12, '12th'], [13, '13th'],
        [21, '21st'], [22, '22nd'], [23, '23rd'], [31, '31st'],
    ])('day %i is %s', (day, ord) => {
        expect(formatLongDate(new Date(2026, 11, day))).toBe(`${ord} December 2026`);
    });
    it('accepts ISO strings and unix ms', () => {
        expect(formatLongDate(new Date(2026, 0, 5, 12).toISOString())).toBe('5th January 2026');
        expect(formatLongDate(new Date(2026, 5, 18, 12).getTime())).toBe('18th June 2026');
    });
    it('returns empty string for invalid or empty input', () => {
        expect(formatLongDate('')).toBe('');
        expect(formatLongDate(null)).toBe('');
        expect(formatLongDate('nope')).toBe('');
    });
});

import { formatDateTime } from './dateUtils';

describe('formatDateTime', () => {
    it('formats day-month, 24h', () => {
        expect(formatDateTime(new Date(2026, 11, 18, 14, 5))).toBe('18 Dec 2026, 14:05');
        expect(formatDateTime(new Date(2026, 0, 3, 0, 0))).toBe('3 Jan 2026, 00:00');
    });
    it('returns empty string for invalid input', () => {
        expect(formatDateTime('')).toBe('');
        expect(formatDateTime('nope')).toBe('');
    });
});

describe('formatLongDate bare calendar day', () => {
    it('keeps the same day in every time zone', () => {
        expect(formatLongDate('2026-12-12')).toBe('12th December 2026');
    });
});
