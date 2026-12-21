'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { exportRows } from '@/lib/pending';
import Link from 'next/link';
import { useState } from 'react';

export function ExportJob({ rowCount = 1001 }: { readonly rowCount?: number }) {
  const plan = exportRows(rowCount);
  const [started, setStarted] = useState(false);

  return (
    <section className="mx-auto flex max-w-xl flex-col gap-4 p-6">
      <h1 className="font-semibold text-2xl">Export</h1>
      <p>{plan.lead}</p>
      {plan.mode === 'job' ? (
        started ? (
          <>
            <p>Export is running. You can leave this page.</p>
            <Link href={plan.href ?? '/notifications'}>{plan.notice}</Link>
          </>
        ) : (
          <Button type="button" variant="outline" size="sm" onClick={() => setStarted(true)}>
            Start export
          </Button>
        )
      ) : started ? (
        <p>Downloaded.</p>
      ) : (
        <Button type="button" variant="outline" size="sm" onClick={() => setStarted(true)}>
          Download
        </Button>
      )}
    </section>
  );
}
