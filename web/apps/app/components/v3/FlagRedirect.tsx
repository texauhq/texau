'use client';

import { useV3 } from '@/providers/V3Provider';
import { redirect } from 'next/navigation';
import type { ReactNode } from 'react';

export function FlagRedirect({
  href,
  children,
}: {
  readonly href: string;
  readonly children: ReactNode;
}) {
  const v3 = useV3();
  if (v3) {
    redirect(href);
    return null;
  }
  return children;
}
