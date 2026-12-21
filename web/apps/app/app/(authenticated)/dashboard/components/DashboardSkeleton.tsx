'use client';

import { Card, CardContent, CardHeader } from '@repo/design-system/components/ui/card';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';

/**
 * Skeleton loading state for OnboardingDashboard
 * Provides visual feedback while the dashboard is loading
 * Matches the layout of OnboardingDashboard for smooth content shift
 */
export function DashboardSkeleton() {
    return (
        <div className="min-h-screen bg-muted py-8">
            <div className="mx-auto max-w-7xl px-6">
                {/* Welcome Card Skeleton */}
                <Card className="mb-6 bg-muted">
                    <CardContent className="p-6">
                        <div className="flex items-center justify-between">
                            <div className="space-y-2">
                                <Skeleton className="h-8 w-48 bg-muted" />
                                <Skeleton className="h-5 w-72 bg-muted" />
                            </div>
                            <div className="flex items-center gap-4">
                                <Skeleton className="h-10 w-32 rounded-lg bg-muted" />
                                <Skeleton className="h-10 w-40 rounded-lg bg-muted" />
                            </div>
                        </div>
                    </CardContent>
                </Card>

                {/* Main Grid Layout */}
                <div className="grid grid-cols-12 gap-6">
                    {/* Left Column */}
                    <div className="col-span-8 space-y-6">
                        {/* Quick Start Builder Skeleton */}
                        <Card>
                            <CardHeader>
                                <div className="flex items-center justify-between">
                                    <Skeleton className="h-7 w-48" />
                                    <Skeleton className="h-5 w-32" />
                                </div>
                            </CardHeader>
                            <CardContent className="space-y-4">
                                {/* Steps Grid */}
                                <div className="grid grid-cols-3 gap-4">
                                    {[1, 2, 3].map((step) => (
                                        <div
                                            key={step}
                                            className="rounded-xl border border-muted bg-muted p-4"
                                        >
                                            <div className="mb-3 flex items-center gap-3">
                                                <Skeleton className="h-10 w-10 rounded-xl" />
                                                <Skeleton className="h-5 w-20" />
                                            </div>
                                            <Skeleton className="mb-2 h-5 w-3/4" />
                                            <Skeleton className="h-4 w-full" />
                                            <Skeleton className="mt-1 h-4 w-5/6" />
                                        </div>
                                    ))}
                                </div>
                                <Skeleton className="h-10 w-full rounded-lg" />
                            </CardContent>
                        </Card>

                        {/* Templates Grid Skeleton */}
                        <Card>
                            <CardHeader>
                                <div className="flex items-center justify-between">
                                    <Skeleton className="h-7 w-40" />
                                    <Skeleton className="h-8 w-24 rounded-lg" />
                                </div>
                            </CardHeader>
                            <CardContent>
                                <div className="grid grid-cols-2 gap-4">
                                    {[1, 2, 3, 4].map((item) => (
                                        <div key={item} className="rounded-xl border border-muted p-4">
                                            <div className="mb-3 flex items-center gap-3">
                                                <Skeleton className="h-10 w-10 rounded-lg" />
                                                <div className="flex-1">
                                                    <Skeleton className="mb-1 h-5 w-3/4" />
                                                    <Skeleton className="h-4 w-1/2" />
                                                </div>
                                            </div>
                                            <Skeleton className="h-4 w-full" />
                                            <Skeleton className="mt-1 h-4 w-4/5" />
                                        </div>
                                    ))}
                                </div>
                            </CardContent>
                        </Card>
                    </div>

                    {/* Right Column */}
                    <div className="col-span-4 space-y-6">
                        {/* Recent Activities Skeleton */}
                        <Card>
                            <CardHeader>
                                <Skeleton className="h-6 w-36" />
                            </CardHeader>
                            <CardContent className="space-y-3">
                                {[1, 2, 3].map((item) => (
                                    <div key={item} className="flex items-start gap-3">
                                        <Skeleton className="mt-0.5 h-8 w-8 rounded-lg" />
                                        <div className="flex-1">
                                            <Skeleton className="mb-1 h-5 w-4/5" />
                                            <Skeleton className="h-4 w-2/3" />
                                        </div>
                                    </div>
                                ))}
                            </CardContent>
                        </Card>

                        {/* Quick Templates Skeleton */}
                        <Card>
                            <CardHeader>
                                <div className="flex items-center justify-between">
                                    <Skeleton className="h-6 w-32" />
                                    <Skeleton className="h-5 w-16" />
                                </div>
                            </CardHeader>
                            <CardContent className="space-y-3">
                                {[1, 2, 3].map((item) => (
                                    <div
                                        key={item}
                                        className="flex items-center justify-between rounded-lg border border-muted p-3"
                                    >
                                        <div className="flex items-center gap-3">
                                            <Skeleton className="h-8 w-8 rounded-lg" />
                                            <Skeleton className="h-5 w-32" />
                                        </div>
                                        <Skeleton className="h-6 w-6 rounded-full" />
                                    </div>
                                ))}
                            </CardContent>
                        </Card>
                    </div>
                </div>
            </div>
        </div>
    );
}
