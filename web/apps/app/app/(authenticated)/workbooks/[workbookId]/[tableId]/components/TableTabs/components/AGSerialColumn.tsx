/**
 * AG Grid Left-Hand Gutter Column Components
 *
 * Splits the left-hand pinned gutter into three compact columns:
 *  1. rowNumber         - 1-based row index
 *  2. rowSelect (36px)  - virtual SelectionState checkbox (header + cell)
 *  3. rowActions (84px) - header bulk run/cancel/warning; cell Run row + Open row + Row history
 *
 * Selection is driven entirely by the virtual SelectionState ref —
 * no AG Grid api.selectAll() / node.setSelected() is used.  This means:
 *  - New rows loaded via pagination scroll are automatically shown as
 *    checked when selectAllActive = true (no modelUpdated listener needed).
 *  - Individual row clicks refresh only that row's gutter cells synchronously (O(1)).
 *  - Select-all / deselect-all refresh the full gutter columns synchronously.
 */

import { isVirtuallySelected, type SelectionState } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/ProspectDetailTable/hooks/useTableRowOperations';
import { serialRunTitle } from '@/lib/runSummary';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { useV3 } from '@/providers/V3Provider';
import type { TableRowData } from '@/services/types';
import type { GridApi, ICellRendererParams, IHeaderParams, IRowNode } from 'ag-grid-community';
import { AlertTriangle, Coins, History, Loader2, PanelRightOpen, Play, X } from 'lucide-react';
import { useParams } from 'next/navigation';
import { openGridRowHistory } from '@/components/v3/workbook-data/openRowHistory';
import type React from 'react';
import { memo, useCallback, useState, useSyncExternalStore } from 'react';
import { HeaderCheckbox, type HeaderCheckboxState, RowCheckbox } from './AGCheckbox';
import { Tooltip, TooltipContent, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';
import { Button } from '@repo/design-system/components/ui/button';

const SYSTEM_FIELDS = new Set(['id', 'rowNumber', 'rowSelect', 'rowActions']);

function useDisplayedRowNumber(node: IRowNode<TableRowData>) {
    const subscribe = useCallback((notify: () => void) => {
        node?.addEventListener?.('rowIndexChanged', notify);
        return () => node?.removeEventListener?.('rowIndexChanged', notify);
    }, [node]);
    const getSnapshot = useCallback(() => (node?.rowIndex ?? -1) + 1, [node]);
    return useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}

// ---------------------------------------------------------------------------
// 1. RowNumberHeader & RowNumberCell
// ---------------------------------------------------------------------------

/** Compact header for the 1-based row number column. */
export const RowNumberHeader = () => (
    <div className="flex h-full w-full select-none items-center justify-center px-1 font-sans text-xs font-medium text-muted-foreground">
        #
    </div>
);
RowNumberHeader.displayName = 'RowNumberHeader';

/** Compact 1-based row number cell. */
export const RowNumberCell = memo((params: ICellRendererParams<TableRowData>) => {
    const rowNumber = useDisplayedRowNumber(params.node);

    return (
        <div className="flex h-full w-full items-center justify-center px-1">
            <span className="font-sans text-xs leading-[1.2] text-muted-foreground tabular-nums">
                {rowNumber || ''}
            </span>
        </div>
    );
});
RowNumberCell.displayName = 'RowNumberCell';

// ---------------------------------------------------------------------------
// 2. RowSelectHeader & RowSelectCell
// ---------------------------------------------------------------------------

interface RowSelectHeaderProps extends IHeaderParams {
    /** Virtual selection state ref — drives checkbox display without AG Grid selection API */
    selectionStateRef?: React.RefObject<SelectionState>;
}

/**
 * Row-selection checkbox header.
 * Not memoised so api.refreshHeader() always re-reads the latest ref values.
 */
export const RowSelectHeader = (params: RowSelectHeaderProps) => {
    const { api, selectionStateRef } = params;

    let headerCheckboxState: HeaderCheckboxState = 'none';
    if (selectionStateRef) {
        const state = selectionStateRef.current;
        if (state.selectAllActive) {
            headerCheckboxState = state.deselectedRowIds.size === 0 ? 'all' : 'some';
        } else if (state.manuallySelectedIds.size > 0) {
            // Count only rows currently rendered after filter/sort that are in
            // manuallySelectedIds.  A simple size-vs-displayedCount comparison is
            // unreliable because manuallySelectedIds may hold IDs from a previous
            // page/filter that are no longer displayed, producing a false "all" state.
            let displayedSelectedCount = 0;
            let displayedCount = 0;
            api?.forEachNodeAfterFilterAndSort((node) => {
                if (node.data) {
                    displayedCount++;
                    if (state.manuallySelectedIds.has((node.data as { id: string }).id)) {
                        displayedSelectedCount++;
                    }
                }
            });
            headerCheckboxState = displayedCount > 0 && displayedSelectedCount >= Math.max(displayedCount, state.totalRows)
                ? 'all'
                : 'some';
        }
    }

    const handleHeaderCheckboxClick = useCallback(() => {
        if (api && selectionStateRef) {
            selectionStateRef.current.onToggleSelectAll(api, headerCheckboxState === 'all');
        }
    }, [api, headerCheckboxState, selectionStateRef]);

    return (
        <div className="flex h-full w-full items-center justify-center">
            <HeaderCheckbox state={headerCheckboxState} onClick={handleHeaderCheckboxClick} />
        </div>
    );
};
RowSelectHeader.displayName = 'RowSelectHeader';

interface RowSelectCellProps extends ICellRendererParams<TableRowData> {
    /** Virtual selection state ref — drives checked state without node.isSelected() */
    selectionStateRef?: React.RefObject<SelectionState>;
}

/**
 * Row-selection checkbox cell.
 *
 * Checked state is derived from the virtual SelectionState ref rather than
 * node.isSelected() so that:
 *  1. New rows loaded via scroll are immediately shown as checked when
 *     selectAllActive = true (no autoSelectNewRows listener needed).
 *  2. Individual row clicks refresh only this row's gutter cells (O(1) via api.refreshCells).
 */
export const RowSelectCell = memo((params: RowSelectCellProps) => {
    const { node, api, data, selectionStateRef } = params;
    const rowNumber = useDisplayedRowNumber(node);

    const selectionState = selectionStateRef?.current;
    const rowId = data?.id ?? '';
    const isSelected = selectionState
        ? isVirtuallySelected(selectionState, rowId)
        : (node?.isSelected() || false);

    const handleCheckboxChange = useCallback(() => {
        if (selectionState && rowId && node && api) {
            // Virtual selection path — used by ProspectDetailTable for cross-page awareness.
            selectionState.onRowClick(rowId, node as IRowNode, api as GridApi);
        } else if (node) {
            // Fallback for read-only / tutorial tables where selectionStateRef is not
            // provided.  Delegates to AG Grid's native selection so the checkbox is
            // never a silent no-op.
            node.setSelected(!node.isSelected());
        }
    }, [selectionState, rowId, node, api]);

    return (
        <div className="flex h-full w-full items-center justify-center">
            <RowCheckbox checked={isSelected} onChange={handleCheckboxChange} rowNumber={rowNumber || undefined} />
        </div>
    );
});
RowSelectCell.displayName = 'RowSelectCell';

// ---------------------------------------------------------------------------
// 3. RowActionsHeader & RowActionsCell
// ---------------------------------------------------------------------------

/** Shape of the mutable live-data ref passed to RowActionsHeader */
export interface SerialHeaderLive {
    selectedRowCount?: number;
    isRunning?: boolean;
    isPolling?: boolean;
    creditCostEstimate?: number;
    onRunSelectedRows?: () => void;
    onCancelJobs?: () => void;
    /** Names of columns with broken input mappings */
    brokenMappingColumnNames?: string[];
}

interface RowActionsHeaderProps extends IHeaderParams {
    liveRef?: { current: SerialHeaderLive };
    selectedRowCount?: number;
    isRunning?: boolean;
    isPolling?: boolean;
    hasProcessorColumns?: boolean;
    creditCostEstimate?: number;
    onRunSelectedRows?: () => void;
    onCancelJobs?: () => void;
}

/**
 * Row-actions column header (bulk run, cancel, and broken-mapping warning).
 * Not memoised so api.refreshHeader() always re-reads the latest ref values.
 */
export const RowActionsHeader = (params: RowActionsHeaderProps) => {
    const { liveRef, hasProcessorColumns = false } = params;

    const live = liveRef?.current;
    const selectedRowCount = live?.selectedRowCount ?? params.selectedRowCount ?? 0;
    const isRunning = live?.isRunning ?? params.isRunning ?? false;
    const isPolling = live?.isPolling ?? params.isPolling ?? false;
    const creditCostEstimate = live?.creditCostEstimate ?? params.creditCostEstimate ?? 0;
    const onRunSelectedRows = live?.onRunSelectedRows ?? params.onRunSelectedRows;
    const onCancelJobs = live?.onCancelJobs ?? params.onCancelJobs;
    const brokenMappingColumnNames = live?.brokenMappingColumnNames ?? [];
    const hasBrokenMappings = brokenMappingColumnNames.length > 0;
    const hasSelectedRows = selectedRowCount > 0;
    const totalCredits = creditCostEstimate * selectedRowCount;
    const v3 = useV3();
    const billingOn = useBillingEnabled();
    const runTitle = serialRunTitle(selectedRowCount, totalCredits, v3);

    const handleRunClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (onRunSelectedRows && hasSelectedRows && !isRunning && !hasBrokenMappings) {
            onRunSelectedRows();
        }
    }, [onRunSelectedRows, hasSelectedRows, isRunning, hasBrokenMappings]);

    const handleCancelClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        onCancelJobs?.();
    }, [onCancelJobs]);

    return (
        <div className="relative flex h-full w-full items-center justify-center gap-1 px-1">
            {hasBrokenMappings && (
                <Tooltip>
                    <TooltipTrigger asChild>
                        <button
                            type="button"
                            aria-label="Broken input mapping"
                            onClick={(e) => e.stopPropagation()}
                            className="flex size-4 shrink-0 cursor-default items-center justify-center"
                        >
                            <AlertTriangle className="size-4 text-destructive" />
                        </button>
                    </TooltipTrigger>
                    <TooltipContent>
                        <div className="max-w-[260px]">
                            <p className="mb-1">Broken mapping in:</p>
                            <ul className="list-disc pl-4">
                                {brokenMappingColumnNames.map((name) => (
                                    <li key={name} className="wrap-break-word">
                                        {name}
                                    </li>
                                ))}
                            </ul>
                            <p className="mt-1">Fix to enable row execution.</p>
                        </div>
                    </TooltipContent>
                </Tooltip>
            )}

            {isPolling && !hasSelectedRows && (
                <Tooltip>
                    <TooltipTrigger asChild>
                        <Button
                            variant="destructive-outline"
                            onClick={handleCancelClick}
                            className="h-6 w-6"
                            size="icon"
                        >
                            <X className="h-4 w-4" />
                        </Button>
                    </TooltipTrigger>
                    <TooltipContent>
                        <p>Stop all table execution</p>
                    </TooltipContent>
                </Tooltip>
            )}

            {hasSelectedRows && hasProcessorColumns && (
                <div className="flex items-center gap-1">
                    {creditCostEstimate > 0 && billingOn && !v3 && (
                        <span className="flex items-center gap-0.5 rounded bg-success/10 px-1 py-0.5 text-xs font-semibold leading-none text-success">
                            <Coins className="h-3 w-3" />
                            {totalCredits}
                        </span>
                    )}
                    <button
                        type="button"
                        onClick={isPolling ? handleCancelClick : handleRunClick}
                        disabled={!hasSelectedRows || !hasProcessorColumns || hasBrokenMappings}
                        className={`flex size-6 items-center justify-center rounded transition-all duration-300 ${hasBrokenMappings
                            ? 'cursor-not-allowed text-muted-foreground'
                            : hasSelectedRows && hasProcessorColumns
                                ? 'cursor-pointer text-muted-foreground hover:text-primary'
                                : 'invisible'
                            }`}
                        title={
                            hasBrokenMappings
                                ? `Cannot run — broken mapping in: ${brokenMappingColumnNames.join(', ')}`
                                : isPolling
                                    ? 'Stop all table execution'
                                    : runTitle
                        }
                        aria-label={
                            hasBrokenMappings
                                ? `Cannot run — broken mapping in: ${brokenMappingColumnNames.join(', ')}`
                                : isPolling
                                    ? 'Stop all table execution'
                                    : runTitle
                        }
                    >
                        {isPolling ? (
                            <X className="h-4 w-4 text-destructive" />
                        ) : isRunning ? (
                            <Loader2 className="h-4 w-4 animate-spin" />
                        ) : (
                            <Play className="h-4 w-4" />
                        )}
                    </button>
                </div>
            )}
        </div>
    );
};
RowActionsHeader.displayName = 'RowActionsHeader';

