'use client';

import { PushWizard } from '@/components/v3/workbook-data/PushWizard';
import { showBacklog } from '@/lib/backlog';
import { useV3 } from '@/providers/V3Provider';
import { notFound } from 'next/navigation';

export default function WorkbookPushPage() {
  const v3 = useV3();
  if (!v3 || !showBacklog) {
    notFound();
  }
  return <PushWizard />;
}
