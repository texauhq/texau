'use client';

import { Card, CardContent } from '@repo/design-system/components/ui/card';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';

interface TemplateGridSkeletonProps {
    /** Number of skeleton cards to show */
    count?: number;
    /** Use compact layout */
    compact?: boolean;
}

/**
 * Skeleton loading state for TemplateGrid
 * Provides visual feedback while templates are loading
 */
export function TemplateGridSkeleton({ count = 4, compact = false }: TemplateGridSkeletonProps) {
    return (
        <div
            className={
                compact
                    ? 'grid grid-cols-1 gap-4 xl:grid-cols-2'
                    : 'grid grid-cols-1 gap-4 lg:grid-cols-2'
            }
        >
            {Array.from({ length: count }).map((_, index) => (
                <TemplateCardSkeleton key={index} />
            ))}
        </div>
    );
}

function TemplateCardSkeleton() {
    return (
        <Card className="min-w-[520px] overflow-hidden rounded-2xl">
            <CardContent className="p-0">
                {/* Header with badges and favorite button */}
                <div className="flex items-start justify-between gap-2 px-5 pt-5">
                    <div className="flex flex-wrap items-center gap-2">
                        <Skeleton className="h-7 w-16 rounded-md" />
                        <Skeleton className="h-7 w-20 rounded-md" />
                    </div>
                    <Skeleton className="h-7 w-7 rounded-full" />
                </div>

                {/* Content */}
                <div className="px-6 pt-5 pb-6">
                    {/* Title */}
                    <Skeleton className="mb-3 h-7 w-3/4" />

                    {/* Description */}
                    <div className="mb-5 space-y-2">
                        <Skeleton className="h-4 w-full" />
                        <Skeleton className="h-4 w-5/6" />
                        <Skeleton className="h-4 w-4/6" />
                    </div>

                    {/* Stats and button */}
                    <div className="flex items-center justify-between gap-5">
                        <div className="flex items-center gap-5">
                            <Skeleton className="h-5 w-16" />
                            <Skeleton className="h-5 w-20" />
                            <Skeleton className="h-5 w-16" />
                        </div>
                        <Skeleton className="h-9 w-16 rounded-lg" />
                    </div>
                </div>
            </CardContent>
        </Card>
    );
}

export { TemplateCardSkeleton };
