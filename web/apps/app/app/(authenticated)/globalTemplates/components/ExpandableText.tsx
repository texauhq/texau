import { ChevronDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";

interface ExpandableTextProps {
    /** The text content to display */
    children: string;
    /** Maximum number of lines to show when collapsed */
    maxLines?: 1 | 2 | 3;
    /** Additional CSS classes for the text element */
    className?: string;
    /** Additional CSS classes for the container element */
    containerClassName?: string;
}

/**
 * ExpandableText component that displays text with line clamping and shows
 * a chevron only when the text is actually truncated (overflows).
 * Clicking the chevron toggles between collapsed and expanded states.
 */
export function ExpandableText({
    children,
    maxLines = 2,
    className = "",
    containerClassName = "",
}: ExpandableTextProps) {
    const [isExpanded, setIsExpanded] = useState(false);
    const [hasOverflow, setHasOverflow] = useState(false);
    const textRef = useRef<HTMLParagraphElement>(null);

    // Detect if text overflows the container
    useEffect(() => {
        const checkOverflow = () => {
            const element = textRef.current;
            if (element) {
                // Compare scrollHeight with clientHeight to detect overflow
                // We use a small threshold to handle sub-pixel rendering differences
                const isOverflowing = element.scrollHeight > element.clientHeight + 1;
                setHasOverflow(isOverflowing);
            }
        };

        // Check on mount and when text content changes
        checkOverflow();

        // Also check after a small delay to handle any layout shifts
        const timeoutId = setTimeout(checkOverflow, 100);

        // Handle window resize
        window.addEventListener("resize", checkOverflow);

        return () => {
            clearTimeout(timeoutId);
            window.removeEventListener("resize", checkOverflow);
        };
    }, [children, maxLines]);

    const toggleExpanded = () => {
        setIsExpanded((prev) => !prev);
    };

    const lineClampClass = maxLines === 1 ? "line-clamp-1" : maxLines === 3 ? "line-clamp-3" : "line-clamp-2";

    return (
        <div className={`relative group ${containerClassName}`}>
            <p
                ref={textRef}
                className={`${isExpanded ? "" : lineClampClass} ${className}`}
                aria-expanded={isExpanded}
            >
                {children}
            </p>

            {/* Chevron - only shows when overflow exists */}
            {hasOverflow && (
                <button
                    onClick={toggleExpanded}
                    className={`
                        flex items-center gap-1 mt-1 text-primary text-sm font-medium
                        hover:text-primary/80 transition-colors cursor-pointer focus:outline-none
                        focus:ring-2 focus:ring-primary focus:ring-offset-1 rounded
                    `}
                    aria-expanded={isExpanded}
                    aria-label={isExpanded ? "Collapse text" : "Expand text"}
                    type="button"
                >
                    <span>{isExpanded ? "Show less" : "Show more"}</span>
                    <ChevronDown
                        className={`h-4 w-4 transition-transform duration-200 ${isExpanded ? "rotate-180" : ""}`}
                        aria-hidden="true"
                    />
                </button>
            )}
        </div>
    );
}