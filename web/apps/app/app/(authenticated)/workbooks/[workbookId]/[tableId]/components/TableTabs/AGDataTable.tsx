/**
 * AG Grid Table Wrapper Component
 *
 * A lightweight wrapper around AG Grid that provides:
 * - Consistent theming with the table design specs
 * - Native cell editing support
 * - Row selection with callbacks
 * - Scroll event handling for infinite scroll
 * - Cell value change tracking
 *
 * Design specs from Figma:
 * - Header height: 34px
 * - Row height: 37px (36px container + 1px separator)
 * - Cell padding: 16px horizontal
 * - Header text: 12px, foreground token, font-weight 500
 * - Cell text: 13px, foreground token, sans font
 * - Border: --line-1
 * - Theme: Based on AG Grid's themeQuartz with custom colors
 *
 * Usage:
 * ```tsx
 * <AGDataTable
 *   columnDefs={columnDefs}
 *   data={tableData}
 *   handleScroll={(scrollTop, scrollHeight, clientHeight) => { ... }}
 *   onRowSelectionChange={handleSelectionChange}
 *   onCellValueChanged={handleCellEdit}
 * />
 * ```
 *
 * @see AGCellRenderer for custom cell rendering
 * @see AGColumnHeader for column header configuration
 * @see AGSerialColumn for left-hand gutter columns (rowNumber, rowSelect, rowActions)
 */

'use client';

import {
    type BodyScrollEvent,
    type CellValueChangedEvent,
    type CellClassParams,
    type CellContextMenuEvent,
    type CellMouseDownEvent,
    type Column,
    type ColumnPinnedEvent,
    type ProcessUnpinnedColumnsParams,
    type ColDef,
    type ColGroupDef,
    type GetContextMenuItemsParams,
    type GetRowIdParams,
    type GridApi,
    type GridReadyEvent,
    type PasteEndEvent,
    type PasteStartEvent,
    type SelectionChangedEvent,
} from 'ag-grid-community';
import { AgGridReact } from 'ag-grid-react';
import { gridKeyAction, suppressGridKey, suppressGutterKey } from './gridKeyAction';
import { isVirtuallySelected, type SelectionState } from './ProspectDetailTable/hooks/useTableRowOperations';
import type { CellKeyDownEvent } from 'ag-grid-community';
import React, { useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState } from 'react';
import '@repo/design-system/components/ui/AGDataGrid/ag-grid-theme.css';
import { texauGridTheme } from '@repo/design-system/components/ui/AGDataGrid/texauTheme';
import {
    registerGridModules,
    type GridEdition,
} from '@repo/design-system/components/ui/AGDataGrid/modules';
import { useV3 } from '@/providers/V3Provider';
import { useRole } from '@/hooks/useRole';
import { useParams } from 'next/navigation';
import { openGridRowHistory } from '@/components/v3/workbook-data/openRowHistory';
import { OssCellContextMenu } from './OssCellContextMenu';
import type { TableRowData } from '@/services/types';
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@repo/design-system/components/ui/alert-dialog';
import { toast } from '@repo/design-system/components/ui/sonner';
import { cn } from '@repo/design-system/lib/utils';
import { parseTabularClipboard } from '@/lib/clipboardTableParser';
import { RunRowsContextMenuItem } from './components/RunRowsContextMenuItem';

// AG Grid 34 reserves this much of the body viewport for scrolling columns.
const MIN_SCROLLING_WIDTH = 50;

export interface WorkbookGridContext {
    deferredPins: Map<Column, 'left' | 'right'>;
}

const FIT_COLUMNS_SKIP = new Set(['rowNumber', 'rowSelect', 'rowActions', 'actions', '+']);

export interface TabularPastePayload {
    startRowIndex: number;
    startColId: string;
    matrix: string[][];
}

/**
 * Resolves whether a DOM paste event on the grid wrapper should be handled as a
 * bulk tabular paste (multi-row/multi-column in any edition, or single-cell in
 * Community edition where AG Grid ClipboardModule is unavailable).
 */
export function resolveTabularPastePayload(args: {
    api: Pick<GridApi<TableRowData>, 'getEditingCells' | 'getFocusedCell' | 'getCellRanges'> | undefined;
    gridEdition: GridEdition | null;
    target: HTMLElement | null;
    clipboardText: string;
}): TabularPastePayload | null {
    const { api, gridEdition, target, clipboardText } = args;
    if (!api || !clipboardText) return null;

    if (
        target?.closest?.(
            'input, textarea, select, [contenteditable]:not([contenteditable="false"]), .ag-header, [role="dialog"]'
        )
    ) {
        return null;
    }

    if (api.getEditingCells().length > 0) {
        return null;
    }

    const focusedCell = api.getFocusedCell();
    let startRowIndex = focusedCell && focusedCell.rowPinned == null ? focusedCell.rowIndex : null;
    let startColId = focusedCell?.column?.getColId?.() ?? null;

    if ((startRowIndex === null || !startColId) && api.getCellRanges) {
        const firstRange = api.getCellRanges()?.[0];
        const rangeStartRow = firstRange?.startRow as { rowIndex?: number; rowPinned?: string | null } | undefined;
        if (rangeStartRow?.rowIndex !== undefined && rangeStartRow?.rowPinned == null && firstRange?.startColumn) {
            startRowIndex = rangeStartRow.rowIndex;
            startColId = firstRange.startColumn.getColId();
        }
    }

    if (startRowIndex === null || startRowIndex < 0 || !startColId) {
        return null;
    }

    const matrix = parseTabularClipboard(clipboardText);
    if (matrix.length === 0) return null;

    const isMultiCell = matrix.length > 1 || (matrix[0]?.length ?? 0) > 1;
    if (!isMultiCell && gridEdition === 'enterprise') {
        return null;
    }

    return { startRowIndex, startColId, matrix };
}

