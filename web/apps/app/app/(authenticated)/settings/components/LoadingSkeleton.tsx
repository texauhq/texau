import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@repo/design-system/components/ui/card';
import type React from 'react';

interface SkeletonProps {
    className?: string;
}

const Skeleton: React.FC<SkeletonProps> = ({ className = '' }) => (
    <div className={`animate-pulse rounded bg-border ${className}`} />
);

export const ApiKeyCardSkeleton: React.FC = () => (
    <div className='flex w-3/4 items-center justify-between rounded-lg border bg-card p-4'>
        <div className="flex items-center gap-4">
            <Skeleton className="h-10 w-10 rounded-full" />
            <div className="space-y-2">
                <Skeleton className="h-4 w-24" />
                <div className="flex items-center gap-2">
                    <Skeleton className="h-4 w-32" />
                    <Skeleton className="h-6 w-6 rounded" />
                    <Skeleton className="h-6 w-6 rounded" />
                </div>
            </div>
        </div>
        <Skeleton className="h-8 w-16 rounded" />
    </div>
);

export const StatsCardSkeleton: React.FC = () => (
    <Card>
        <CardContent>
            <div className="flex items-center justify-between">
                <div className="space-y-2">
                    <Skeleton className="h-4 w-20" />
                    <Skeleton className="h-6 w-32" />
                </div>
                <Skeleton className="h-8 w-8 rounded" />
            </div>
        </CardContent>
    </Card>
);

export const ActivityItemSkeleton: React.FC = () => (
    <div className="flex items-center gap-4 py-3">
        <Skeleton className='h-8 w-8 rounded-full' />
        <Skeleton className='h-4 flex-1' />
        <Skeleton className="h-4 w-16" />
    </div>
);

export const TableRowSkeleton: React.FC = () => (
    <div className="grid grid-cols-4 gap-4 py-3">
        <div className="flex items-center gap-2">
            <Skeleton className="h-4 w-4 rounded" />
            <Skeleton className="h-4 w-24" />
        </div>
        <Skeleton className="h-4 w-20" />
        <Skeleton className="h-4 w-16" />
        <Skeleton className="h-6 w-16 rounded-full" />
    </div>
);

export const PricingCardSkeleton: React.FC = () => (
    <div className='space-y-4 rounded-lg border p-6'>
        <Skeleton className="h-6 w-16 rounded-full" />
        <div className="space-y-2">
            <Skeleton className="h-8 w-20" />
            <Skeleton className="h-4 w-32" />
        </div>
        <Skeleton className="h-4 w-full" />
        <div className="space-y-2">
            {Array.from({ length: 5 }).map((_, i) => (
                <div key={i} className="flex items-center gap-2">
                    <Skeleton className="h-4 w-4 rounded" />
                    <Skeleton className="h-4 w-3/4" />
                </div>
            ))}
        </div>
        <Skeleton className="h-10 w-full rounded" />
    </div>
);

export const BillingOverviewCardsSkeleton: React.FC = () => (
    <div className='grid grid-cols-1 gap-4 md:grid-cols-3'>
        {Array.from({ length: 3 }).map((_, i) => (
            <Card key={i}>
                <CardContent className="pt-6">
                    <div className="flex items-start justify-between">
                        <div className="flex-1 space-y-2">
                            <Skeleton className="h-4 w-16" />
                            <Skeleton className="h-8 w-24" />
                        </div>
                        <Skeleton className="h-10 w-10 rounded-lg shrink-0" />
                    </div>
                </CardContent>
            </Card>
        ))}
    </div>
);

export const CurrentSubscriptionSkeleton: React.FC = () => (
    <Card className="flex flex-col">
        <CardHeader>
            <Skeleton className="h-6 w-40 mb-2" />
            <Skeleton className="h-4 w-56" />
        </CardHeader>
        <CardContent className="flex-1 space-y-4">
            <div className="space-y-4">
                {Array.from({ length: 3 }).map((_, i) => (
                    <div key={i} className="flex items-center justify-between">
                        <Skeleton className="h-4 w-20" />
                        <Skeleton className="h-4 w-24" />
                    </div>
                ))}
            </div>
            <div className="h-px bg-border" />
            <Skeleton className="h-10 w-full rounded" />
        </CardContent>
    </Card>
);


