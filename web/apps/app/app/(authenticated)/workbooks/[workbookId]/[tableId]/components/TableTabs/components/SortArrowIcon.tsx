/**
 * Sort Arrow Icon Component
 *
 * Custom icon component for column sorting indicators.
 * Replaces lucide-react ArrowUp/ArrowDown with a Figma-designed icon.
 *
 * Design specs:
 * - Size: 12x12px viewBox
 * - Used in column headers to indicate sort direction
 * - Inherits color from parent
 * - Opacity is configurable for theme support (default: 0.6)
 */

import { memo } from 'react';

interface SortArrowIconProps {
    direction: 'asc' | 'desc';
    className?: string;
    /** Icon fill opacity for theme support (default: 0.6) */
    opacity?: number;
}

interface SortArrowSvgProps {
    opacity: number;
}

/**
 * Ascending sort arrow (pointing up)
 */
const SortArrowAsc = memo(({ opacity }: SortArrowSvgProps) => (
    <svg
        width="12"
        height="12"
        viewBox="0 0 12 12"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        aria-label="Sort ascending"
    >
        <title>Sort ascending</title>
        <path
            d="M6 2L1 8h10L6 2Z"
            fill="currentColor"
            opacity={opacity}
        />
    </svg>
));

SortArrowAsc.displayName = 'SortArrowAsc';

/**
 * Descending sort arrow (pointing down)
 */
const SortArrowDesc = memo(({ opacity }: SortArrowSvgProps) => (
    <svg
        width="12"
        height="12"
        viewBox="0 0 12 12"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        aria-label="Sort descending"
    >
        <title>Sort descending</title>
        <path
            d="M6 10L1 4h10L6 10Z"
            fill="currentColor"
            opacity={opacity}
        />
    </svg>
));

SortArrowDesc.displayName = 'SortArrowDesc';

/** Default opacity for sort arrow icons */
const DEFAULT_OPACITY = 0.6;

/**
 * Sort Arrow Icon Component
 * Displays the appropriate sort direction arrow
 */
export const SortArrowIcon = memo(({
    direction,
    className = 'size-3',
    opacity = DEFAULT_OPACITY,
}: SortArrowIconProps) => {
    return (
        <span className={className}>
            {direction === 'asc' ? <SortArrowAsc opacity={opacity} /> : <SortArrowDesc opacity={opacity} />}
        </span>
    );
});

SortArrowIcon.displayName = 'SortArrowIcon';
