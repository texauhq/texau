'use client';
import { useRouter, useParams } from 'next/navigation';
import { useEffect, useState } from 'react';
import { useOnboardingApi } from '@/services/onboardingApi';
import { updateUserOptimistically } from '@/store/slices/userSlice';
import { useDispatch } from 'react-redux';
import type { AppDispatch } from '@/store';
import styles from './SuccessState.module.css';
import { getOnboardingAnswersFromStorage } from '../onboardingAnswersStorage';

interface SuccessStateProps {
    rowCount: number;
    tableName?: string;
}

export function SuccessState({ rowCount, tableName = 'Enriched LinkedIn Profiles' }: SuccessStateProps) {
    const router = useRouter();
    const params = useParams();
    const templateId = params.templateId as string;
    const dispatch = useDispatch<AppDispatch>();
    const { completeOnboarding, isAuthReady: onboardingAuthReady } = useOnboardingApi();
    const [isVisible, setIsVisible] = useState(false);
    const [showItems, setShowItems] = useState([false, false, false]);
    const [isCompleting, setIsCompleting] = useState(false);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        // Trigger main animation
        setIsVisible(true);

        // Stagger the next steps items
        const timers = [
            setTimeout(() => setShowItems([true, false, false]), 300),
            setTimeout(() => setShowItems([true, true, false]), 500),
            setTimeout(() => setShowItems([true, true, true]), 700),
        ];

        return () => {
            timers.forEach(timer => clearTimeout(timer));
        };
    }, []);

    const handleDashboard = async () => {
        if (!onboardingAuthReady || !templateId) {
            setError('Unable to proceed. Please try again.');
            return;
        }

        setIsCompleting(true);
        setError(null);

        try {
            const onboardingAnswers = getOnboardingAnswersFromStorage();

            // Complete onboarding via API
            await completeOnboarding(onboardingAnswers);

            // Update Redux state
            dispatch(updateUserOptimistically({ isOnboarded: true }));

            // Wait briefly for state to update
            await new Promise((resolve) => setTimeout(resolve, 100));

            // Navigate to template preview
            router.push(`/globalTemplates/preview/${templateId}`);
        } catch (err) {
            console.error('Failed to complete onboarding:', err);
            setError(err instanceof Error ? err.message : 'Failed to complete onboarding. Please try again.');
            setIsCompleting(false);
        }
    };

    return (
        <div className="space-y-6">
            {/* Success Banner */}
            <div
                className={`bg-success/10 border border-success/24 rounded-2xl p-6 overflow-hidden shadow-sm transition-opacity duration-500 ${isVisible ? `opacity-100 ${styles.animateSlideUpFade}` : 'opacity-0'
                    }`}
            >
                <div className="flex items-start gap-4">
                    <div
                        className={`text-3xl ${isVisible ? styles.animateCelebrate : ''}`}
                        style={isVisible ? { animationDelay: '0.2s' } : undefined}
                    >
                        🎉
                    </div>
                    <div className="flex-1">
                        <h3 className="text-xl font-bold text-success mb-2">
                            Your dataset is ready!
                        </h3>
                        <p className="text-sm text-success leading-relaxed">
                            You can now filter, export, or send this to your CRM for outreach.
                        </p>
                    </div>
                </div>
            </div>

            {/* Error Message */}
            {error && (
                <div className="p-4 bg-destructive/10 border-2 border-destructive/24 rounded-xl text-sm text-destructive shadow-sm">
                    <div className="flex items-start gap-3">
                        <svg className="w-5 h-5 text-destructive shrink-0 mt-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                        </svg>
                        <div className="flex-1">
                            <p className="font-semibold mb-1">Error</p>
                            <p>{error}</p>
                        </div>
                    </div>
                </div>
            )}

            {/* Table Title */}
            <div
                className={`bg-card border border-border rounded-2xl px-6 py-4 shadow-sm transition-opacity duration-500 ${isVisible ? `opacity-100 ${styles.animateSlideUpFade}` : 'opacity-0'
                    }`}
                style={isVisible ? { animationDelay: '0.2s' } : undefined}
            >
                <h2 className="text-lg font-semibold text-foreground">
                    {tableName} <span className="text-muted-foreground font-normal">({rowCount} {rowCount === 1 ? 'row' : 'rows'})</span>
                </h2>
            </div>
        </div>
    );
}
