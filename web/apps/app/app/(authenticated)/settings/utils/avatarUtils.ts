/**
 * Shared avatar utility functions for settings pages
 * Uses brand colors from the design system
 */

/**
 * Brand-aligned avatar background colors
 * These colors are chosen to complement the brand palette
 */
const AVATAR_COLORS = [
    'bg-primary', // Primary Blue Diamond
    'bg-primary', // Secondary Sea Grape
    'bg-primary', // Accent Magenta
    'bg-success', // Success Green
    'bg-primary',
    'bg-warning', // Warning Orange
    'bg-chart-2',
    'bg-chart-3',
] as const;

/** Regex for splitting name into parts */
const NAME_SPLIT_REGEX = /\s+/;

/**
 * Get a consistent avatar color based on a string (email, name, or id)
 * Uses a hash function to ensure the same input always returns the same color
 * @param identifier - String to hash (email, name, or id)
 * @returns Tailwind CSS class for background color
 */
export const getAvatarColor = (identifier: string): string => {
    const hash = identifier.split('').reduce((acc, char) => {
        const updated = ((acc << 5) - acc) + char.charCodeAt(0);
        return updated & updated;
    }, 0);
    return AVATAR_COLORS[Math.abs(hash) % AVATAR_COLORS.length];
};

/**
 * Get initials from a name or email
 * @param name - Full name or email
 * @returns 1-2 character initials
 */
export const getInitials = (name: string): string => {
    if (!name) {
        return '?';
    }

    // If it looks like an email, use first two chars of local part
    if (name.includes('@')) {
        const localPart = name.split('@')[0];
        return localPart.substring(0, 2).toUpperCase();
    }

    // Otherwise, get initials from name parts
    const parts = name.trim().split(NAME_SPLIT_REGEX);
    if (parts.length === 1) {
        return parts[0].substring(0, 2).toUpperCase();
    }
    const lastPart = parts.at(-1);
    return `${parts[0][0]}${lastPart?.[0] || ''}`.toUpperCase();
};

/**
 * Generate avatar props for consistent avatar rendering
 * @param identifier - String to generate avatar from (name, email, or id)
 * @param name - Display name for initials
 * @returns Object with bgColor and initials
 */
export const getAvatarProps = (identifier: string, name?: string) => {
    return {
        bgColor: getAvatarColor(identifier),
        initials: getInitials(name || identifier),
    };
};
