import type { Metadata } from 'next';
import type { ReactNode } from 'react';

export const metadata: Metadata = {
    title: 'Dashboard',
    description: 'View your TexAu dashboard with workspace analytics, recent tables, usage statistics, and quick access to templates and automations.',
    openGraph: {
        title: 'Dashboard | TexAu',
        description: 'View your TexAu workspace dashboard and analytics.',
    },
};

export default function DashboardLayout({
    children,
}: {
    children: ReactNode;
}) {
    return children;
}
