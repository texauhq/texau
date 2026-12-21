'use client';

import { RowHistory } from '@/components/v3/workbook-data/RowHistory';
import { useV3 } from '@/providers/V3Provider';
import { notFound, useParams, useSearchParams } from 'next/navigation';

export default function WorkbookRowHistoryPage() {
  const v3 = useV3();
  const params = useParams<{ workbookId: string; rowId: string }>();
  const tableId = useSearchParams().get('tableId');
  if (!v3 || !tableId) {
    notFound();
  }
  return <RowHistory rowId={params.rowId} workbookId={params.workbookId} tableId={tableId} />;
}
