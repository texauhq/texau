'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { getTimeAgo } from '@/app/(authenticated)/settings/utils/dateUtils';
import type { RowHistoryItem } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { EmptyState } from '@repo/design-system/components/ui/empty-state';
import { ArrowLeft } from 'lucide-react';
import Link from 'next/link';
import { useCallback, useEffect, useRef, useState } from 'react';

type RowHistoryProps = {
  readonly rowId: string;
  readonly tableId: string;
  /** Omit to embed in a dialog: no back link or page title. */
  readonly workbookId?: string;
};

type LoadState = {
  status: 'loading' | 'error' | 'ready';
  items: RowHistoryItem[];
  page: number;
  hasOlder: boolean;
};

const PAGE_LIMIT = 50;
const INITIAL_STATE: LoadState = { status: 'loading', items: [], page: 0, hasOlder: false };

function formatValue(value: unknown): string {
  if (value === null || value === undefined || value === '') return 'empty';
  return typeof value === 'string' ? value : JSON.stringify(value);
}

export function RowHistory(props: RowHistoryProps) {
  return <RowHistoryContent key={JSON.stringify([props.tableId, props.rowId])} {...props} />;
}

function RowHistoryContent({ rowId, tableId, workbookId }: RowHistoryProps) {
  const { getRowHistory, getWorkspaceTable } = useWorkspaceTablesApi();
  const [state, setState] = useState(INITIAL_STATE);
  const [columnNames, setColumnNames] = useState<Record<string, string>>({});
  const request = useRef(0);

  const load = useCallback(async (page: number) => {
    const id = ++request.current;
    setState(current => page === 1 ? INITIAL_STATE : { ...current, status: 'loading' });
    try {
      const history = await getRowHistory(tableId, rowId, page, PAGE_LIMIT);
      if (id !== request.current) return;
      setState(current => {
        const byId = new Map(current.items.map(item => [item.id, item]));
        for (const item of history.items) {
          if (!byId.has(item.id)) byId.set(item.id, item);
        }
        const hasOlder = history.items.length > 0 && byId.size < history.total && page * PAGE_LIMIT < history.total;
        return { status: 'ready', items: [...byId.values()], page, hasOlder };
      });
    } catch {
      if (id === request.current) setState(current => ({ ...current, status: 'error' }));
    }
  }, [getRowHistory, tableId, rowId]);

  useEffect(() => {
    void load(1);
    return () => { request.current++; };
  }, [load]);

  // Column names are a nicety: without them a line shows the column id.
  useEffect(() => {
    let current = true;
    getWorkspaceTable(tableId)
      .then((response) => {
        if (!current) return;
        const names: Record<string, string> = {};
        for (const column of response.data.columns ?? []) {
          names[column.id] = column.displayName || column.name;
        }
        setColumnNames(names);
      })
      .catch(() => undefined);
    return () => {
      current = false;
    };
  }, [getWorkspaceTable, tableId]);

  return (
    <section data-panel-width="400" className={workbookId ? "flex flex-col gap-4 p-6" : "flex flex-col gap-4"}>
      {workbookId && (
        <>
          <Link
            href={`/workbooks/${workbookId}/${tableId}`}
            className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
          >
            <ArrowLeft className="size-4" aria-hidden="true" />
            Back to table
          </Link>
          <div>
            <h1 className="text-xl font-semibold text-foreground">Row history</h1>
            <p className="text-sm break-all text-muted-foreground">Row ID {rowId}</p>
          </div>
        </>
      )}
      {state.status === 'ready' && state.items.length === 0 && (
        <EmptyState variant="inline" title="No changes recorded for this row." />
      )}
      {state.items.length > 0 && (
        <ul className="divide-y border-y text-sm">
          {state.items.map((item) => (
            <li key={item.id} className="space-y-2 py-3 wrap-anywhere">
              <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                <span className="font-medium">{columnNames[item.columnId] ?? item.columnId}</span>
                <time dateTime={item.createdAt} className="text-muted-foreground">{getTimeAgo(item.createdAt)}</time>
              </div>
              <dl className="grid grid-cols-2 gap-3">
                <div>
                  <dt className="text-muted-foreground">Before</dt>
                  <dd className="whitespace-pre-wrap">{formatValue(item.oldValue)}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">After</dt>
                  <dd className="whitespace-pre-wrap">{formatValue(item.newValue)}</dd>
                </div>
              </dl>
              <p className="text-muted-foreground">
                {item.actor.type === 'agent' && <strong>Agent </strong>}
                {item.actor.label || item.actor.type}
              </p>
            </li>
          ))}
        </ul>
      )}
      {state.status === 'loading' && <p role="status">{state.page ? 'Loading older changes…' : 'Loading history…'}</p>}
      {state.status === 'error' && (
        <div className="space-y-2">
          <p role="alert">{state.page ? 'Could not load older changes.' : 'Could not load history.'}</p>
          <Button type="button" variant="outline" size="sm" onClick={() => void load(state.page + 1)}>
            Retry
          </Button>
        </div>
      )}
      {state.status === 'ready' && state.hasOlder && (
        <Button type="button" variant="outline" size="sm" className="self-start" onClick={() => void load(state.page + 1)}>
          Load older
        </Button>
      )}
    </section>
  );
}
