'use client';

import { workbookCover } from '@/lib/pending';
import Link from 'next/link';
import { useParams } from 'next/navigation';

export function WorkbookCover() {
  const params = useParams<{ workbookId: string }>();
  const workbookId = params.workbookId;
  const cover = workbookCover(workbookId);

  if (!cover) {
    return (
      <section className="mx-auto flex max-w-xl flex-col gap-4 p-6">
        <p>This workbook is not here.</p>
      </section>
    );
  }

  return (
    <section className="mx-auto flex max-w-xl flex-col gap-4 p-6">
      <h1 className="font-semibold text-2xl">{cover.name}</h1>
      <h2 className="font-semibold text-lg">Recent runs</h2>
      <ul>
        {cover.runs.map((run) => (
          <li key={run.id}>
            <p>{run.column}</p>
            <p>{run.status}</p>
            <p>{run.summary}</p>
          </li>
        ))}
      </ul>
      <Link href={`/workbooks/${workbookId}/${cover.tableId}`}>Open table</Link>
      <Link href={`/workbooks/${workbookId}/import`}>Import</Link>
      <Link href={`/workbooks/${workbookId}/${cover.tableId}/export`}>Export</Link>
      <Link href={`/workbooks/${workbookId}/push`}>Push to CRM</Link>
    </section>
  );
}
