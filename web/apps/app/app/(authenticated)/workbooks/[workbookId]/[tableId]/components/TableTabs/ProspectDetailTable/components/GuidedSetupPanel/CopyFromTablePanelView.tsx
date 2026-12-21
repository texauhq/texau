'use client';

import type { TableColumn, WorkspaceTable, WorkspaceTableItem } from '@/services/types';
import { useTablesApi } from '@/services/tablesApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { toast } from '@repo/design-system/components/ui/sonner';
import { ChevronRight, Loader2, Table2 } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';

type Props = {
  /** Only tables in this workbook are offered as copy sources. */
  workbookId: string;
  /** Name for the new table the backend will create. */
  newTableName: string;
  /** Called with the newly created table after a successful copy. */
  onComplete: (newTable: WorkspaceTable) => void;
  /** Return to Guided Setup's main option list without creating anything. */
  onBack: () => void;
};

/**
 * "Get data from an existing table" — pick another table in this workbook and any of its columns
 * (static, AI/processor, derived, datasource, out); proceeding creates a brand-new table pre-filled
 * with those columns (and their data). Embedded in-panel (mirrors ActionsPanel/SourcesTab's
 * csv-import subview) instead of a separate modal.
 *
 * At least one column must be checked; none is pre-selected.
 */
export function CopyFromTablePanelView({ workbookId, newTableName, onComplete, onBack }: Props) {
  const { getTables } = useTablesApi();
  const { getWorkspaceTable, copyFromTable } = useWorkspaceTablesApi();

  const [tables, setTables] = useState<WorkspaceTableItem[]>([]);
  const [isLoadingTables, setIsLoadingTables] = useState(false);
  const [sourceTableId, setSourceTableId] = useState<string | null>(null);
  const [columns, setColumns] = useState<TableColumn[]>([]);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [selectedColumnIds, setSelectedColumnIds] = useState<Set<string>>(new Set());
  const [isCopying, setIsCopying] = useState(false);

  // Load the workbook's tables on mount.
  useEffect(() => {
    let cancelled = false;
    setIsLoadingTables(true);
    getTables({ workbookId, sortBy: 'createdAt', sortOrder: 'desc' })
      .then((res) => {
        if (!cancelled) {
          setTables(res.data ?? []);
        }
      })
      .catch(() => {
        if (!cancelled) {
          toast.error('Failed to load tables');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setIsLoadingTables(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [workbookId, getTables]);

  // Load the selected source table's static columns.
  useEffect(() => {
    if (!sourceTableId) {
      setColumns([]);
      setSelectedColumnIds(new Set());
      return;
    }
    let cancelled = false;
    setIsLoadingColumns(true);
    setSelectedColumnIds(new Set());
    getWorkspaceTable(sourceTableId)
      .then((res) => {
        if (!cancelled) {
          setColumns(res.data?.columns ?? []);
        }
      })
      .catch(() => {
        if (!cancelled) {
          toast.error('Failed to load columns for that table');
          setColumns([]);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setIsLoadingColumns(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [sourceTableId, getWorkspaceTable]);

  const toggleColumn = useCallback((columnId: string) => {
    setSelectedColumnIds((prev) => {
      const next = new Set(prev);
      if (next.has(columnId)) {
        next.delete(columnId);
      } else {
        next.add(columnId);
      }
      return next;
    });
  }, []);

  const columnLabel = useCallback(
    (col: TableColumn) => col.displayName || col.name || col.columnName || 'Untitled column',
    []
  );

  const canProceed = useMemo(
    () => Boolean(sourceTableId) && selectedColumnIds.size > 0 && !isCopying,
    [sourceTableId, selectedColumnIds.size, isCopying]
  );

  const onProceed = useCallback(async () => {
    if (!sourceTableId || selectedColumnIds.size === 0) {
      return;
    }
    setIsCopying(true);
    try {
      const res = await copyFromTable({
        sourceTableId,
        columnIds: Array.from(selectedColumnIds),
        newTableName: newTableName.trim() || 'Table',
      });
      toast.success('Table created from copied columns');
      onComplete(res.data);
      onBack();
    } catch {
      toast.error('Failed to create table. Please try again.');
      setIsCopying(false);
    }
  }, [sourceTableId, selectedColumnIds, copyFromTable, newTableName, onComplete, onBack]);

  const renderColumnList = () => {
    if (isLoadingColumns) {
      return (
        <div className="flex items-center justify-center py-6 text-muted-foreground">
          <Loader2 className="h-4 w-4 animate-spin" />
        </div>
      );
    }
    if (columns.length === 0) {
      return <p className="py-3 text-sm text-muted-foreground">This table has no columns to copy.</p>;
    }
    return (
      <div className="min-h-0 flex-1 space-y-1 overflow-y-auto rounded-md border p-1">
        {columns.map((col) => (
          <label
            key={col.id}
            className="flex cursor-pointer items-center gap-2.5 rounded-md px-2.5 py-2 text-sm hover:bg-muted/50"
          >
            <Checkbox
              checked={selectedColumnIds.has(col.id)}
              onCheckedChange={() => toggleColumn(col.id)}
              disabled={isCopying}
            />
            <span className="truncate text-foreground">{columnLabel(col)}</span>
          </label>
        ))}
      </div>
    );
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col animate-in fade-in-0 slide-in-from-right-4 duration-200">
      <div className="flex min-h-0 flex-1 flex-col gap-4 p-4">
        <p className="text-xs text-muted-foreground">
          Pick a table and the columns to copy into your new table &ldquo;{newTableName}&rdquo;.
        </p>

        {/* Step 1 — choose a table */}
        <div className="space-y-2">
          <p className="text-sm font-medium text-foreground">1. Choose a table</p>
          <Select value={sourceTableId ?? undefined} onValueChange={setSourceTableId} disabled={isLoadingTables || isCopying}>
            <SelectTrigger className="w-full">
              <SelectValue placeholder={isLoadingTables ? 'Loading tables…' : 'Select a table…'} />
            </SelectTrigger>
            {/* Guided Setup is a z-50 Sheet. The Select menu also portals to <body>, so z-80
                keeps it above the Sheet and its overlay. */}
            <SelectContent className="z-80">
              {tables.map((t) => (
                <SelectItem key={t.id} value={t.id}>
                  <span className="flex items-center gap-2">
                    <Table2 className="h-4 w-4 text-muted-foreground" />
                    {t.name}
                  </span>
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {!isLoadingTables && tables.length === 0 ? (
            <p className="text-xs text-muted-foreground">No other tables in this workbook yet.</p>
          ) : null}
        </div>

        {/* Step 2 — choose columns */}
        {sourceTableId ? (
          <div className="flex min-h-0 flex-1 flex-col gap-2">
            <p className="text-sm font-medium text-foreground">2. Choose columns</p>
            {renderColumnList()}
          </div>
        ) : null}
      </div>

      <div className="flex shrink-0 justify-end border-t bg-background px-4 py-3">
        <Button size="sm" onClick={onProceed} disabled={!canProceed} className="h-8 gap-1 px-4 text-sm">
          {isCopying ? (
            <><Loader2 className="h-3.5 w-3.5 animate-spin" />Creating...</>
          ) : (
            <>Proceed <ChevronRight className="h-3.5 w-3.5" /></>
          )}
        </Button>
      </div>
    </div>
  );
}
