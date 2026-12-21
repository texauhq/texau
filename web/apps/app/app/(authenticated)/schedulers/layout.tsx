import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import type { Metadata } from 'next';
import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import type { ReactNode } from 'react';

export const metadata: Metadata = {
    title: 'Schedulers',
    description: 'Manage automated table executions with TexAu Schedulers. Set up recurring workflows, configure triggers, and monitor execution history.',
    openGraph: {
        title: 'Schedulers | TexAu',
        description: 'Automate your table executions with TexAu Schedulers.',
    },
};

export default async function SchedulersLayout({ children }: {
    children: ReactNode;
}) {
    const jar = await cookies();
    const on = isV3({
        flag: jar.get(V3_COOKIE)?.value,
        force: jar.get(V3_FORCE_COOKIE)?.value,
    });
    // Legacy schedulers stay disabled; V3 has its own list.
    if (!on) redirect('/workbooks');
    return children;
}
