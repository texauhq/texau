'use client';

const ONBOARDING_ANSWERS_STORAGE_KEY = 'userOnboardingData';

export function getOnboardingAnswersFromStorage(): Record<string, unknown> | undefined {
    try {
        const raw = localStorage.getItem(ONBOARDING_ANSWERS_STORAGE_KEY);
        if (!raw) {
            return undefined;
        }
        return JSON.parse(raw) as Record<string, unknown>;
    } catch {
        return undefined;
    }
}

