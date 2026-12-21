import { useMemo } from 'react';
import { useSelector } from 'react-redux';
import { selectActiveWorkspace } from '../selectors';
import { selectSubscription } from '@/billing/billingSlice';

export type ReadOnlyReason = 'paused' | 'payment' | 'trial_expired' | null;

export interface WorkspaceReadOnlyState {
    isReadOnly: boolean;
    reason: ReadOnlyReason;
    /** Short message to show in tooltips / banners */
    message: string;
    /** Call-to-action label */
    ctaLabel: string;
    /** Where to navigate to resolve the issue */
    ctaHref: string;
}

/**
 * Single source of truth for workspace read-only state.
 *
 * isReadOnly  → from workspace.isReadOnly (set by billing backend on /me response)
 * reason      → derived from subscription state:
 *   'paused'  → subscription.pause.isPaused is true  (resolve by resuming billing)
 *   'payment' → past_due / canceled / other          (resolve by completing payment)
 */
export const useWorkspaceReadOnly = (): WorkspaceReadOnlyState => {
    const activeWorkspace = useSelector(selectActiveWorkspace);
    const subscription = useSelector(selectSubscription);

    return useMemo(() => {
        const isReadOnly = activeWorkspace?.isReadOnly ?? false;

        if (!isReadOnly) {
            return { isReadOnly: false, reason: null, message: '', ctaLabel: '', ctaHref: '' };
        }

        // Determine reason from workspace.readOnlyReason (primary) or subscription state (fallback)
        const readOnlyReason = activeWorkspace?.readOnlyReason;
        const isPaused = subscription?.pause?.isPaused === true;
        const isPastDue = subscription?.status === 'past_due';

        let reason: ReadOnlyReason;
        let message: string;
        let ctaLabel: string;

        if (readOnlyReason === 'trial_expired') {
            reason = 'trial_expired';
            message = 'Your 14-day trial has ended. Choose a plan to continue using TexAu.';
            ctaLabel = 'Choose a Plan';
        } else if (isPaused) {
            reason = 'paused';
            message = 'Your workspace is read-only because billing is paused. Resume your plan to restore full access.';
            ctaLabel = 'Resume Billing';
        } else if (isPastDue) {
            reason = 'payment';
            message = 'Your workspace is read-only because your payment is past due. Complete your payment to restore access.';
            ctaLabel = 'Complete Payment';
        } else {
            reason = 'payment';
            message = 'Your workspace is read-only. Go to billing to restore full access.';
            ctaLabel = 'Manage Billing';
        }

        return {
            isReadOnly,
            reason,
            message,
            ctaLabel,
            ctaHref: '/settings/billing',
        };
    }, [activeWorkspace?.isReadOnly, activeWorkspace?.readOnlyReason, subscription?.pause?.isPaused, subscription?.status]);
};
