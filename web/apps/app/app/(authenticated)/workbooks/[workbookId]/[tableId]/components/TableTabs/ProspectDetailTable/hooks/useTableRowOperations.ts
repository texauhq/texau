import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { GridApi, IRowNode } from "ag-grid-community";
import * as Sentry from "@sentry/nextjs";
import { toast } from "@repo/design-system/lib/utils";
import type { ApiFilter, RowSelection, TableRowData } from "@/services/types";

/** Backend rejects a selection with more excluded ids than this. */
export const EXCLUDED_ROW_LIMIT = 5000;

export const EXCLUSION_LIMIT_MESSAGE =
    "Deselect at most 5,000 rows. Clear the selection and use a filter for the rest.";

export function blockOversizedSelection(selection: RowSelection | null): boolean {
    if (selection?.mode === "all" && selection.excludedRowIds.length > EXCLUDED_ROW_LIMIT) {
        toast.error(EXCLUSION_LIMIT_MESSAGE);
        return true;
    }
    return false;
}

export function tableRunSelection(filter: ApiFilter | undefined, search: string): RowSelection | null {
    if (!filter && !search) return null;
    return { mode: "all", excludedRowIds: [], filter, search: search || undefined };
}

export type RunRequestFields = { selection: RowSelection } | { rowIds: string[] };

/**
 * Mutable selection state shared with RowSelectCell / RowSelectHeader via a stable ref.
 *
 * Why mutable instead of React state?
 * When the user clicks a row checkbox we call api.refreshCells({ rowNodes: [node] })
 * immediately so the visual update is synchronous (< 1 frame).  React state updates
 * are batched and only available after the next commit, which would cause a visible
 * flash.  We still call setSelectionVersion() after every mutation so that React
 * re-renders derived values (selectedRowCount, selectedRowIds, header display).
 */
export interface SelectionState {
    selectAllActive: boolean;
    /** IDs explicitly deselected after "select all" was activated */
    deselectedRowIds: Set<string>;
    /** IDs individually selected while selectAll is NOT active */
    manuallySelectedIds: Set<string>;
    /** Pagination total — kept current every render; used for count display */
    totalRows: number;
    /** Called by RowSelectCell when its checkbox is clicked */
    onRowClick: (rowId: string, node: IRowNode, api: GridApi) => void;
    /** Called by RowSelectHeader when the header checkbox is clicked */
    onToggleSelectAll: (api: GridApi, allChecked?: boolean) => void;
}

export function isVirtuallySelected(state: SelectionState, rowId: string): boolean {
    return state.selectAllActive
        ? !state.deselectedRowIds.has(rowId)
        : state.manuallySelectedIds.has(rowId);
}

