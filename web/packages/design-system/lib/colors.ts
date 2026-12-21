/**
 * Design System Color Constants
 * 
 * These constants provide consistent color values across the application.
 * Use the `textStyles` and `bgStyles` objects with Tailwind's `cn()` utility.
 * 
 * @example
 * import { textStyles, bgStyles } from '@repo/design-system/lib/colors';
 * 
 * <h1 className={cn("text-lg", textStyles.title)}>Title</h1>
 * <p className={textStyles.muted}>Muted text</p>
 * <Badge className={cn(bgStyles.successSubtle, textStyles.success)}>Success</Badge>
 */

/**
 * Text color styles using CSS variables for consistency.
 * All colors support dark mode via CSS variable overrides.
 */
export const textStyles = {
    /** Primary title text */
    title: 'text-foreground',
    /** Body/content text */
    body: 'text-foreground',
    /** Secondary/muted text */
    muted: 'text-muted-foreground',
    /** Very light/subtle text */
    subtle: 'text-muted-foreground',
    /** Success state text */
    success: 'text-success',
    /** Error state text */
    error: 'text-destructive',
    /** Warning state text */
    warning: 'text-warning',
} as const;

/**
 * Background color styles for semantic UI elements.
 */
export const bgStyles = {
    /** Subtle background */
    subtle: 'bg-muted',
    /** Muted background */
    muted: 'bg-muted',
    /** Success badge/highlight background */
    successSubtle: 'bg-success/10',
    /** Error badge/highlight background */
    errorSubtle: 'bg-destructive/10',
    /** Warning badge/highlight background */
    warningSubtle: 'bg-warning/10',
} as const;

/**
 * Border color styles.
 */
export const borderStyles = {
    /** Default border */
    default: 'border-border',
} as const;

/**
 * Combined status styles for badges and status indicators.
 * Each combines appropriate text and background colors.
 */
export const statusStyles = {
    success: {
        text: textStyles.success,
        bg: bgStyles.successSubtle,
        combined: 'bg-success/10 text-success',
    },
    error: {
        text: textStyles.error,
        bg: bgStyles.errorSubtle,
        combined: 'bg-destructive/10 text-destructive',
    },
    warning: {
        text: textStyles.warning,
        bg: bgStyles.warningSubtle,
        combined: 'bg-warning/10 text-warning',
    },
} as const;

export type TextStyle = keyof typeof textStyles;
export type BgStyle = keyof typeof bgStyles;
export type BorderStyle = keyof typeof borderStyles;
