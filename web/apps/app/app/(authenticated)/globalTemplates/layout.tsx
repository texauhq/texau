import type { Metadata } from 'next';
import type { ReactNode } from 'react';

export const metadata: Metadata = {
    title: 'Templates',
    description: 'Browse and use automation templates for LinkedIn, Twitter, and more. Find global and workspace templates to automate your lead generation and data enrichment workflows.',
    openGraph: {
        title: 'Templates | TexAu',
        description: 'Browse and use automation templates for LinkedIn, Twitter, and more.',
    },
};

export default function GlobalTemplatesLayout({
    children,
}: {
    children: ReactNode;
}) {
    return children;
}
