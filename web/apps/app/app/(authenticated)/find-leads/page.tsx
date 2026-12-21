'use client';

import { showBacklog } from '@/lib/backlog';
import { useV3 } from '@/providers/V3Provider';
import { notFound } from 'next/navigation';
import { FindLeads } from './FindLeads';

export default function FindLeadsPage() {
  const v3 = useV3();
  if (!v3 || !showBacklog) {
    notFound();
  }
  return <FindLeads />;
}
