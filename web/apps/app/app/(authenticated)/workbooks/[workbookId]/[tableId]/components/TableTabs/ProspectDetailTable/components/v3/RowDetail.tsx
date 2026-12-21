'use client';

import { getCellDetailMessage } from '@repo/design-system/components/ui/cell-status-badge';
import { Button } from '@repo/design-system/components/ui/button';
import { useMoney } from '@/hooks/useMoney';
import { useRole } from '@/hooks/useRole';
import { booleanOf, cellForHosted, cellView, foundByLine, isEmailType, lowerEmail, providerLabels, providersOf, texauService } from '@/lib/cells';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import type { Charges } from '@/billing/money';
import type { CellData, TableColumn, TableRowData } from '@/services/types';
import { errorMessage } from '@/lib/errorMessage';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import {
  useRunEstimateMutation,
  useRunTableMutation,
} from '@/store/api/runApi';
import { useUser } from '@/store/hooks/useUser';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { toast } from '@repo/design-system/components/ui/sonner';
import { useRouter } from 'next/navigation';
import { createContext, useContext, useEffect, useState } from 'react';
import { useConnectRichApi } from '@/components/v3/ConnectRichApiContext';
import { spendCheck as walletCheck, spendToast } from '@/billing/money';
import { runStartFailure } from '@/lib/runPlan';
import { usePanelSlot } from './panelSlot';

export type RowSheetData = {
  columns: TableColumn[];
  rows: TableRowData[];
};

export const RowSheetSource = createContext<RowSheetData | null>(null);

type RowDetailProps = {
  tableId: string;
  rowId: string;
  rowIds: string[];
  keyboardShortcutsSuspended?: boolean;
  onClose?: () => void;
};

function asCell(value: unknown): CellData | undefined {
  if (!value || typeof value !== 'object' || !('status' in value)) {
    return undefined;
  }
  return value as CellData;
}

function cellText(cell: CellData | undefined): string {
  const value = cell?.value;
  if (typeof value === 'string') {
    return value;
  }
  if (typeof value === 'boolean') {
    return value ? 'Yes' : 'No';
  }
  if (typeof value === 'number') {
    return String(value);
  }
  return '';
}

function isPlain(column: TableColumn): boolean {
  return (column.columnType || column.type) === 'static';
}

