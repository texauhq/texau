'use client';

import dynamic from 'next/dynamic';
import { redirect } from 'next/navigation';
import { DashboardSkeleton } from './components/DashboardSkeleton';

const DASHBOARD_ENABLED = false;

/**
 * Dynamically import OnboardingDashboard to reduce initial bundle size
 * This improves LCP by deferring the heavy component load
 */
const OnboardingDashboard = dynamic(
    () => import('./components/OnboardingDashboard').then(mod => mod.OnboardingDashboard),
    {
        loading: () => <DashboardSkeleton />,
        ssr: false, // Disable SSR for client-heavy dashboard
    }
);

const DisabledDashboardPage = () => {
    return (
        <div className="min-h-screen bg-muted">
            {/* Onboarding Dashboard - dynamically loaded */}
            <OnboardingDashboard />
        </div>
    );
};

export default function DashboardPage() {
    // return <DisabledDashboardPage />;
    if (DASHBOARD_ENABLED) {
        return <DisabledDashboardPage />;
    }
    redirect('/workbooks');
}