/** Extract column IDs from an AG Grid cell range (supports columns array or colIds) */
function getRangeColumnIds(range: {
    columns?: { getColId(): string }[];
    colIds?: string[];
}): string[] {
    if (range.colIds?.length) return range.colIds;
    if (Array.isArray(range.columns) && range.columns.length > 0) {
        return range.columns.map((c) => c.getColId());
    }
    return [];
}

/** Lightweight snapshot for confirm-time re-scan; avoids storing O(cells) in state */
type RangeSnapshot = { startIdx: number; endIdx: number; colIds: string[] };
type PendingProcessorDelete = { rangeSnapshots: RangeSnapshot[]; count: number };

export type CellContextMenuItem = {
    name: string;
    action: () => void;
    menuItem?: typeof RunRowsContextMenuItem;
    menuItemParams?: { totalCredits: number };
};

export function buildCellContextMenuItems(args: {
    rowId?: string;
    columnId?: string;
    rowIds: string[];
    creditCostEstimate?: number | string;
    isActionColumn: boolean;
    /** Rerun items start paid runs, so they are hidden below member role. */
    canRerun?: boolean;
    canEditCells?: boolean;
    showRowHistory: boolean;
    isManualOverride?: boolean;
    onDuplicateRow?: (rowId: string) => void;
    onRunRows?: (rowIds: string[]) => void;
    onRunCell?: (rowId: string, columnId: string) => Promise<boolean> | void;
    onRunColumn?: (mode: 'first-10' | 'all', columnId: string, options?: { onlyEmpty?: boolean }) => void;
    onToggleManualOverride?: (rowId: string, columnId: string, locked: boolean) => Promise<void> | void;
    onOpenRowHistory: (rowId: string) => void;
}): CellContextMenuItem[] {
    const items: CellContextMenuItem[] = [];
    const {
        rowId,
        columnId,
        rowIds,
        creditCostEstimate,
        isActionColumn,
        canRerun = true,
        canEditCells = true,
        showRowHistory,
        isManualOverride = false,
        onRunRows,
        onRunCell,
        onRunColumn,
        onToggleManualOverride,
        onOpenRowHistory,
    } = args;

    const n = rowIds.length;
    if (n > 0 && onRunRows) {
        const rawCostPerRow = parseFloat(String(creditCostEstimate ?? ''));
        const costPerRow = Number.isFinite(rawCostPerRow) ? rawCostPerRow : 0;
        const totalCredits = costPerRow > 0 ? n * costPerRow : 0;
        const runLabel = n === 1 ? 'Run 1 row' : `Run ${n} rows`;
        items.push({
            name: runLabel,
            action: () => onRunRows(rowIds),
            menuItem: RunRowsContextMenuItem,
            menuItemParams: { totalCredits },
        });
    }

    if (isActionColumn && columnId && canRerun) {
        if (rowId && onRunCell) {
            items.push({
                name: 'Rerun cell',
                action: () => {
                    void onRunCell(rowId, columnId);
                },
            });
        }
        if (onRunColumn) {
            items.push({
                name: 'Rerun column',
                action: () => {
                    onRunColumn('all', columnId, { onlyEmpty: false });
                },
            });
        }
    }

    if (canEditCells && rowId && columnId && onToggleManualOverride) {
        items.push({
            name: isManualOverride ? 'Unlock cell' : 'Lock cell',
            action: () => {
                void onToggleManualOverride(rowId, columnId, !isManualOverride);
            },
        });
    }

    const { onDuplicateRow } = args;
    if (canEditCells && rowId && onDuplicateRow) {
        items.push({ name: 'Duplicate row', action: () => onDuplicateRow(rowId) });
    }

    if (showRowHistory && rowId) {
        items.push({
            name: 'History',
            action: () => onOpenRowHistory(rowId),
        });
    }

    return items;
}

interface AGDataTableProps {
    columnDefs: (ColDef<TableRowData> | ColGroupDef<TableRowData>)[];
    data: TableRowData[];
    handleScroll: (scrollTop: number, scrollHeight: number, clientHeight: number) => Promise<void>;
    onRowSelectionChange?: (selectedRows: string[]) => void;
    onCellValueChanged?: (rowId: string, columnId: string, newValue: unknown, oldValue: unknown) => Promise<void>;
    onBulkCellValueChanged?: (edits: Array<{ rowId: string; columnId: string; value: unknown }>) => Promise<void>;
    /** Bulk tabular paste handler (TSV/CSV matrix anchored at focused cell) */
    onTabularPaste?: (startRowIndex: number, startColId: string, matrix: string[][]) => Promise<void> | void;
    /** Quick filter text for global search across all columns */
    quickFilterText?: string;
    /** Enable range selection for multi-cell copy/paste */
    enableRangeSelection?: boolean;
    onDuplicateRow?: (rowId: string) => void;
    /** Callback to run rows by ID (used by context menu "Run X row(s)" from highlighted cell range) */
    onRunRows?: (rowIds: string[]) => void;
    /** Credit cost per row; shown in context menu as "Run N rows (X credits)" when set */
    creditCostEstimate?: number | string;
    /** Column IDs that are processor columns; delete on these cells shows a confirmation dialog */
    processorColumnIds?: string[];
    /** Action column IDs eligible for Rerun cell / Rerun column in cell context menu */
    actionColumnIds?: string[];
    /** Toggle manual override lock on a cell */
    onToggleManualOverride?: (rowId: string, columnId: string, locked: boolean) => Promise<void> | void;
    /** Callback to rerun a single cell from context menu */
    onRunCell?: (rowId: string, columnId: string) => Promise<boolean> | void;
    /** Callback to run/rerun an action column from context menu */
    onRunColumn?: (mode: 'first-10' | 'all', columnId: string, options?: { onlyEmpty?: boolean }) => void;
    /** Column IDs that are currently selected for full-column operations (header multi-select) */
    selectedColumnIds?: Set<string>;
    /** Callback to clear header-based column selection when user interacts with cells */
    onClearSelectedColumns?: () => void;
    /** When set, ensure this column is horizontally visible */
    scrollToColumnId?: string | null;
    /** Row actions for keyboard: Enter opens, Cmd/Ctrl+Enter runs, Space toggles selection */
    onOpenRow?: (rowId: string, rowIds: string[]) => void;
    onRunRow?: (rowId: string) => void;
    selectionStateRef?: React.RefObject<SelectionState>;
    /** Row height in px (30 / 34 / 44), v3 only */
    rowHeightPx?: number;
    /** Called once AG Grid initializes and exposes its GridApi */
    onGridReady?: (event: GridReadyEvent<TableRowData>) => void;
}

