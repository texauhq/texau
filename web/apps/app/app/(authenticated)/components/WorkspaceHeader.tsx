'use client';


import { useWorkspaceReadOnly } from '@/store/hooks/useWorkspaceReadOnly';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { useSelector } from 'react-redux';
import { selectSubscription } from '@/billing/billingSlice';
import { AlertTriangleIcon } from 'lucide-react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import React from 'react';
import { getPageTitle } from '../config/pageTitles';
import { CreditsDisplay } from '@/billing/components/CreditsDisplay';
import { NotificationBell } from './notifications/NotificationBell';

interface WorkspaceHeaderProps {
    rightSection?: React.ReactNode
}

export const WorkspaceHeader = ({ rightSection }: WorkspaceHeaderProps) => {
    const pathname = usePathname();
    const billing = useBillingEnabled();
    const { isReadOnly, message: readOnlyMessage, ctaLabel, ctaHref, reason } = useWorkspaceReadOnly();
    const subscription = useSelector(selectSubscription);

    // Title of the current page, so the user always knows where they are.
    const pageTitle = getPageTitle(pathname || '');

    // Calculate trial countdown
    const getTrialCountdown = () => {
        if (!subscription?.status || subscription.status !== 'trialing' || !subscription.trial) {
            return null;
        }
        const trialEnd = new Date(subscription.trial.end);
        const now = new Date();
        const daysRemaining = Math.ceil((trialEnd.getTime() - now.getTime()) / (1000 * 60 * 60 * 24));
        return daysRemaining > 0 ? daysRemaining : null;
    };

    const trialDaysRemaining = getTrialCountdown();

    return (
        <>
        {/* Workspace Status Banner */}
        {(isReadOnly || (trialDaysRemaining !== null && trialDaysRemaining > 0)) && (
            <div className={`flex items-center justify-center gap-2 px-4 py-2 text-sm text-primary-foreground ${
                reason === 'trial_expired' ? 'bg-destructive' : isReadOnly ? 'bg-warning' : 'bg-primary'
            }`}>
                {isReadOnly && <AlertTriangleIcon className="h-4 w-4 shrink-0" />}
                <span>
                    {isReadOnly ? (
                        <>
                            {readOnlyMessage}{' '}
                            {billing ? (
                            <Link href={ctaHref} className="font-semibold underline underline-offset-2 hover:opacity-90">
                                {ctaLabel} →
                            </Link>
                            ) : null}
                        </>
                    ) : (
                        <>
                            {trialDaysRemaining} day{trialDaysRemaining !== 1 ? 's' : ''} left in your trial —{' '}
                            {billing ? (
                            <Link href="/settings/billing" className="font-semibold underline underline-offset-2 hover:text-accent-foreground">
                                Choose a Plan →
                            </Link>
                            ) : null}
                        </>
                    )}
                </span>
            </div>
        )}
        <header className="sticky top-0 z-30 flex h-14 w-full items-center justify-between border-b border-l bg-background px-4">
            <div className='flex h-14 min-w-0 shrink items-center overflow-hidden text-left'>
                <h1 className='truncate font-semibold text-foreground text-lg leading-[145%]'>
                    {pageTitle}
                </h1>
            </div>
            <div className="flex items-center gap-4">
                {billing ? <CreditsDisplay /> : null}
                <NotificationBell />
                {rightSection && (
                    <div className="flex items-center justify-end">
                        {rightSection}
                    </div>
                )}
            </div>
        </header>
        </>
    );
};
