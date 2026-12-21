'use client';

import { Skeleton } from '@repo/design-system/components/ui/skeleton';

/**
 * AG Grid Table Skeleton
 * Provides immediate visual feedback while the heavy AG Grid component loads
 * Mimics the table structure to reduce Cumulative Layout Shift (CLS)
 */
export function TableSkeleton() {
    return (
        <div className="flex h-full flex-col bg-background">
            {/* Header skeleton - matches TableHeader component */}
            <div className="flex h-14 shrink-0 items-center justify-between border-b px-4">
                <div className="flex items-center gap-3">
                    <Skeleton className="h-9 w-9 rounded-md" />
                    <div className="flex items-center gap-2">
                        <Skeleton className="h-5 w-24" />
                        <Skeleton className="h-5 w-5 rounded" />
                    </div>
                </div>
                <div className="flex items-center gap-2">
                    <Skeleton className="h-9 w-24 rounded-md" />
                    <Skeleton className="h-9 w-28 rounded-md" />
                    <Skeleton className="h-9 w-20 rounded-md" />
                </div>
            </div>

            {/* Toolbar skeleton */}
            <div className="flex h-12 shrink-0 items-center justify-between border-b bg-muted px-4">
                <div className="flex items-center gap-2">
                    <Skeleton className="h-8 w-8 rounded" />
                    <Skeleton className="h-8 w-64 rounded" />
                    <Skeleton className="h-8 w-20 rounded" />
                </div>
                <div className="flex items-center gap-2">
                    <Skeleton className="h-8 w-8 rounded" />
                    <Skeleton className="h-8 w-8 rounded" />
                    <Skeleton className="h-8 w-8 rounded" />
                </div>
            </div>

            {/* AG Grid skeleton - table structure */}
            <div className="flex-1 overflow-hidden">
                {/* Column headers */}
                <div className="flex h-10 items-center border-b bg-muted">
                    <div className="flex h-full w-12 items-center justify-center border-r">
                        <Skeleton className="h-4 w-4" />
                    </div>
                    <div className="flex h-full w-12 items-center justify-center border-r">
                        <Skeleton className="h-4 w-6" />
                    </div>
                    {Array.from({ length: 8 }).map((_, i) => (
                        <div
                            key={i}
                            className="flex h-full min-w-[150px] flex-1 items-center gap-2 border-r px-3"
                        >
                            <Skeleton className="h-4 w-4" />
                            <Skeleton className="h-4 w-20" />
                        </div>
                    ))}
                </div>

                {/* Table rows */}
                {Array.from({ length: 15 }).map((_, rowIndex) => (
                    <div
                        key={rowIndex}
                        className="flex h-10 items-center border-b hover:bg-muted"
                    >
                        <div className="flex h-full w-12 items-center justify-center border-r">
                            <Skeleton className="h-4 w-4" />
                        </div>
                        <div className="flex h-full w-12 items-center justify-center border-r">
                            <Skeleton className="h-4 w-6" />
                        </div>
                        {Array.from({ length: 8 }).map((_, colIndex) => (
                            <div
                                key={colIndex}
                                className="flex h-full min-w-[150px] flex-1 items-center border-r px-3"
                            >
                                <Skeleton
                                    className="h-4"
                                    style={{ width: `${40 + Math.random() * 60}%` }}
                                />
                            </div>
                        ))}
                    </div>
                ))}
            </div>

            {/* Footer skeleton */}
            <div className="flex h-10 shrink-0 items-center justify-between border-t bg-muted px-4">
                <Skeleton className="h-4 w-32" />
                <div className="flex items-center gap-2">
                    <Skeleton className="h-6 w-6 rounded" />
                    <Skeleton className="h-4 w-20" />
                    <Skeleton className="h-6 w-6 rounded" />
                </div>
            </div>
        </div>
    );
}

/**
 * Full page loading skeleton for tables route
 * Used as Suspense fallback and loading.tsx
 * The h1 renders immediately to optimize LCP (Largest Contentful Paint)
 */
export function TablePageSkeleton() {
    return (
        <div className="flex h-full min-h-0 flex-col">
            {/* Page header - renders actual h1 for LCP optimization */}
            <header className="sticky top-0 z-30 flex h-16 w-full shrink-0 items-center justify-between border-b border-l bg-background px-4">
                <div className="flex items-center gap-4">
                    {/* Render actual h1 element for LCP - content will update when data loads */}
                    <h1 className="font-semibold text-foreground text-xl">Loading table...</h1>
                </div>
                <div className="flex items-center gap-3">
                    <Skeleton className="h-9 w-28 rounded-md" />
                    <Skeleton className="h-9 w-9 rounded-md" />
                </div>
            </header>

            {/* Main content */}
            <div className="flex-1 overflow-hidden bg-background">
                <TableSkeleton />
            </div>
        </div>
    );
}