export const AGDataTable = React.forwardRef<{
    api: GridApi<TableRowData> | undefined;
    fitColumns?: () => void;
}, AGDataTableProps>(({
    columnDefs,
    data,
    handleScroll,
    onRowSelectionChange,
    onCellValueChanged,
    onBulkCellValueChanged,
    onTabularPaste,
    quickFilterText,
    enableRangeSelection = true,
    onDuplicateRow,
    onRunRows,
    creditCostEstimate,
    processorColumnIds,
    actionColumnIds,
    onToggleManualOverride,
    onRunCell,
    onRunColumn,
    selectedColumnIds,
    onClearSelectedColumns,
    scrollToColumnId,
    onOpenRow,
    onRunRow,
    selectionStateRef,
    rowHeightPx = 34,
    onGridReady,
}, ref) => {
    const gridRef = useRef<AgGridReact<TableRowData>>(null);
    const routeParams = useParams<{ workbookId: string; tableId: string }>();
    const gridHostRef = useRef<HTMLDivElement>(null);
    const tableId = routeParams?.tableId;
    const gridContext = useMemo<WorkbookGridContext>(() => ({ deferredPins: new Map() }), [tableId]);
    const { deferredPins } = gridContext;

    const rememberOverflowPins = useCallback(({ columns }: ProcessUnpinnedColumnsParams<TableRowData>) => {
        // The gutter's lockPinned keeps it out of AG Grid's overflow list.
        for (const column of columns) {
            const side = column.getPinned();
            if (side) deferredPins.set(column, side === 'right' ? 'right' : 'left');
        }
        return columns;
    }, [deferredPins]);

    const restoreOverflowPins = useCallback((api: GridApi<TableRowData>) => {
        const host = gridHostRef.current;
        if (!host || api.isDestroyed() || deferredPins.size === 0 ||
            api.getEditingCells().length || host.querySelector('.ag-header-cell input:focus')) return;
        // AG Grid pads its body viewport to hide the native scrollbar. Use the visible body.
        const body = host.querySelector<HTMLElement>('.ag-body');
        const scrollbar = body?.querySelector<HTMLElement>('.ag-body-vertical-scroll:not(.ag-scrollbar-invisible)');
        const viewportWidth = (body?.clientWidth ?? 0) - (scrollbar?.offsetWidth ?? 0);
        const pinned = [...api.getDisplayedLeftColumns(), ...api.getDisplayedRightColumns()];
        let extraWidth = viewportWidth - MIN_SCROLLING_WIDTH -
            pinned.reduce((width, column) => width + column.getActualWidth(), 0);
        const state = [];
        for (const [column, side] of deferredPins) {
            const colId = column.getColId();
            if (api.getColumn(colId) !== column || column.getPinned()) {
                deferredPins.delete(column);
            } else if (column.isVisible() && column.getActualWidth() <= extraWidth) {
                extraWidth -= column.getActualWidth();
                state.push({ colId, pinned: side });
                deferredPins.delete(column);
            }
        }
        if (state.length) api.applyColumnState({ state });
    }, [deferredPins]);

    const pinFrame = useRef<number | null>(null);
    const schedulePinRestore = useCallback(({ api }: { api: GridApi<TableRowData> }) => {
        if (deferredPins.size === 0 || pinFrame.current !== null) return;
        // Wait for the grid to update its pinned containers and scrollbar.
        pinFrame.current = requestAnimationFrame(() => {
            pinFrame.current = null;
            restoreOverflowPins(api);
        });
    }, [deferredPins, restoreOverflowPins]);

    useEffect(() => () => {
        if (pinFrame.current !== null) cancelAnimationFrame(pinFrame.current);
        pinFrame.current = null;
    }, [schedulePinRestore]);

    const forgetManualPins = useCallback((event: ColumnPinnedEvent<TableRowData>) => {
        if (event.source === 'viewportSizeFeature') return;
        for (const column of event.columns ?? []) {
            if (column.getPinned() === event.pinned) deferredPins.delete(column);
        }
    }, [deferredPins]);

    const routeParamsRef = useRef(routeParams);
    routeParamsRef.current = routeParams;
    // The row history page is part of the V3 design.
    const { can } = useRole();
    const canRerunRef = useRef(can('member'));
    canRerunRef.current = can('member');
    const [pendingRerunColumn, setPendingRerunColumn] = useState<string | null>(null);
    const v3 = useV3();
    const showRowHistory = true;
    const showRowHistoryRef = useRef(showRowHistory);
    showRowHistoryRef.current = showRowHistory;
    const onToggleManualOverrideRef = useRef(onToggleManualOverride);
    onToggleManualOverrideRef.current = onToggleManualOverride;
    const [ossContextMenu, setOssContextMenu] = useState<{
        x: number;
        y: number;
        items: Array<{ name: string; action: () => void }>;
    } | null>(null);
    const lastVerticalScrollTopRef = useRef<number>(0);

    // Volatile refs — updated every render so stable callbacks always read the latest value
    const onDuplicateRowRef = useRef(onDuplicateRow);
    onDuplicateRowRef.current = onDuplicateRow;
    const onRunRowsRef = useRef(onRunRows);
    onRunRowsRef.current = onRunRows;
    const onRunCellRef = useRef(onRunCell);
    onRunCellRef.current = onRunCell;
    const onRunColumnRef = useRef(onRunColumn);
    onRunColumnRef.current = onRunColumn;
    const actionColumnSet = useMemo(() => new Set(actionColumnIds ?? []), [actionColumnIds]);
    const actionColumnSetRef = useRef(actionColumnSet);
    actionColumnSetRef.current = actionColumnSet;
    const creditCostEstimateRef = useRef(creditCostEstimate);
    creditCostEstimateRef.current = creditCostEstimate;
    const onCellValueChangedRef = useRef(onCellValueChanged);
    onCellValueChangedRef.current = onCellValueChanged;
    const onBulkCellValueChangedRef = useRef(onBulkCellValueChanged);
    onBulkCellValueChangedRef.current = onBulkCellValueChanged;
    const onTabularPasteRef = useRef(onTabularPaste);
    onTabularPasteRef.current = onTabularPaste;
    const handleScrollRef = useRef(handleScroll);
    handleScrollRef.current = handleScroll;
    const onRowSelectionChangeRef = useRef(onRowSelectionChange);
    onRowSelectionChangeRef.current = onRowSelectionChange;
    const onClearSelectedColumnsRef = useRef(onClearSelectedColumns);
    onClearSelectedColumnsRef.current = onClearSelectedColumns;
    const onGridReadyRef = useRef(onGridReady);
    onGridReadyRef.current = onGridReady;

    const selectedColumnIdsRef = useRef<Set<string>>(selectedColumnIds ?? new Set());
    const [gridEdition, setGridEdition] = useState<GridEdition | null>(null);

    useEffect(() => {
        let current = true;
        registerGridModules(process.env.NEXT_PUBLIC_AG_GRID_LICENSE).then(
            (edition) => {
                if (current) {
                    setGridEdition(edition);
                }
            },
            () => {
                if (current) {
                    setGridEdition('community');
                }
            },
        );
        return () => {
            current = false;
        };
    }, []);

    useEffect(() => {
        const prevIds = selectedColumnIdsRef.current;
        selectedColumnIdsRef.current = selectedColumnIds ?? new Set();
        const api = gridRef.current?.api;
        if (!api) return;
        // Refresh only the columns whose selection state actually changed to avoid
        // touching every cell on every upstream render.
        const changed = new Set<string>();
        for (const id of prevIds) changed.add(id);
        for (const id of selectedColumnIds ?? []) changed.add(id);
        if (changed.size > 0) {
            api.refreshCells({ columns: [...changed], force: false });
        }
    }, [selectedColumnIds]);

    // Horizontal auto-scroll: keep the active simulation column in view.
    const lastScrolledColumnIdRef = useRef<string | null>(null);
    useEffect(() => {
        if (!scrollToColumnId) {
            lastScrolledColumnIdRef.current = null;
            return;
        }
        if (lastScrolledColumnIdRef.current === scrollToColumnId) return;

        let flashRaf = 0;
        let flashTimer: ReturnType<typeof setTimeout> | undefined;
        const api = gridRef.current?.api;
        // A new column only exists after the metadata reload re-renders columnDefs; retry then.
        if (api && api.getColumn(scrollToColumnId)) {
            api.ensureColumnVisible(scrollToColumnId);
            // The virtualized header renders after ensureColumnVisible; look it up next frame.
            flashRaf = requestAnimationFrame(() => {
                const header = document.querySelector(`.ag-header-cell[col-id="${CSS.escape(scrollToColumnId)}"]`);
                if (!header) return;
                header.classList.add('tx-header-flash');
                flashTimer = setTimeout(() => header.classList.remove('tx-header-flash'), 1200);
            });
            // Provide visual feedback that the user "landed" on the right column.
            // (Safely guarded in case enterprise/community API surface differs.)
            try {
                (api as any).flashCells?.({
                    columns: [scrollToColumnId],
                    flashDelay: 200,
                    fadeDelay: 800,
                });
            } catch {
                // no-op
            }
            lastScrolledColumnIdRef.current = scrollToColumnId;
        }
        return () => {
            cancelAnimationFrame(flashRaf);
            clearTimeout(flashTimer);
            document.querySelectorAll('.tx-header-flash').forEach(el => el.classList.remove('tx-header-flash'));
        };
    }, [scrollToColumnId, columnDefs]);

    const [pendingProcessorDelete, setPendingProcessorDelete] = useState<PendingProcessorDelete | null>(null);
    const pendingProcessorDeleteRef = useRef<PendingProcessorDelete | null>(null);
    const processorSet = useMemo(() => new Set(processorColumnIds ?? []), [processorColumnIds]);
    const isPasteInProgressRef = useRef(false);
    const pendingPasteEditsRef = useRef<Map<string, { rowId: string; columnId: string; value: unknown }>>(new Map());

    const customTheme = useMemo(
        () =>
            texauGridTheme.withParams({
                rowHoverColor: 'color-mix(in srgb, var(--color-ink) 4%, transparent)',
                selectedRowBackgroundColor: 'color-mix(in srgb, var(--primary) 6%, transparent)',
            }),
        [],
    );

    // Default column definition with sorting enabled
    const defaultColDef = useMemo<ColDef<TableRowData>>(() => ({
        sortable: true,
        resizable: true,
        tooltipValueGetter: (p) => (typeof p.value === 'string' ? p.value : undefined),
        filter: true,
        // Apply visual highlight to all cells in selected columns
        cellClass: (params: CellClassParams<TableRowData>) => {
            const colId = params.column?.getColId?.();
            if (!colId) return '';
            return selectedColumnIdsRef.current.has(colId) ? 'ag-col-selected' : '';
        },
        cellClassRules: {
            'texau-row-selected': ({ data }) => {
                const state = selectionStateRef?.current;
                return Boolean(state && data?.id && isVirtuallySelected(state, data.id));
            },
        },
        // Prevent Delete/Backspace when entire table is selected, or show confirm when processor cells are selected
        suppressKeyboardEvent: (params) => {
            const { event, api } = params;
            if (suppressGutterKey(event) || suppressGridKey(event, params.editing, v3)) return true;
            if (event.key !== 'Delete' && event.key !== 'Backspace') return false;
            const ranges = api.getCellRanges?.() ?? [];
            if (ranges.length === 0) return false;

            const totalRows = api.getDisplayedRowCount();

            // Full-table short-circuit first: avoid any row iteration when user selected all rows
            for (const range of ranges) {
                const startRow = range.startRow as { rowIndex?: number } | undefined;
                const endRow = range.endRow as { rowIndex?: number } | undefined;
                const startIdx = Math.min(startRow?.rowIndex ?? 0, endRow?.rowIndex ?? 0);
                const endIdx = Math.max(startRow?.rowIndex ?? 0, endRow?.rowIndex ?? 0);
                if (endIdx - startIdx + 1 >= totalRows) {
                    return true;
                }
            }

            // Processor column intersection only (O(selected-cols), no row loop)
            const rangeSnapshots: RangeSnapshot[] = [];
            let count = 0;
            for (const range of ranges) {
                const startRow = range.startRow as { rowIndex?: number } | undefined;
                const endRow = range.endRow as { rowIndex?: number } | undefined;
                const startIdx = Math.min(startRow?.rowIndex ?? 0, endRow?.rowIndex ?? 0);
                const endIdx = Math.max(startRow?.rowIndex ?? 0, endRow?.rowIndex ?? 0);
                const rangeColIds = getRangeColumnIds(range);
                const processorColIdsInRange = rangeColIds.filter((id) => processorSet.has(id));
                if (processorColIdsInRange.length === 0) continue;
                const numRows = endIdx - startIdx + 1;
                rangeSnapshots.push({ startIdx, endIdx, colIds: processorColIdsInRange });
                count += numRows * processorColIdsInRange.length;
            }
            if (count > 0) {
                const pending = { rangeSnapshots, count };
                setPendingProcessorDelete(pending);
                pendingProcessorDeleteRef.current = pending;
                return true;
            }
            return false;
        },
    }), [selectionStateRef, processorSet, v3]);

    const handleConfirmDeleteProcessorCells = useCallback(async () => {
        const pending = pendingProcessorDeleteRef.current;
        if (!pending?.rangeSnapshots?.length) return;
        const api = gridRef.current?.api;
        if (!api) {
            setPendingProcessorDelete(null);
            pendingProcessorDeleteRef.current = null;
            return;
        }
        const cb = onCellValueChangedRef.current;
        const promises: Promise<void>[] = [];
        for (const { startIdx, endIdx, colIds } of pending.rangeSnapshots) {
            for (let r = startIdx; r <= endIdx; r++) {
                const node = api.getDisplayedRowAtIndex(r);
                if (!node?.data?.id) continue;
                const rowId = node.data.id as string;
                for (const colId of colIds) {
                    const p = cb?.(rowId, colId, null, node.data[colId]);
                    if (p) promises.push(p);
                }
            }
        }
        setPendingProcessorDelete(null);
        pendingProcessorDeleteRef.current = null;
        if (promises.length === 0) return;
        const results = await Promise.allSettled(promises);
        const failed = results.filter((r) => r.status === 'rejected').length;
        if (failed > 0) {
            toast.error(
                failed === 1
                    ? 'Failed to clear 1 processor cell. Please try again.'
                    : `Failed to clear ${failed} processor cells. Please try again.`
            );
        }
    }, []);

    const handleCancelDeleteProcessorCells = useCallback(() => {
        setPendingProcessorDelete(null);
        pendingProcessorDeleteRef.current = null;
    }, []);

    const handleProcessorDeleteDialogOpenChange = useCallback((open: boolean) => {
        if (!open) {
            setPendingProcessorDelete(null);
            pendingProcessorDeleteRef.current = null;
        }
    }, []);

    // Process cell value for clipboard copy - extract value from {value, status} objects
    const processCellForClipboard = useCallback((params: { value: unknown }) => {
        const cellValue = params.value;
        // If cell data is an object with a 'value' property, extract it
        if (cellValue && typeof cellValue === 'object' && 'value' in cellValue) {
            return (cellValue as { value?: string | null }).value ?? '';
        }
        // For primitive values, return as-is
        return cellValue ?? '';
    }, []);

    // Process data from clipboard for paste - ensure clean data without empty rows
    const processDataFromClipboard = useCallback((params: { data: string[][] }): string[][] | null => {
        // Filter out any completely empty rows that might be added
        const filteredData = params.data.filter(row =>
            row.some(cell => cell !== null && cell !== undefined && cell !== '')
        );
        // Multi-cell pastes go through handleWrapperPasteCapture → onTabularPaste.
        // Returning null cancels AG Grid's own Ctrl+V paste so the data is not written twice.
        const isMultiCell = filteredData.length > 1 || (filteredData[0]?.length ?? 0) > 1;
        if (isMultiCell && onTabularPasteRef.current) return null;
        // Clipboard processing is part of paste flow. Mark session as active in case
        // grid-level paste lifecycle events are delayed.
        isPasteInProgressRef.current = true;
        return filteredData;
    }, []);

    const flushPendingPasteEdits = useCallback(async () => {
        const onBulkUpdate = onBulkCellValueChangedRef.current;
        if (!onBulkUpdate || pendingPasteEditsRef.current.size === 0) return;

        const edits = [...pendingPasteEditsRef.current.values()];
        pendingPasteEditsRef.current.clear();

        try {
            await onBulkUpdate(edits);
        } catch {
            // Error handling/toast is managed in the table data layer.
        }
    }, []);

    const handlePasteStart = useCallback((_event: PasteStartEvent<TableRowData>) => {
        isPasteInProgressRef.current = true;
        pendingPasteEditsRef.current.clear();
    }, []);

    const handlePasteEnd = useCallback((_event: PasteEndEvent<TableRowData>) => {
        isPasteInProgressRef.current = false;
        void flushPendingPasteEdits();
    }, [flushPendingPasteEdits]);

    // Context menu: "Run X row(s)" from highlighted cell range + Rerun cell / Rerun column for action columns
    const getContextMenuItems = useCallback(
        (params: GetContextMenuItemsParams<TableRowData>) => {
            // Only show context menu when right-clicking on an actual data cell.
            // params.node is null when clicking on empty grid space (padding rows, below all rows, etc.)
            // params.column is null when clicking outside cell columns.
            if (!params.node || !params.column) {
                return [];
            }
            const { node } = params;
            const rowId = node.data?.id;
            const columnId = params.column.getColId?.();
            const isActionColumn = Boolean(columnId && actionColumnSetRef.current.has(columnId));

            const api = params.api;
            const ranges = api.getCellRanges?.() ?? null;
            const rowIndexSet = new Set<number>();
            if (onRunRowsRef.current) {
                for (const range of ranges ?? []) {
                    const startRow = range.startRow as { rowIndex?: number } | undefined;
                    const endRow = range.endRow as { rowIndex?: number } | undefined;
                    const start = Math.min(startRow?.rowIndex ?? 0, endRow?.rowIndex ?? 0);
                    const end = Math.max(startRow?.rowIndex ?? 0, endRow?.rowIndex ?? 0);
                    for (let i = start; i <= end; i++) rowIndexSet.add(i);
                }
            }
            const rowIds = [...rowIndexSet]
                .map((i) => api.getDisplayedRowAtIndex(i)?.data?.id)
                .filter(Boolean) as string[];

            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            return buildCellContextMenuItems({
                rowId,
                columnId,
                rowIds,
                creditCostEstimate: creditCostEstimateRef.current,
                isActionColumn,
                canRerun: canRerunRef.current,
                canEditCells: canRerunRef.current,
                showRowHistory: showRowHistoryRef.current,
                isManualOverride: Boolean(
                    columnId &&
                    (params.node?.data?.[columnId] as { isManualOverride?: boolean } | undefined)?.isManualOverride
                ),
                onDuplicateRow: onDuplicateRowRef.current,
                onRunRows: onRunRowsRef.current,
                onRunCell: onRunCellRef.current,
                // Rerun column bills every row: confirm first.
                onRunColumn: onRunColumnRef.current ? (_mode, colId) => setPendingRerunColumn(colId) : undefined,
                onToggleManualOverride: onToggleManualOverrideRef.current,
                onOpenRowHistory: () => openGridRowHistory(api, node, columnId, routeParamsRef.current?.tableId),
            }) as any;
        },
        []
    );

    const handleCellKeyDown = useCallback((e: CellKeyDownEvent<TableRowData>) => {
        const ev = e.event as KeyboardEvent | null;
        const rowId = e.data?.id;
        if (!ev || !rowId) return;
        const action = gridKeyAction(ev, e.api.getEditingCells().length > 0);
        if (!v3) return;
        if (action === 'open' && e.node && e.column.isCellEditable(e.node)) return; // editable cells: Enter starts editing
        if (action === 'open') {
            ev.preventDefault();
            const ids: string[] = [];
            e.api.forEachNodeAfterFilterAndSort((n) => { if (n.data?.id) ids.push(n.data.id); });
            onOpenRow?.(rowId, ids);
        } else if (action === 'toggle' && e.node && !ev.repeat) {
            const st = selectionStateRef?.current;
            if (st) st.onRowClick(rowId, e.node, e.api); else e.node.setSelected(!e.node.isSelected());
            ev.preventDefault();
        } else if (action === 'run') {
            ev.preventDefault();
            if (!ev.repeat && canRerunRef.current && actionColumnSet.size > 0) onRunRow?.(rowId);
        }
    }, [onOpenRow, onRunRow, selectionStateRef, v3, actionColumnSet]);

    // Fit columns to header + first 50 values, clamped 120-320. session-only, no backend width field.
    const fitColumns = useCallback((api: GridApi<TableRowData>) => {
        if (!v3) return;
        const ctx = document.createElement('canvas').getContext('2d');
        if (!ctx) return;
        const font = '"PP Mori"';
        const widths: { key: string; newWidth: number }[] = [];
        for (const col of api.getColumns() ?? []) {
            const def = col.getColDef();
            if (!def.field || FIT_COLUMNS_SKIP.has(def.field) || FIT_COLUMNS_SKIP.has(col.getColId())) continue;
            ctx.font = `600 13px ${font}`;
            let max = ctx.measureText(String(def.headerName ?? '')).width + 44;
            ctx.font = `450 14px ${font}`;
            let i = 0;
            api.forEachNode((n) => {
                if (i++ >= 50) return;
                const v = api.getCellValue({ rowNode: n, colKey: col.getColId() });
                const t = typeof v === 'string' ? v : typeof v === 'number' ? String(v) : v && typeof v === 'object' ? JSON.stringify(v) : '';
                max = Math.max(max, ctx.measureText(t).width);
            });
            widths.push({ key: col.getColId(), newWidth: Math.min(320, Math.max(120, Math.ceil(max + 24))) });
        }
        api.setColumnWidths(widths);
    }, [v3]);

    useImperativeHandle(ref, () => ({
        // Getter ensures parent always reads the live AG Grid API, not a mount-time snapshot
        get api() { return gridRef.current?.api; },
        fitColumns: () => { const api = gridRef.current?.api; if (api) fitColumns(api); },
    }), [fitColumns]);

    const handleSelectionChanged = useCallback((_event: SelectionChangedEvent<TableRowData>) => {
        const api = gridRef.current?.api;
        if (!api) return;
        // Refresh header to update header checkbox state
        api.refreshHeader();
        const cb = onRowSelectionChangeRef.current;
        if (cb) {
            cb(api.getSelectedRows().map((row: TableRowData) => row.id));
        }
    }, []);

    const handleCellMouseDown = useCallback((event: CellMouseDownEvent<TableRowData>) => {
        if (!event.isEventHandlingSuppressed && selectedColumnIdsRef.current.size > 0) {
            onClearSelectedColumnsRef.current?.();
        }
    }, []);

    const handleBodyScroll = useCallback((event: BodyScrollEvent) => {
        // Guard: Only process vertical scroll events to avoid lag on horizontal scroll
        const scrollTop = event.top ?? 0;
        // Skip if vertical position hasn't changed (horizontal-only scroll)
        if (scrollTop === lastVerticalScrollTopRef.current) return;
        lastVerticalScrollTopRef.current = scrollTop;
        const api = gridRef.current?.api;
        if (api) {
            const verticalPixelRange = api.getVerticalPixelRange();
            const scrollHeight = verticalPixelRange?.bottom || 0;
            const clientHeight = (verticalPixelRange?.bottom || 0) - (verticalPixelRange?.top || 0);
            handleScrollRef.current(scrollTop, scrollHeight, clientHeight);
        }
    }, []);

    const handleCellValueChanged = useCallback((event: CellValueChangedEvent<TableRowData>) => {
        // Only trigger if value actually changed and required data exists
        if (event.data?.id && event.colDef?.field && event.newValue !== event.oldValue) {
            if (isPasteInProgressRef.current && onBulkCellValueChangedRef.current) {
                const rowId = event.data.id;
                const columnId = event.colDef.field;
                const key = `${rowId}::${columnId}`;
                pendingPasteEditsRef.current.set(key, {
                    rowId,
                    columnId,
                    value: event.newValue,
                });
                return;
            }

            onCellValueChangedRef.current?.(
                event.data.id,
                event.colDef.field,
                event.newValue,
                event.oldValue
            );
        }
    }, []);

    const handleWrapperPasteCapture = useCallback((e: React.ClipboardEvent<HTMLDivElement>) => {
        if (!onTabularPasteRef.current) return;
        const payload = resolveTabularPastePayload({
            api: gridRef.current?.api,
            gridEdition,
            target: e.target as HTMLElement | null,
            clipboardText: e.clipboardData?.getData('text/plain') ?? '',
        });
        if (!payload) return;

        e.preventDefault();
        e.stopPropagation();
        void onTabularPasteRef.current(payload.startRowIndex, payload.startColId, payload.matrix);
    }, [gridEdition]);

    return (
        <div
            ref={gridHostRef}
            onBlurCapture={(event) => {
                const api = gridRef.current?.api;
                if (api && (event.target as HTMLElement).matches('.ag-header-cell input')) schedulePinRestore({ api });
            }}
            onPasteCapture={handleWrapperPasteCapture}
            className={cn(
                'ag-texau-theme texau-workbook-grid min-h-0 flex-1 overflow-hidden',
                v3 && 'bg-background',
                v3 && rowHeightPx >= 44 && 'texau-density-comfortable'
            )}
            style={{ height: '100%', width: '100%' }}
        >
            {gridEdition ? (
            <AgGridReact
                ref={gridRef}
                theme={customTheme}
                context={gridContext}
                processUnpinnedColumns={rememberOverflowPins}
                onGridSizeChanged={schedulePinRestore}
                onDisplayedColumnsChanged={schedulePinRestore}
                onColumnResized={(event) => { if (event.finished) schedulePinRestore(event); }}
                onCellEditingStopped={schedulePinRestore}
                onColumnPinned={forgetManualPins}
                columnDefs={columnDefs || []}
                rowData={data || []}
                // The grid mounts with no rows while data loads, and its "No Rows To Show" overlay
                // leaves that text in an aria-live region after rows arrive. The footer's
                // "Add rows" is the empty state, so the overlay is not needed.
                suppressNoRowsOverlay
                defaultColDef={defaultColDef}
                suppressContextMenu={gridEdition !== 'enterprise'}
                // Row selection config (AG Grid v34 object format)
                // checkboxes: false - we use custom Serial # column for checkboxes
                rowSelection={{
                    mode: 'multiRow',
                    enableClickSelection: false,
                    checkboxes: false,
                    headerCheckbox: false,
                }}
                headerHeight={v3 ? 36 : 34}
                rowHeight={v3 ? rowHeightPx : 37}
                onGridReady={(e) => onGridReadyRef.current?.(e)}
                onFirstDataRendered={(e) => fitColumns(e.api)}
                onCellKeyDown={handleCellKeyDown}
                tooltipShowDelay={400}
                tooltipHideDelay={8000}
                tooltipShowMode="whenTruncated"
                tooltipInteraction
                domLayout="normal"
                enableCellTextSelection={true}
                suppressScrollOnNewData={false}
                suppressHorizontalScroll={false}
                // TODO: ADD BACK WHEN READY
                suppressMovableColumns={true}
                alwaysShowVerticalScroll={false}
                // suppressColumnVirtualisation={true}
                // Cell selection, clipboard, and the context menu need the enterprise modules.
                {...(gridEdition === 'enterprise'
                    ? {
                        cellSelection: enableRangeSelection ? { handle: { mode: 'fill' as const } } : false,
                        allowContextMenuWithControlKey: true,
                        copyHeadersToClipboard: false,
                        processCellForClipboard,
                        processDataFromClipboard,
                        suppressClipboardPaste: false,
                        getContextMenuItems,
                        onPasteStart: handlePasteStart,
                        onPasteEnd: handlePasteEnd,
                    }
                    : {
                        onCellContextMenu: (params: CellContextMenuEvent<TableRowData>) => {
                            const mouseEvent = params.event as MouseEvent | null | undefined;
                            mouseEvent?.preventDefault?.();
                            const rowId = params.node?.data?.id;
                            const columnId = params.column?.getColId?.();
                            const isActionColumn = Boolean(columnId && actionColumnSetRef.current.has(columnId));
                            const isManualOverride = Boolean(
                                columnId &&
                                (params.node?.data?.[columnId] as { isManualOverride?: boolean } | undefined)?.isManualOverride
                            );
                            const items = buildCellContextMenuItems({
                                rowId,
                                columnId,
                                rowIds: rowId ? [rowId] : [],
                                creditCostEstimate: creditCostEstimateRef.current,
                                isActionColumn,
                                canRerun: canRerunRef.current,
                                canEditCells: canRerunRef.current,
                                showRowHistory: showRowHistoryRef.current,
                                isManualOverride,
                                onDuplicateRow: onDuplicateRowRef.current,
                                onRunRows: onRunRowsRef.current,
                                onRunCell: onRunCellRef.current,
                                onRunColumn: onRunColumnRef.current ? (_mode, colId) => setPendingRerunColumn(colId) : undefined,
                                onToggleManualOverride: onToggleManualOverrideRef.current,
                                onOpenRowHistory: () => {
                                    if (params.node && columnId) {
                                        openGridRowHistory(params.api, params.node, columnId, routeParamsRef.current?.tableId);
                                    }
                                },
                            });
                            if (items.length > 0 && mouseEvent) {
                                setOssContextMenu({
                                    x: mouseEvent.clientX,
                                    y: mouseEvent.clientY,
                                    items: items.map((item) => ({ name: item.name, action: item.action })),
                                });
                            }
                        },
                    })}
                // Keyboard navigation - Excel-like behavior
                enterNavigatesVerticallyAfterEdit={true}
                // Global search - quick filter across all columns
                quickFilterText={quickFilterText}
                // Include hidden fields in quick filter
                includeHiddenColumnsInQuickFilter={true}
                getRowId={(params: GetRowIdParams<TableRowData>) => params.data?.id || ''}
                onSelectionChanged={handleSelectionChanged}
                onCellMouseDown={handleCellMouseDown}
                onBodyScroll={handleBodyScroll}
                // Native cell editing support
                stopEditingWhenCellsLoseFocus={true}
                // Disable automatic re-sorting after cell edits - users found this confusing
                // Sort only happens when user explicitly clicks sort in column menu
                deltaSort={false}
                // Prevent automatic sorting when row data changes
                // Suppress automatic re-sorting when row update transactions are applied
                // Allow undo/redo of edits
                undoRedoCellEditing={true}
                undoRedoCellEditingLimit={10}
                onCellValueChanged={handleCellValueChanged}
            />
            ) : null}
            {ossContextMenu ? (
                <OssCellContextMenu
                    x={ossContextMenu.x}
                    y={ossContextMenu.y}
                    items={ossContextMenu.items}
                    onClose={() => setOssContextMenu(null)}
                />
            ) : null}
            <AlertDialog open={pendingProcessorDelete !== null} onOpenChange={handleProcessorDeleteDialogOpenChange}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>Clear processor cell(s)?</AlertDialogTitle>
                        <AlertDialogDescription>
                            You are about to clear {pendingProcessorDelete?.count ?? 0} cell(s) in processor column(s). This cannot be undone. Continue?
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel onClick={handleCancelDeleteProcessorCells}>Cancel</AlertDialogCancel>
                        <AlertDialogAction onClick={handleConfirmDeleteProcessorCells}>Clear</AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
            <AlertDialog open={pendingRerunColumn !== null} onOpenChange={(open) => { if (!open) setPendingRerunColumn(null); }}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>Rerun this column?</AlertDialogTitle>
                        <AlertDialogDescription>
                            This reruns every row, including rows that already have a value, and uses credits for each row. Continue?
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                        <AlertDialogAction
                            onClick={() => {
                                if (pendingRerunColumn) onRunColumnRef.current?.('all', pendingRerunColumn, { onlyEmpty: false });
                                setPendingRerunColumn(null);
                            }}
                        >
                            Rerun
                        </AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </div>
    );
});

AGDataTable.displayName = 'AGDataTable';
