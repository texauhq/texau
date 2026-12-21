'use client';

import { useV3 } from '@/providers/V3Provider';
import { useOnboardingApi } from '@/services/onboardingApi';
import type { AppDispatch } from '@/store';
import { updateUserOptimistically } from '@/store/slices/userSlice';
import { useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useDispatch } from 'react-redux';
import { OnboardingHeader } from './components/OnboardingHeader';
import { OnboardingV3 } from './v3/OnboardingV3';

const LOOM_EMBED_URL = 'https://www.loom.com/embed/2a7361a87fe44bc0832e694dcf74a884';

const OnboardingPage = () => {
    const v3 = useV3();
    if (v3) {
        return <OnboardingV3 />;
    }
    return <OnboardingLoom />;
};

const OnboardingLoom = () => {
    const router = useRouter();
    const dispatch = useDispatch<AppDispatch>();
    const { completeOnboarding, isAuthReady } = useOnboardingApi();
    const finishCalledRef = useRef(false);
    const [iframeLoaded, setIframeLoaded] = useState(false);

    const complete = async () => {
        if (finishCalledRef.current) return;
        finishCalledRef.current = true;
        try {
            if (isAuthReady) {
                const raw = localStorage.getItem('userOnboardingData');
                const onboardingAnswers = raw ? (JSON.parse(raw) as Record<string, unknown>) : undefined;
                await completeOnboarding(onboardingAnswers);
                dispatch(updateUserOptimistically({ isOnboarded: true }));
            }
        } catch {
            // best-effort — don't block navigation
        } finally {
            router.push('/workbooks?tour=1');
        }
    };

    return (
        <div className="min-h-screen bg-muted">
            <OnboardingHeader />

            <div className="mx-auto max-w-4xl px-6 py-10">
                <div className="overflow-hidden rounded-2xl border border-border bg-card shadow-sm">
                    {/* Card header */}
                    <div className="flex items-start justify-between bg-gradient-to-br from-accent to-accent px-8 py-6">
                        <div>
                            <h2 className="text-xl font-bold text-foreground">See TexAu in action</h2>
                            <p className="mt-1 text-sm text-muted-foreground">
                                Learn how to automate your GTM workflows and enrich data in minutes
                            </p>
                        </div>
                        <button
                            type="button"
                            onClick={complete}
                            className="shrink-0 rounded-lg border border-border bg-card px-4 py-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
                        >
                            Skip for now
                        </button>
                    </div>

                    {/* Video embed with skeleton */}
                    <div className="relative aspect-video w-full bg-muted">
                        {!iframeLoaded && (
                            <div className="absolute inset-0 flex items-center justify-center bg-muted">
                                <div className="h-10 w-10 animate-spin rounded-full border-4 border-border border-t-blue-500" />
                            </div>
                        )}
                        <iframe
                            src={LOOM_EMBED_URL}
                            title="TexAu intro video"
                            allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture; fullscreen"
                            allowFullScreen
                            onLoad={() => setIframeLoaded(true)}
                            className={`absolute inset-0 h-full w-full transition-opacity duration-300 ${iframeLoaded ? 'opacity-100' : 'opacity-0'}`}
                        />
                    </div>

                    {/* Card footer */}
                    <div className="flex items-center justify-between border-t border-muted px-8 py-4">
                        <p className="text-xs text-muted-foreground">Watch the video to get started faster</p>
                        <button
                            type="button"
                            onClick={complete}
                            className="text-sm font-medium text-primary hover:text-primary/80"
                        >
                            Skip for now →
                        </button>
                    </div>
                </div>
            </div>
        </div>
    );
};

export default OnboardingPage;