export const PlanEntitlementsSkeleton: React.FC = () => (
    <div className="space-y-4">
        {/* Header */}
        <div className="space-y-1 mb-2">
            <Skeleton className="h-6 w-32 mb-1" />
            <Skeleton className="h-4 w-64" />
        </div>
        {/* Feature Category Cards Grid */}
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            {/* Tables & Data */}
            <Card>
                <CardHeader className="pb-4">
                    <div className="flex items-center gap-3">
                        <Skeleton className="h-10 w-10 rounded-lg" />
                        <Skeleton className="h-5 w-28" />
                    </div>
                </CardHeader>
                <CardContent className="space-y-2">
                    <div className="flex items-center justify-between">
                        <Skeleton className="h-4 w-28" />
                        <Skeleton className="h-4 w-8" />
                    </div>
                    <div className="flex items-center justify-between">
                        <Skeleton className="h-4 w-28" />
                        <Skeleton className="h-4 w-12" />
                    </div>
                    <div className="flex items-center justify-between">
                        <Skeleton className="h-4 w-28" />
                        <Skeleton className="h-4 w-8" />
                    </div>
                </CardContent>
            </Card>
            {/* Integrations */}
            <Card>
                <CardHeader className="pb-4">
                    <div className="flex items-center gap-3">
                        <Skeleton className="h-10 w-10 rounded-lg" />
                        <Skeleton className="h-5 w-28" />
                    </div>
                </CardHeader>
                <CardContent className="space-y-2">
                    {Array.from({ length: 4 }).map((_, i) => (
                        <div key={i} className="flex items-center justify-between">
                            <Skeleton className="h-4 w-32" />
                            <Skeleton className="h-4 w-10" />
                        </div>
                    ))}
                </CardContent>
            </Card>
            {/* API & Automation */}
            <Card>
                <CardHeader className="pb-4">
                    <div className="flex items-center gap-3">
                        <Skeleton className="h-10 w-10 rounded-lg" />
                        <Skeleton className="h-5 w-32" />
                    </div>
                </CardHeader>
                <CardContent className="space-y-2">
                    {Array.from({ length: 4 }).map((_, i) => (
                        <div key={i} className="flex items-center justify-between">
                            <Skeleton className="h-4 w-32" />
                            <Skeleton className="h-4 w-10" />
                        </div>
                    ))}
                </CardContent>
            </Card>
            {/* AI & Enrichments */}
            <Card>
                <CardHeader className="pb-4">
                    <div className="flex items-center gap-3">
                        <Skeleton className="h-10 w-10 rounded-lg" />
                        <Skeleton className="h-5 w-36" />
                    </div>
                </CardHeader>
                <CardContent className="space-y-2">
                    {Array.from({ length: 4 }).map((_, i) => (
                        <div key={i} className="flex items-center justify-between">
                            <Skeleton className="h-4 w-32" />
                            <Skeleton className="h-4 w-10" />
                        </div>
                    ))}
                </CardContent>
            </Card>
            {/* Support */}
            <Card>
                <CardHeader className="pb-4">
                    <div className="flex items-center gap-3">
                        <Skeleton className="h-10 w-10 rounded-lg" />
                        <Skeleton className="h-5 w-24" />
                    </div>
                </CardHeader>
                <CardContent className="space-y-2">
                    {Array.from({ length: 3 }).map((_, i) => (
                        <div key={i} className="flex items-center justify-between">
                            <Skeleton className="h-4 w-32" />
                            <Skeleton className="h-4 w-10" />
                        </div>
                    ))}
                </CardContent>
            </Card>
        </div>
    </div>
);

export const InvoiceHistorySkeleton: React.FC = () => (
    <Card>
        <CardHeader>
            <div className="flex items-center gap-2 mb-6">
                <Skeleton className="h-5 w-5 rounded" />
                <Skeleton className="h-6 w-32" />
            </div>
        </CardHeader>
        <CardContent>
            {/* Header Row */}
            <div className="grid grid-cols-5 gap-4 mb-4 pb-4 border-b">
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-3 w-8" />
            </div>
            {/* Invoice Rows */}
            {Array.from({ length: 5 }).map((_, i) => (
                <div key={i} className="grid grid-cols-5 gap-4 py-3 border-b last:border-0">
                    <Skeleton className="h-4 w-24" />
                    <Skeleton className="h-4 w-20" />
                    <Skeleton className="h-4 w-16" />
                    <Skeleton className="h-4 w-12" />
                    <Skeleton className="h-6 w-8" />
                </div>
            ))}
        </CardContent>
    </Card>
);

export const CreditAddonsSkeleton: React.FC = () => (
    <div className="flex gap-6">
        {Array.from({ length: 2 }).map((_, i) => (
            <Card key={i} className="flex-1 min-w-[320px]">
                <CardContent className="py-8 px-6 flex flex-col h-full">
                    {/* Badge */}
                    <div className="mb-3">
                        <Skeleton className="h-6 w-24 rounded-full" />
                    </div>
                    {/* Price */}
                    <div className="mb-1">
                        <Skeleton className="h-8 w-16" />
                    </div>
                    {/* Per-credit text */}
                    <div className="mb-4">
                        <Skeleton className="h-4 w-28" />
                    </div>
                    {/* Features */}
                    <div className="space-y-2 mb-6">
                        {Array.from({ length: 3 }).map((_, j) => (
                            <div key={j} className="flex items-center gap-2">
                                <Skeleton className="h-4 w-4 rounded-full" />
                                <Skeleton className="h-4 w-32" />
                            </div>
                        ))}
                    </div>
                    {/* Button */}
                    <div className="mt-auto">
                        <Skeleton className="h-10 w-full rounded" />
                    </div>
                </CardContent>
            </Card>
        ))}
    </div>
);

export const PaymentMethodSkeleton: React.FC<{ hasCard?: boolean }> = ({ hasCard }) => (
    <div className="flex-1 space-y-6">
        {hasCard ? (
            <div className="flex items-center gap-4">
                <Skeleton className="h-10 w-10 rounded-full" />
                <div className="flex-1 space-y-2">
                    <Skeleton className="h-4 w-24" />
                    <Skeleton className="h-3 w-16" />
                </div>
                <Skeleton className="h-8 w-16 rounded" />
            </div>
        ) : (
            <div className="flex flex-col items-center justify-center py-8">
                <Skeleton className="h-12 w-12 rounded-lg mb-4" />
                <Skeleton className="h-4 w-40 mb-3" />
                <Skeleton className="h-10 w-48" />
            </div>
        )}
    </div>
);