export function useTableRowOperations(args: {
    data: TableRowData[];
    /** Pagination total (not just loaded rows) */
    totalRows: number;
    tableId: string | null;
    isAuthReady: boolean;
    workspaceId: string | null;
    deleteRows: (tableId: string, body: { selection: RowSelection }) => Promise<unknown>;
    /** Current filter in the same shape as `GET /tables/:tableId/data`. */
    filter: ApiFilter | undefined;
    searchValue: string;
    /** After a successful delete: clear is done here, then reload page 1. */
    refreshFromPageOne: () => Promise<void> | void;
}) {
    const {
        data,
        totalRows,
        tableId,
        isAuthReady,
        workspaceId,
        deleteRows,
        filter,
        searchValue,
        refreshFromPageOne,
    } = args;

    /**
     * Incremented on every selection mutation so React re-renders derived
     * values (selectedRowCount, selectedRowIds, header badge, etc.)
     */
    const [selectionVersion, setSelectionVersion] = useState(0);

    /**
     * Incremented ONLY for batch operations (select-all toggle, deselect-all).
     * The parent uses this to call api.refreshCells on all serial cells efficiently —
     * individual row clicks are already refreshed synchronously via api.refreshCells
     * scoped to that single row node, so they don't need the full-column pass.
     */
    const [fullRefreshVersion, setFullRefreshVersion] = useState(0);

    const [isDeleteRowsModalOpen, setIsDeleteRowsModalOpen] = useState(false);
    const [isDeletingRows, setIsDeletingRows] = useState(false);
    const deletePending = useRef(false);

    /** Mutable selection state — mutated synchronously for zero-lag cell refresh */
    const selectionStateRef = useRef<SelectionState>({
        selectAllActive: false,
        deselectedRowIds: new Set(),
        manuallySelectedIds: new Set(),
        totalRows: 0,
        onRowClick: () => {},
        onToggleSelectAll: () => {},
    });

    // Keep totalRows current every render (O(1), no re-render needed)
    selectionStateRef.current.totalRows = totalRows;

    // -------------------------------------------------------------------------
    // Core selection handlers
    // -------------------------------------------------------------------------

    const handleRowClick = useCallback((rowId: string, node: IRowNode, api: GridApi) => {
        // Guard against transient/invalid rows: an empty key would affect all rows.
        if (!rowId) return;
        const state = selectionStateRef.current;
        if (state.selectAllActive) {
            if (state.deselectedRowIds.has(rowId)) {
                state.deselectedRowIds.delete(rowId); // re-select
            } else {
                state.deselectedRowIds.add(rowId); // deselect
                // If every row is now explicitly deselected, turn off select-all.
                // Guard against totalRows === 0 (e.g. transient reset during data
                // refresh) which would satisfy the condition spuriously (0 >= 0).
                // Also guard against stale totalRows values by never allowing the
                // threshold to drop below currently loaded row count.
                const effectiveTotalRows = Math.max(state.totalRows, data.length);
                if (effectiveTotalRows > 0 && state.deselectedRowIds.size >= effectiveTotalRows) {
                    state.selectAllActive = false;
                    state.deselectedRowIds = new Set();
                }
            }
        } else {
            if (state.manuallySelectedIds.has(rowId)) {
                state.manuallySelectedIds.delete(rowId);
            } else {
                state.manuallySelectedIds.add(rowId);
            }
        }
        // Refresh this row's selection styling and checkbox without redrawing the row.
        api.refreshCells({ rowNodes: [node] });
        api.refreshCells({ rowNodes: [node], columns: ['rowNumber', 'rowSelect', 'rowActions'], force: true });
        api.refreshHeader();
        setSelectionVersion(v => v + 1);
    }, [data.length]);

    const handleToggleSelectAll = useCallback((api: GridApi, allChecked?: boolean) => {
        const state = selectionStateRef.current;

        if (state.selectAllActive || allChecked) {
            // All (or partial with some deselected) → deselect everything
            state.selectAllActive = false;
            state.deselectedRowIds = new Set();
            state.manuallySelectedIds = new Set();
        } else {
            // None / partial → select all (including rows not yet loaded)
            state.selectAllActive = true;
            state.deselectedRowIds = new Set();
            state.manuallySelectedIds = new Set();
        }
        // Apply the new selection styling and checked state immediately.
        api.refreshCells();
        api.refreshCells({ columns: ['rowNumber', 'rowSelect', 'rowActions'], force: true });
        api.refreshHeader();
        setSelectionVersion(v => v + 1);
        setFullRefreshVersion(v => v + 1);
    }, []);

    // Keep callbacks current in the ref so cells always call the latest version
    selectionStateRef.current.onRowClick = handleRowClick;
    selectionStateRef.current.onToggleSelectAll = handleToggleSelectAll;

    const handleDeselectRows = useCallback(() => {
        const state = selectionStateRef.current;
        state.selectAllActive = false;
        state.deselectedRowIds = new Set();
        state.manuallySelectedIds = new Set();
        setSelectionVersion(v => v + 1);
        // Signal the parent to call api.refreshCells for all serial cells
        setFullRefreshVersion(v => v + 1);
    }, []);

    const scope = JSON.stringify([filter, searchValue]);
    const previousScope = useRef({ tableId, scope });
    useLayoutEffect(() => {
        const previous = previousScope.current;
        previousScope.current = { tableId, scope };
        if (previous.tableId !== tableId) {
            handleDeselectRows();
            setIsDeleteRowsModalOpen(false);
        } else if (previous.scope !== scope && selectionStateRef.current.selectAllActive) {
            handleDeselectRows();
            setIsDeleteRowsModalOpen(false);
            toast.info('Selection cleared because the current results changed.');
        }
    }, [handleDeselectRows, scope, tableId]);

    const forgetDeletedRows = useCallback((deletedTableId: string, rowIds: string[]) => {
        if (deletedTableId !== tableId) return;
        const { deselectedRowIds, manuallySelectedIds } = selectionStateRef.current;
        let changed = false;
        for (const id of rowIds) {
            if (deselectedRowIds.delete(id)) changed = true;
            if (manuallySelectedIds.delete(id)) changed = true;
        }
        if (!changed) return;
        setSelectionVersion(v => v + 1);
        setFullRefreshVersion(v => v + 1);
    }, [tableId]);

    // -------------------------------------------------------------------------
    // Derived values — recomputed when selectionVersion or data changes
    // -------------------------------------------------------------------------

    // Read current mutable state for immediate render
    const { selectAllActive, deselectedRowIds, manuallySelectedIds } = selectionStateRef.current;

    /** Checked ids among loaded rows. Run and delete use getSelection(), which also keeps ids that are not loaded. */
    const selectedRowIds = useMemo(() => {
        const state = selectionStateRef.current;
        if (state.selectAllActive) {
            return data.filter(r => !state.deselectedRowIds.has(r.id)).map(r => r.id);
        }
        return data.filter(r => state.manuallySelectedIds.has(r.id)).map(r => r.id);
    // selectionVersion is the intentional trigger — linter doesn't know about mutable refs
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [data, selectionVersion]);

    /**
     * Effective selected count across all pages.
     * Select-all counts every matching row, including rows that are not loaded.
     */
    const selectedRowCount = selectAllActive
        ? Math.max(0, totalRows - deselectedRowIds.size)
        : manuallySelectedIds.size;

    const getSelection = useCallback((): RowSelection | null => {
        const state = selectionStateRef.current;
        if (state.selectAllActive) {
            return {
                mode: "all" as const,
                excludedRowIds: Array.from(state.deselectedRowIds),
                ...(filter ? { filter } : {}),
                ...(searchValue ? { search: searchValue } : {}),
            };
        }
        if (state.manuallySelectedIds.size === 0) {
            return null;
        }
        return { mode: "ids", rowIds: Array.from(state.manuallySelectedIds) };
    }, [filter, searchValue, selectionVersion]);

    const runRequestFields = useCallback((): RunRequestFields | null => {
        const selection = getSelection();
        if (blockOversizedSelection(selection)) {
            return null;
        }
        if (!selection) {
            return null;
        }
        if (selection.mode === "all") {
            return { selection };
        }
        return { rowIds: selection.rowIds };
    }, [getSelection]);

    // -------------------------------------------------------------------------
    // Delete flow
    // -------------------------------------------------------------------------

    const handleDeleteSelectedRows = useCallback(() => {
        const state = selectionStateRef.current;
        if (!state.selectAllActive && state.manuallySelectedIds.size === 0) return;
        setIsDeleteRowsModalOpen(true);
    }, []);

    const handleConfirmDeleteRows = useCallback(async () => {
        const selection = getSelection();
        if (blockOversizedSelection(selection)) return;
        if (!selection || !tableId) return;
        if (!isAuthReady || !workspaceId || deletePending.current || selectedRowCount === 0) return;

        deletePending.current = true;
        setIsDeletingRows(true);
        try {
            await deleteRows(tableId, { selection });
            const state = selectionStateRef.current;
            state.selectAllActive = false;
            state.deselectedRowIds = new Set();
            state.manuallySelectedIds = new Set();
            setSelectionVersion(v => v + 1);
            setFullRefreshVersion(v => v + 1);
            setIsDeleteRowsModalOpen(false);
            await refreshFromPageOne();
        } catch (error) {
            Sentry.captureException(error);
        } finally {
            deletePending.current = false;
            setIsDeletingRows(false);
        }
    }, [tableId, isAuthReady, workspaceId, deleteRows, getSelection, refreshFromPageOne, selectedRowCount]);

    return {
        selectionStateRef,
        selectedRowIds,
        selectedRowCount,
        selectAllActive,
        getSelection,
        runRequestFields,
        /** Incremented only on batch ops; parent uses this to refresh all serial cells */
        fullRefreshVersion,
        forgetDeletedRows,
        handleDeselectRows,
        handleDeleteSelectedRows,
        isDeleteRowsModalOpen,
        setIsDeleteRowsModalOpen,
        isDeletingRows,
        handleConfirmDeleteRows,
    };
}
