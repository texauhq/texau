'use client';

import { ImportFlow } from '@/components/v3/workbook-data/ImportFlow';
import { showBacklog } from '@/lib/backlog';
import { useV3 } from '@/providers/V3Provider';
import { notFound } from 'next/navigation';

export default function WorkbookImportPage() {
  const v3 = useV3();
  if (!v3 || !showBacklog) {
    notFound();
  }
  return <ImportFlow />;
}
