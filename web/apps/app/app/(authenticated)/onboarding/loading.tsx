export default function OnboardingLoading() {
    return (
        <div className="min-h-screen bg-muted">
            {/* Header skeleton */}
            <div className="flex h-16 items-center border-b border-border bg-background px-6">
                <div className="h-7 w-24 animate-pulse rounded bg-border" />
            </div>

            <div className="mx-auto max-w-4xl px-6 py-10">
                <div className="overflow-hidden rounded-2xl border border-border bg-card shadow-sm">
                    {/* Header skeleton */}
                    <div className="bg-gradient-to-br from-accent to-accent px-8 py-6">
                        <div className="h-6 w-48 animate-pulse rounded bg-accent" />
                        <div className="mt-2 h-4 w-80 animate-pulse rounded bg-accent" />
                    </div>
                    {/* Video area skeleton */}
                    <div className="aspect-video w-full animate-pulse bg-muted" />
                    {/* Footer skeleton */}
                    <div className="flex items-center justify-between border-t border-muted px-8 py-4">
                        <div className="h-3 w-48 animate-pulse rounded bg-border" />
                        <div className="h-4 w-24 animate-pulse rounded bg-border" />
                    </div>
                </div>
            </div>
        </div>
    );
}