interface RowActionsCellProps extends ICellRendererParams<TableRowData> {
    hasProcessorColumns: boolean;
    creditCostEstimate?: number;
    onRunRow: (rowId: string) => void;
    onOpenRow?: (rowId: string, rowIds: string[]) => void;
    /** Whether any column has a broken input mapping — disables row run */
    hasBrokenMappings?: boolean;
}

/**
 * Row-actions column cell with dedicated Run row, Open row, and Row history controls.
 */
export const RowActionsCell = memo((params: RowActionsCellProps) => {
    const v3 = useV3();
    const billingOn = useBillingEnabled();
    const routeParams = useParams<{ workbookId: string; tableId: string }>();
    const { api, node, hasProcessorColumns, creditCostEstimate = 0, onRunRow, onOpenRow, data, hasBrokenMappings = false } = params;
    const [activeTooltip, setActiveTooltip] = useState<'run' | 'open' | 'history' | null>(null);

    // Keep rapid keyboard focus changes from competing across separate tooltips.
    const changeTooltip = (action: NonNullable<typeof activeTooltip>, open: boolean) => {
        setActiveTooltip(current => open ? action : current === action ? null : current);
    };

    const isRowProcessing = data && Object.entries(data)
        .filter(([key]) => !SYSTEM_FIELDS.has(key))
        .some(([, cell]) =>
            typeof cell === 'object' && cell !== null && 'status' in cell && cell.status === 'processing'
        );

    const handleRunClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (!data?.id || isRowProcessing || hasBrokenMappings) {
            return;
        }
        onRunRow(data.id);
    }, [data?.id, hasBrokenMappings, isRowProcessing, onRunRow]);

    const handleOpenClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (!data?.id || !onOpenRow) {
            return;
        }
        const ids: string[] = [];
        api?.forEachNodeAfterFilterAndSort((rowNode) => {
            const id = rowNode.data?.id;
            if (typeof id === 'string' && id !== '') {
                ids.push(id);
            }
        });
        onOpenRow(data.id, ids.length > 0 ? ids : [data.id]);
    }, [api, data?.id, onOpenRow]);

    // The row history page exists only in the V3 design. Self-host has no grid context menu,
    // so this button is the way in there.
    // Hosted tutorial grids have no workbook or table route params, so there is no history page to open.
    const tableId = routeParams?.tableId;
    const canOpenHistory = v3 && Boolean(routeParams?.workbookId) && Boolean(tableId);
    const handleHistoryClick = useCallback((e: React.MouseEvent<HTMLButtonElement>) => {
        e.stopPropagation();
        if (canOpenHistory) openGridRowHistory(api, node, 'rowActions', tableId, e.currentTarget);
    }, [api, canOpenHistory, node, tableId]);

    const rowNumber = useDisplayedRowNumber(node);
    const row = rowNumber ? `row ${rowNumber}` : 'row';
    const runLabel = hasBrokenMappings
        ? `Cannot run ${row} — fix broken column mappings first`
        : isRowProcessing
            ? `${row.charAt(0).toUpperCase()}${row.slice(1)} is processing`
            : `Run ${row}${billingOn && creditCostEstimate > 0 ? ` · about ${creditCostEstimate} credits` : ''}`;
    const openLabel = `Open ${row}`;
    const historyLabel = `Row history for ${row}`;
    const buttonClass = 'flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground transition-colors enabled:cursor-pointer hover:enabled:text-primary focus-visible:text-primary focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed';

    return (
        <div className="flex h-full w-full items-center justify-center gap-0.5 px-0.5">
            {hasProcessorColumns && (
                <Tooltip open={activeTooltip === 'run'} onOpenChange={open => changeTooltip('run', open)}>
                    <TooltipTrigger asChild>
                        <button
                            type="button"
                            onClick={handleRunClick}
                            disabled={isRowProcessing || hasBrokenMappings}
                            className={buttonClass}
                            aria-label={runLabel}
                            title={isRowProcessing || hasBrokenMappings ? runLabel : undefined}
                        >
                            {isRowProcessing ? (
                                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                            ) : (
                                <Play className="h-3.5 w-3.5" />
                            )}
                        </button>
                    </TooltipTrigger>
                    <TooltipContent>{runLabel}</TooltipContent>
                </Tooltip>
            )}

            {v3 && Boolean(onOpenRow) && (
                <Tooltip open={activeTooltip === 'open'} onOpenChange={open => changeTooltip('open', open)}>
                    <TooltipTrigger asChild>
                        <button type="button" onClick={handleOpenClick} className={buttonClass} aria-label={openLabel}>
                            <PanelRightOpen className="h-3.5 w-3.5" />
                        </button>
                    </TooltipTrigger>
                    <TooltipContent>{openLabel}</TooltipContent>
                </Tooltip>
            )}

            {canOpenHistory && (
                <Tooltip open={activeTooltip === 'history'} onOpenChange={open => changeTooltip('history', open)}>
                    <TooltipTrigger asChild>
                        <button type="button" onClick={handleHistoryClick} className={buttonClass} aria-label={historyLabel}>
                            <History className="h-3.5 w-3.5" />
                        </button>
                    </TooltipTrigger>
                    <TooltipContent>{historyLabel}</TooltipContent>
                </Tooltip>
            )}
        </div>
    );
});
RowActionsCell.displayName = 'RowActionsCell';
