import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import type { Metadata } from 'next';
import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import type { ReactNode } from 'react';

export const metadata: Metadata = {
  title: 'Run log',
  description: 'See every run in this workspace: who ran it, when, and what it found.',
};

export default async function RunLogLayout({ children }: { children: ReactNode }) {
  const jar = await cookies();
  const on = isV3({
    flag: jar.get(V3_COOKIE)?.value,
    force: jar.get(V3_FORCE_COOKIE)?.value,
  });
  if (!on) redirect('/workbooks');
  return children;
}