export function RowDetail({
  tableId,
  rowId,
  rowIds,
  keyboardShortcutsSuspended = false,
  onClose,
}: RowDetailProps) {
  const source = useContext(RowSheetSource);
  const sourced = source !== null;
  const ownsSlot = usePanelSlot('row');
  const { getWorkspaceTable, getTableRows, updateCellValue } =
    useWorkspaceTablesApi();
  const { costLines, spendCheck, pricing, creditsExit } = useMoney();
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const { can, deny } = useRole();
  const router = useRouter();
  const { openConnectRichApi } = useConnectRichApi();
  const { user } = useUser();
  const activeWorkspace = useActiveWorkspace();
  const [estimateRun] = useRunEstimateMutation();
  const [runTable] = useRunTableMutation();
  const [cursor, setCursor] = useState(rowId);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [committed, setCommitted] = useState<Record<string, string>>({});
  const [payload, setPayload] = useState<RowSheetData | null>(null);
  const [quote, setQuote] = useState<Charges | null>(null);
  const rowIdKey = rowIds.join('\0');

  useEffect(() => {
    setCursor(rowId);
  }, [rowId]);

  useEffect(() => {
    setDrafts({});
    setCommitted({});
  }, [cursor]);

  useEffect(() => {
    if (sourced) {
      return;
    }
    let live = true;
    const limit = Math.max(rowIds.length, 1);
    void Promise.all([
      getWorkspaceTable(tableId),
      getTableRows(tableId, 1, limit),
    ])
      .then(([table, page]) => {
        if (!live) {
          return;
        }
        setPayload({
          columns: table?.data?.columns ?? [],
          rows: page?.data ?? [],
        });
      })
      .catch(() => {
        if (!live) {
          return;
        }
        setPayload({ columns: [], rows: [] });
      });
    return () => {
      live = false;
    };
  }, [
    sourced,
    tableId,
    rowIdKey,
    rowIds.length,
    getWorkspaceTable,
    getTableRows,
  ]);

  useEffect(() => {
    if (keyboardShortcutsSuspended) return;

    function onWindowKey(event: KeyboardEvent) {
      const tag = (event.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') {
        return;
      }
      if (event.defaultPrevented) return;
      if (event.key === 'Escape' && !sourced) {
        onClose?.();
        return;
      }
      const delta =
        event.key === 'j' || event.key === 'J' || event.key === 'ArrowDown'
          ? 1
          : event.key === 'k' || event.key === 'K' || event.key === 'ArrowUp'
            ? -1
            : 0;
      if (delta === 0) {
        return;
      }
      setCursor((current) => {
        const index = rowIds.indexOf(current);
        if (index < 0) {
          return current;
        }
        const next = index + delta;
        if (next < 0 || next >= rowIds.length) {
          return current;
        }
        return rowIds[next] ?? current;
      });
    }
    window.addEventListener('keydown', onWindowKey);
    return () => window.removeEventListener('keydown', onWindowKey);
  }, [keyboardShortcutsSuspended, onClose, rowIds, sourced]);

  useEffect(() => {
    let live = true;
    try {
      const pending = estimateRun({ tableId, rowIds: [cursor] });
      void pending
        .unwrap()
        .then((next: Charges) => {
          if (live) {
            setQuote({
              credits: next.credits,
              lookups: next.lookups ?? [],
              aiUsd: next.aiUsd,
            });
          }
        })
        .catch(() => {
          if (live) {
            setQuote(null);
          }
        });
    } catch {
      setQuote(null);
    }
    return () => {
      live = false;
    };
  }, [tableId, cursor, estimateRun]);

  const columns = source?.columns ?? payload?.columns ?? [];
  const rows = source?.rows ?? payload?.rows ?? [];
  const loaded = sourced || payload !== null;
  const index = rowIds.indexOf(cursor);
  const row = rows.find((item) => item.id === cursor);
  const gone = loaded && index >= 0 && !row;
  const position =
    index >= 0 ? `Row ${index + 1} of ${rowIds.length}` : 'Not in this view';
  const lines = quote ? costLines(quote) : [];
  const columnName = (id: string) => {
    const found = columns.find((column) => column.id === id);
    return found ? found.displayName || found.name : undefined;
  };

  function rerun() {
    if (!can('member')) {
      deny('member');
      return;
    }
    const gate = spendCheck(quote?.credits ?? 0);
    if (!gate.ok) {
      toast.error(gate.message, spendToast(gate.action, router.push));
      return;
    }
    const orgId = activeWorkspace?.orgId;
    const userId = user?.id;
    if (!orgId || !userId) {
      return;
    }
    runTable({
      tableId,
      body: {
        organizationId: orgId,
        userId,
        targetType: 'row',
        rowIds: [cursor],
        jobType: 'table_execution',
      },
    })
      .unwrap()
      .catch((error: unknown) => {
        const failure = runStartFailure(error, richApiRequired);
        if (failure.kind === 'balance') {
          const balance = walletCheck(1, 0, pricing, true, creditsExit);
          if (!balance.ok) {
            toast.error(balance.message, spendToast(balance.action, router.push));
          }
          return;
        }
        if (failure.kind === 'running') {
          toast.info('This row is already running.');
          return;
        }
        if (failure.kind === 'richapi') {
          toast.error(failure.message);
          openConnectRichApi(() => rerun());
          return;
        }
        toast.error('This row did not rerun. Not charged.', {
          action: { label: 'Retry', onClick: rerun },
        });
      });
  }

  function step(delta: number) {
    setCursor((current) => {
      const at = rowIds.indexOf(current);
      if (at < 0) {
        return current;
      }
      const next = at + delta;
      if (next < 0 || next >= rowIds.length) {
        return current;
      }
      return rowIds[next] ?? current;
    });
  }

  return (
    <div
      {...(ownsSlot ? { 'data-panel': 'open' as const } : {})}
      className="flex h-full min-h-0 flex-col border-l border-border bg-background"
    >
      <div className="flex shrink-0 items-center justify-between gap-2 px-4 pt-4 pb-3">
        <p className="text-sm">{position}</p>
        <div className="flex items-center gap-1">
          <Button type="button" variant="outline" size="sm"
            aria-label="Previous row, K or Up arrow"
            disabled={index <= 0}
            onClick={() => step(-1)}>
            Previous
          </Button>
          <Button type="button" variant="outline" size="sm"
            aria-label="Next row, J or Down arrow"
            disabled={index < 0 || index >= rowIds.length - 1}
            onClick={() => step(1)}>
            Next
          </Button>
          {onClose ? (
            <Button type="button" variant="outline" size="sm" onClick={onClose}>
              Close
            </Button>
          ) : null}
        </div>
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-4">
      {gone ? (
        <div className="flex flex-col items-start gap-2">
          <h2 className="text-base font-semibold">This row is gone</h2>
          <p className="text-sm">
            Someone deleted it, or an import was undone.
          </p>
        </div>
      ) : null}
      {!gone && row
        ? columns.map((column) => {
            const name = column.displayName || column.name || 'Column';
            const cell = asCell(row[column.id]);
            const flag = booleanOf(cell?.value);
            if (isPlain(column) && flag !== undefined && (typeof cell?.value === 'boolean' || column.dataType === 'boolean')) {
              return (
                <div key={column.id} className="text-sm">
                  <div>{name}</div>
                  <span className="inline-flex items-center gap-1.5">
                    <span aria-hidden className={`size-2 rounded-full ${flag ? 'bg-success' : 'bg-muted-foreground/40'}`} />
                    {flag ? 'Yes' : 'No'}
                  </span>
                </div>
              );
            }
            if (isPlain(column)) {
              const saved = cellText(cell);
              const value = drafts[column.id] ?? saved;
              const normalizedValue = (typed: string) =>
                isEmailType(column.dataSemanticType) ? lowerEmail(typed) : typed;
              const isPending = (typed: string) => {
                const next = normalizedValue(typed);
                return next !== saved && next !== committed[column.id];
              };
              const commitPlain = (typed: string) => {
                if (!isPending(typed)) {
                  return;
                }
                const nextValue = normalizedValue(typed);
                setCommitted(current => ({ ...current, [column.id]: nextValue }));
                updateCellValue(tableId, cursor, column.id, nextValue).catch(error => {
                  setCommitted(current => {
                    // A newer commit of this field is still in flight: leave its marker.
                    if (current[column.id] !== nextValue) return current;
                    const { [column.id]: _dropped, ...rest } = current;
                    return rest;
                  });
                  toast.error(errorMessage(error, 'Failed to update cell. Please try again.'));
                });
              };
              return (
                <label key={column.id} className="text-sm">
                  {name}
                  <input
                    aria-label={name}
                    className="mt-1 w-full rounded border border-border px-2 py-1"
                    data-workflow-inline-edit={drafts[column.id] !== undefined && isPending(value) ? '' : undefined}
                    value={value}
                    data-pending-row-edit={drafts[column.id] === undefined ? undefined : ''}
                    onChange={(event) => {
                      const next = event.target.value;
                      setDrafts((current) => ({
                        ...current,
                        [column.id]: next,
                      }));
                    }}
                    onBlur={(event) => {
                      if (drafts[column.id] === undefined) return;
                      commitPlain(event.currentTarget.value);
                    }}
                    onKeyDown={(event) => {
                      if (event.key === 'Escape' && drafts[column.id] !== undefined) {
                        event.stopPropagation();
                        setDrafts((current) => {
                          const next = { ...current };
                          delete next[column.id];
                          return next;
                        });
                        return;
                      }
                      if (event.key === 'Enter') {
                        commitPlain(event.currentTarget.value);
                      }
                    }}
                  />
                </label>
              );
            }
            const { provider, key } = providerLabels(column.action, richApiRequired);
            const service = texauService(column, columns, richApiRequired);
            const view = cellView(cell, { provider, key, columnName, richApiRequired, service });
            const shown = view.state === 'failed'
              ? getCellDetailMessage(cell && cellForHosted(cell, key, richApiRequired, service)) || view.message || 'Failed'
              : view.message ?? cellText(cell);
            const meta = foundByLine(
              cell,
              providersOf(column, columns),
              billing,
              richApiRequired
            );
            return (
              <div key={column.id} className="text-sm">
                <div>{name}</div>
                {shown ? <p className="whitespace-pre-wrap break-words">{shown}</p> : null}
                {meta ? (
                  <p className="text-xs text-muted-foreground">{meta}</p>
                ) : null}
              </div>
            );
          })
        : null}
      </div>
      {!gone && row ? (
        <div className="flex shrink-0 flex-col gap-2 border-t border-border bg-background px-4 py-3">
          {lines.map((line) => (
            <p key={line} className="text-sm">
              {line}
            </p>
          ))}
          <Button type="button" variant="outline" size="sm" className="w-full" onClick={rerun}>
            Rerun this row
          </Button>
          <p className="text-xs text-muted-foreground">
            J and K move between rows. Esc closes.
          </p>
        </div>
      ) : null}
    </div>
  );
}
