'use client';

import React, { useRef, useState, useEffect } from 'react';
import { ChevronLeft, ChevronRight } from 'lucide-react';

export interface SubCategory {
    /** The tag key sent to the API */
    key: string;
    /** Display label shown in the UI */
    label: string;
    /** Links to main category */
    categoryKey: string;
    icon?: string;
    description?: string;
}

interface SubCategoryChipsProps {
    /** Array of sub-categories to display */
    subCategories: SubCategory[];
    /** Currently selected tag key (null = no filter / "All") */
    selectedSubCategory: string | null;
    /** Callback when tag is selected (null = clear filter) */
    onSelect: (key: string | null) => void;
}

/**
 * SubCategoryChips Component
 *
 * Displays a horizontal scrollable list of filter chips for sub-category filtering.
 * Only shows when there are tags with available actions.
 *
 * Example:
 * ```tsx
 * <SubCategoryChips
 *     subCategories={availableSubCategories}
 *     selectedSubCategory={selectedSubCategory}
 *     onSelect={setSelectedSubCategory}
 * />
 * ```
 */
export const SubCategoryChips: React.FC<SubCategoryChipsProps> = ({
    subCategories,
    selectedSubCategory,
    onSelect,
}) => {
    const scrollContainerRef = useRef<HTMLDivElement>(null);
    const [canScrollLeft, setCanScrollLeft] = useState(false);
    const [canScrollRight, setCanScrollRight] = useState(false);
    const [isOverflowing, setIsOverflowing] = useState(false);

    // Check if content is scrollable
    const checkScrollability = () => {
        const container = scrollContainerRef.current;
        if (!container) return;

        setCanScrollLeft(container.scrollLeft > 0);
        setCanScrollRight(
            container.scrollLeft < container.scrollWidth - container.clientWidth
        );
        setIsOverflowing(container.scrollWidth > container.clientWidth);
    };

    // Update scroll state on mount and window resize
    useEffect(() => {
        const container = scrollContainerRef.current;
        if (!container) return;

        checkScrollability();

        const resizeObserver = new ResizeObserver(checkScrollability);
        resizeObserver.observe(container);

        return () => resizeObserver.disconnect();
    }, [subCategories]);

    // Scroll functions
    const scrollLeft = () => {
        const container = scrollContainerRef.current;
        if (!container) return;
        container.scrollBy({ left: -200, behavior: 'smooth' });
    };

    const scrollRight = () => {
        const container = scrollContainerRef.current;
        if (!container) return;
        container.scrollBy({ left: 200, behavior: 'smooth' });
    };

    // Don't render if no sub-categories available
    if (subCategories.length === 0) {
        return null;
    }

    const handleChipClick = (key: string | null) => {
        // Toggle behavior: if clicking the same tag, deselect it
        if (selectedSubCategory === key) {
            onSelect(null); // Deselect
        } else {
            onSelect(key); // Select new tag
        }
    };

    return (
        <div className="border-b border-border bg-background relative group">
            {/* Scrollable chips container */}
            <div className="relative">
                {/* Left fade gradient */}
                {canScrollLeft && (
                    <div className="absolute left-0 top-0 bottom-0 w-8 bg-gradient-to-r from-background to-transparent z-10 pointer-events-none" />
                )}

                {/* Right fade gradient */}
                {canScrollRight && (
                    <div className="absolute right-0 top-0 bottom-0 w-8 bg-gradient-to-l from-background to-transparent z-10 pointer-events-none" />
                )}

                {/* Left scroll button */}
                {isOverflowing && (
                    <button
                        onClick={scrollLeft}
                        className={`absolute left-1 top-1/2 -translate-y-1/2 z-20 p-1 rounded-full bg-card shadow-md border border-border opacity-0 group-hover:opacity-100 transition-opacity duration-200 ${
                            !canScrollLeft ? 'invisible' : ''
                        }`}
                        aria-label="Scroll left"
                    >
                        <ChevronLeft className="w-4 h-4 text-muted-foreground" />
                    </button>
                )}

                {/* Right scroll button */}
                {isOverflowing && (
                    <button
                        onClick={scrollRight}
                        className={`absolute right-1 top-1/2 -translate-y-1/2 z-20 p-1 rounded-full bg-card shadow-md border border-border opacity-0 group-hover:opacity-100 transition-opacity duration-200 ${
                            !canScrollRight ? 'invisible' : ''
                        }`}
                        aria-label="Scroll right"
                    >
                        <ChevronRight className="w-4 h-4 text-muted-foreground" />
                    </button>
                )}

                <div className="px-4 py-1.5">
                    <div
                        ref={scrollContainerRef}
                        className="flex items-center gap-1.5 overflow-x-auto scroll-smooth"
                        style={{
                            scrollbarWidth: 'none',
                            msOverflowStyle: 'none'
                        }}
                        onScroll={checkScrollability}
                    >
                        <style>{`
                            div::-webkit-scrollbar {
                                display: none;
                            }
                        `}</style>
                        {/* Individual tag chips */}
                        {subCategories.map((subCategory) => (
                            <button
                                key={subCategory.key}
                                onClick={() => handleChipClick(subCategory.key)}
                                className={`
                                    flex-shrink-0 px-3 py-1 rounded-full text-sm font-medium transition-all
                                    ${selectedSubCategory === subCategory.key
                                        ? 'bg-primary text-primary-foreground shadow-sm'
                                        : 'bg-muted text-foreground hover:bg-border'
                                    }
                                `}
                            >
                                {subCategory.label}
                            </button>
                        ))}
                    </div>
                </div>
            </div>
        </div>
    );
};

export default SubCategoryChips;
