import { assetUrl, resolveAssetUrl } from '@/lib/publicUrls';

/**
 * Converts a string to Title Case.
 * Examples: 'linkedin' -> 'LinkedIn', 'company-research' -> 'Company Research'
 */
export function toTitleCase(str: string): string {
    if (!str) return '';

    // Handle special cases
    const specialCases: Record<string, string> = {
        'linkedin': 'LinkedIn',
        'texau': 'TexAu',
        'api': 'API',
        'crm': 'CRM',
        'url': 'URL',
    };

    const lowerStr = str.toLowerCase();
    if (specialCases[lowerStr]) {
        return specialCases[lowerStr];
    }

    // Replace hyphens/underscores with spaces and capitalize each word
    return str
        .replace(/[-_]/g, ' ')
        .split(' ')
        .map(word => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
        .join(' ');
}

/**
 * Returns badge variant and className based on the template tag.
 *
 * @param tag - The template tag (e.g., 'linkedin', 'email', 'company-research', etc.). Optional.
 * @returns Object containing variant and className for the Badge component, or null if tag is not provided.
 */
export function getBadgeStyles(tag: string | undefined): {
    variant: 'success' | 'warning' | 'error';
    className: string;
} | null {
    if (!tag) {
        return null;
    }

    const lowerTag = tag.toLowerCase();

    switch (lowerTag) {
        case 'linkedin':
            return {
                variant: 'success',
                className: 'bg-success/10 text-success',
            };
        case 'email':
            return {
                variant: 'warning',
                className: 'bg-muted text-foreground',
            };
        case 'company-research':
            return {
                variant: 'error',
                className: 'bg-destructive/10 text-destructive',
            };
        case 'sales':
            return {
                variant: 'error',
                className: 'bg-destructive/10 text-destructive',
            };
        case 'marketing':
            return {
                variant: 'error',
                className: 'bg-destructive/10 text-destructive',
            };
        default:
            return {
                variant: 'success',
                className: 'bg-success/10 text-success',
            };
    }
}

/** Get default template URLs from environment variables */
function getDefaultTemplateUrls() {
    // Use values from environment variables or fall back to defaults
    return {
        DEFAULT_TEMPLATE_VIDEO_URL: process.env.NEXT_PUBLIC_DEFAULT_TEMPLATE_VIDEO_URL || 'https://www.youtube.com/watch?v=S53uMhiQy2w',
        DEFAULT_TEMPLATE_PREVIEW_IMAGE: resolveAssetUrl(process.env.NEXT_PUBLIC_DEFAULT_TEMPLATE_PREVIEW_IMAGE || assetUrl('templates/email-validator.png')),
    };
}

/** Default video URL for templates without preview video */
export const DEFAULT_TEMPLATE_VIDEO_URL = getDefaultTemplateUrls().DEFAULT_TEMPLATE_VIDEO_URL;

/** Default preview image URL for templates without preview image */
export const DEFAULT_TEMPLATE_PREVIEW_IMAGE = getDefaultTemplateUrls().DEFAULT_TEMPLATE_PREVIEW_IMAGE;

