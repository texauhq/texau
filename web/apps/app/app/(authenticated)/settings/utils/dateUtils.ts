/**
 * Shared date utility functions for settings pages
 */

/**
 * Format a date string to relative time (e.g., "2 days ago", "Just now")
 * @param dateString - ISO date string
 * @returns Formatted relative time string
 */
export const getTimeAgo = (dateString: string): string => {
    const date = new Date(dateString);
    const now = new Date();
    const diffInMs = now.getTime() - date.getTime();
    const diffInSeconds = Math.floor(diffInMs / 1000);
    const diffInMinutes = Math.floor(diffInSeconds / 60);
    const diffInHours = Math.floor(diffInMinutes / 60);
    const diffInDays = Math.floor(diffInHours / 24);
    const diffInWeeks = Math.floor(diffInDays / 7);

    if (diffInWeeks > 0) {
        return `${diffInWeeks} week${diffInWeeks > 1 ? 's' : ''} ago`;
    }
    if (diffInDays > 0) {
        return `${diffInDays} day${diffInDays > 1 ? 's' : ''} ago`;
    }
    if (diffInHours > 0) {
        return `${diffInHours} hour${diffInHours > 1 ? 's' : ''} ago`;
    }
    if (diffInMinutes > 0) {
        return `${diffInMinutes} minute${diffInMinutes > 1 ? 's' : ''} ago`;
    }
    if (diffInSeconds > 0) {
        return `${diffInSeconds} second${diffInSeconds > 1 ? 's' : ''} ago`;
    }
    return 'Just now';
};

/**
 * Format a date string with a prefix (e.g., "Invited 2 days ago")
 * @param dateString - ISO date string
 * @param prefix - Prefix to add before the time (default: "")
 * @returns Formatted string with prefix
 */
export const getTimeAgoWithPrefix = (dateString: string, prefix = ''): string => {
    const timeAgo = getTimeAgo(dateString);
    return prefix ? `${prefix} ${timeAgo}` : timeAgo;
};

/**
 * Format a date to localized date string
 * @param dateString - ISO date string
 * @param options - Intl.DateTimeFormatOptions
 * @returns Formatted date string
 */
export const formatDate = (
    dateString: string,
    options: Intl.DateTimeFormatOptions = {
        day: '2-digit',
        month: 'short',
        year: 'numeric',
    }
): string => {
    const date = new Date(dateString);
    return date.toLocaleDateString('en-US', options);
};

/**
 * Format a date for display with optional year (only shows year if different from current)
 * @param dateString - ISO date string
 * @returns Formatted date string
 */
export const formatDateSmart = (dateString: string): string => {
    const date = new Date(dateString);
    const now = new Date();
    const diffInDays = Math.floor((now.getTime() - date.getTime()) / (1000 * 60 * 60 * 24));

    if (diffInDays > 7) {
        return date.toLocaleDateString('en-US', {
            month: 'short',
            day: 'numeric',
            year: date.getFullYear() !== now.getFullYear() ? 'numeric' : undefined,
        });
    }

    return getTimeAgo(dateString);
};

// A bare "YYYY-MM-DD" is a calendar day, not UTC midnight: parse it as local so it never shows the day before.
const toDate = (value: string | number | Date): Date =>
    value instanceof Date ? value
        : typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value) ? new Date(`${value}T00:00:00`)
        : new Date(value);

const LONG_MONTHS = [
    'January', 'February', 'March', 'April', 'May', 'June',
    'July', 'August', 'September', 'October', 'November', 'December',
];

/**
 * Format a date as "12th December 2026" (day-month order, same for every browser locale).
 * Uses the viewer's local calendar day, like toLocaleDateString did. Returns '' for empty or invalid input.
 */
export const formatLongDate = (value: string | number | Date | null | undefined): string => {
    if (value === null || value === undefined || value === '') return '';
    const date = toDate(value);
    if (Number.isNaN(date.getTime())) return '';
    const day = date.getDate();
    const suffix = day % 100 >= 11 && day % 100 <= 13 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' } as Record<number, string>)[day % 10] ?? 'th';
    return `${day}${suffix} ${LONG_MONTHS[date.getMonth()]} ${date.getFullYear()}`;
};

/** Format a date-time as "18 Dec 2026, 14:30" (day-month, 24h, local time). Returns '' for empty or invalid input. */
export const formatDateTime = (value: string | number | Date | null | undefined): string => {
    if (value === null || value === undefined || value === '') return '';
    const date = toDate(value);
    if (Number.isNaN(date.getTime())) return '';
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${date.getDate()} ${LONG_MONTHS[date.getMonth()].slice(0, 3)} ${date.getFullYear()}, ${pad(date.getHours())}:${pad(date.getMinutes())}`;
};
