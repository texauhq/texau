import type React from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { CreateColumnRequest, TableColumn, WorkspaceTable } from "@/services/types";
import { columnDeletionOrder, reorderColumns, runConditionConflict } from "../toolbarLogic";
import { toast } from "@repo/design-system/lib/utils";
import * as Sentry from "@sentry/nextjs";

export function useTableColumnOperations(args: {
    isAuthReady: boolean;
    tableId: string | null;
    tableColumns: TableColumn[];
    tableDataRef: React.MutableRefObject<WorkspaceTable | null>;
    setTableData: React.Dispatch<React.SetStateAction<WorkspaceTable | null>>;
    updateColumnsVisibility: (tableId: string, body: any) => Promise<any>;
    updateColumn: (tableId: string, columnId: string, body: Partial<CreateColumnRequest>) => Promise<any>;
    deleteColumnApi: (tableId: string, columnId: string) => Promise<any>;
    deleteWaterfallGroup: (tableId: string, waterfallGroupId: string) => Promise<any>;
    loadTableMetadata: () => Promise<void>;
}) {
    const {
        isAuthReady,
        tableId,
        tableColumns,
        tableDataRef,
        setTableData,
        updateColumnsVisibility,
        updateColumn,
        deleteColumnApi,
        deleteWaterfallGroup,
        loadTableMetadata,
    } = args;

    const [togglingColumnId, setTogglingColumnId] = useState<string | null>(null);

    const [selectedColumnIds, setSelectedColumnIds] = useState<Set<string>>(() => new Set());
    const [columnContextMenu, setColumnContextMenu] = useState<{
        columnId: string;
        x: number;
        y: number;
        opener: HTMLElement | null;
    } | null>(null);

    const [isDeleteColumnsModalOpen, setIsDeleteColumnsModalOpen] = useState(false);
    const [isDeletingColumns, setIsDeletingColumns] = useState(false);
    const [isHidingColumns, setIsHidingColumns] = useState(false);

    useEffect(() => {
        setSelectedColumnIds(new Set());
        setIsDeleteColumnsModalOpen(false);
        setColumnContextMenu(null);
    }, [tableId]);

    const { visibleColumnsCount, totalColumnsCount, hasHiddenColumns } = useMemo(() => {
        // IMPORTANT: don't derive these from `tableDataRef.current` because refs don't
        // trigger re-renders when `.current` changes. Use state-driven columns so the
        // counts update when metadata loads or visibility toggles.
        const visible = tableColumns.filter(col => col.isVisible !== false).length;
        const total = tableColumns.length;
        return {
            visibleColumnsCount: visible,
            totalColumnsCount: total,
            hasHiddenColumns: visible < total,
        };
    }, [tableColumns]);

    const handleShowHiddenColumns = useCallback(async () => {
        if (!isAuthReady || !tableId) return;

        const columns = tableDataRef.current?.columns || [];
        const hiddenColumns = columns.filter(col => col.isVisible === false);
        if (hiddenColumns.length === 0) {
            toast.info('No hidden columns to show');
            return;
        }

        try {
            await updateColumnsVisibility(tableId, { isVisible: true, allColumns: true });
            setTableData(prev => {
                if (!prev) return prev;
                return { ...prev, columns: prev.columns.map(col => ({ ...col, isVisible: true })) };
            });
            toast.success('All columns shown');
        } catch (error) {
            Sentry.captureException(error);
            toast.error('Failed to show hidden columns');
        }
    }, [isAuthReady, tableId, tableDataRef, updateColumnsVisibility, setTableData]);

    const handleHideAllVisibleColumns = useCallback(async () => {
        if (!isAuthReady || !tableId) return;

        const columns = tableDataRef.current?.columns || [];
        const visibleColumns = columns.filter(col => col.isVisible !== false);
        if (visibleColumns.length === 0) {
            toast.info('No visible columns to hide');
            return;
        }

        try {
            await updateColumnsVisibility(tableId, { isVisible: false, allColumns: true });
            setTableData(prev => {
                if (!prev) return prev;
                return { ...prev, columns: prev.columns.map(col => ({ ...col, isVisible: false })) };
            });
            toast.success('All columns hidden');
        } catch (error) {
            Sentry.captureException(error);
            toast.error('Failed to hide columns');
        }
    }, [isAuthReady, tableId, tableDataRef, updateColumnsVisibility, setTableData]);

    const reorderInFlightRef = useRef(false);
    const handleReorderColumns = useCallback(
        async (activeId: string, overId: string) => {
            if (!isAuthReady || !tableId || reorderInFlightRef.current) return;

            const previous = tableDataRef.current?.columns ?? [];
            const changes = reorderColumns(previous, activeId, overId);
            if (changes.length === 0) return;

            const conflict = runConditionConflict(previous, changes);
            if (conflict) {
                toast.error(`Can't move this column: a run condition depends on "${conflict}" coming first`);
                return;
            }

            reorderInFlightRef.current = true;
            const sortByOrder = (cols: TableColumn[]) => [...cols].sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));
            const next = new Map(changes.map(c => [c.id, c.columnOrder]));
            const old = new Map(previous.map(c => [c.id, c.columnOrder]));
            setTableData(prev => (prev ? { ...prev, columns: sortByOrder(prev.columns.map(col => (next.has(col.id) ? { ...col, columnOrder: next.get(col.id) } : col))) } : prev));

            try {
                // One request per moved column, add a bulk reorder endpoint if large drags feel slow
                await Promise.all(
                    changes.map(c => updateColumn(tableId, c.id, { columnOrder: c.columnOrder } as Partial<CreateColumnRequest>)),
                );
            } catch (error) {
                Sentry.captureException(error);
                // Restore only columnOrder so concurrent changes (e.g. visibility) survive, then let the server's order win.
                setTableData(prev => (prev ? { ...prev, columns: sortByOrder(prev.columns.map(col => (next.has(col.id) ? { ...col, columnOrder: old.get(col.id) } : col))) } : prev));
                toast.error('Failed to reorder columns');
                await loadTableMetadata();
            } finally {
                reorderInFlightRef.current = false;
            }
        },
        [isAuthReady, tableId, tableDataRef, updateColumn, setTableData, loadTableMetadata],
    );

    const handleToggleSingleColumn = useCallback(
        async (column: TableColumn) => {
            if (!isAuthReady || !tableId) return;

            const newVisible = column.isVisible === false;
            setTogglingColumnId(column.id);
            try {
                await updateColumn(tableId, column.id, { isVisible: newVisible } as Partial<CreateColumnRequest>);
                setTableData(prev => {
                    if (!prev) return prev;
                    return {
                        ...prev,
                        columns: prev.columns.map(col => (col.id === column.id ? { ...col, isVisible: newVisible } : col)),
                    };
                });
            } catch (error) {
                Sentry.captureException(error);
                toast.error(newVisible ? 'Failed to show column' : 'Failed to hide column');
            } finally {
                setTogglingColumnId(null);
            }
        },
        [isAuthReady, tableId, updateColumn, setTableData]
    );

    const handleColumnSelect = useCallback((columnId: string, isMulti: boolean) => {
        setSelectedColumnIds(prev => {
            const next = new Set(prev);
            if (isMulti) {
                if (next.has(columnId)) next.delete(columnId);
                else next.add(columnId);
            } else {
                next.clear();
                next.add(columnId);
            }
            return next;
        });
        setColumnContextMenu(null);
    }, []);

    const handleClearSelectedColumns = useCallback(() => {
        setSelectedColumnIds(new Set());
        setColumnContextMenu(null);
    }, []);

    const handleColumnContextMenu = useCallback((columnId: string, clientX: number, clientY: number) => {
        setSelectedColumnIds(prev => {
            const next = new Set(prev);
            if (!next.has(columnId)) {
                next.clear();
                next.add(columnId);
            }
            return next;
        });
        setColumnContextMenu({
            columnId,
            x: clientX,
            y: clientY,
            opener: document.activeElement instanceof HTMLElement ? document.activeElement : null,
        });
    }, []);

    const handleRequestDeleteSelectedColumns = useCallback(() => {
        if (selectedColumnIds.size === 0) return;
        setIsDeleteColumnsModalOpen(true);
        setColumnContextMenu(null);
    }, [selectedColumnIds.size]);

    const handleHideSelectedColumns = useCallback(async () => {
        if (!isAuthReady || !tableId) return;

        const columns = tableDataRef.current?.columns || [];
        const selectedIds = Array.from(selectedColumnIds);
        const targetColumns = columns.filter(col => selectedIds.includes(col.id) && col.isVisible !== false);
        if (targetColumns.length === 0) {
            toast.info('No visible selected columns to hide');
            return;
        }

        setIsHidingColumns(true);
        const successfullyUpdatedColumnIds: string[] = [];
        let failCount = 0;

        try {
            for (let i = 0; i < targetColumns.length; i++) {
                const column = targetColumns[i];
                try {
                    if (i > 0) {
                        // eslint-disable-next-line no-await-in-loop
                        await new Promise(resolve => setTimeout(resolve, 300));
                    }
                    // eslint-disable-next-line no-await-in-loop
                    await updateColumn(tableId, column.id, { isVisible: false } as Partial<CreateColumnRequest>);
                    successfullyUpdatedColumnIds.push(column.id);
                } catch {
                    failCount++;
                }
            }

            if (successfullyUpdatedColumnIds.length > 0) {
                setTableData(prev => {
                    if (!prev) return prev;
                    return {
                        ...prev,
                        columns: prev.columns.map(col =>
                            successfullyUpdatedColumnIds.includes(col.id) ? { ...col, isVisible: false } : col
                        ),
                    };
                });
                const successCount = successfullyUpdatedColumnIds.length;
                toast.success(`${successCount} column${successCount > 1 ? 's' : ''} hidden successfully`);
            }

            if (failCount > 0) {
                toast.warning(`${failCount} column${failCount > 1 ? 's' : ''} failed to hide.`);
            }
        } finally {
            setIsHidingColumns(false);
            setSelectedColumnIds(new Set());
            setColumnContextMenu(null);
        }
    }, [isAuthReady, tableId, tableDataRef, selectedColumnIds, updateColumn, setTableData]);

    const handleConfirmDeleteSelectedColumns = useCallback(async () => {
        if (!isAuthReady || !tableId) return;

        const columns = tableDataRef.current?.columns || [];
        const targetColumns = columns.filter(col => selectedColumnIds.has(col.id));
        if (targetColumns.length === 0) {
            setIsDeleteColumnsModalOpen(false);
            return;
        }

        setIsDeletingColumns(true);
        let successCount = 0;
        let failCount = 0;

        try {
            const deletedGroups = new Set<string>();
            for (const column of columnDeletionOrder(targetColumns, tableId)) {
                try {
                    const isWaterfallColumn = Boolean(column.waterfallGroupId || column.waterfallGroup?.id);
                    if (isWaterfallColumn) {
                        const waterfallGroupId = column.waterfallGroupId || column.waterfallGroup?.id;
                        if (!waterfallGroupId) {
                            failCount++;
                            continue;
                        }
                        if (deletedGroups.has(waterfallGroupId)) continue;
                        // eslint-disable-next-line no-await-in-loop
                        await deleteWaterfallGroup(tableId, waterfallGroupId);
                        deletedGroups.add(waterfallGroupId);
                    } else {
                        // eslint-disable-next-line no-await-in-loop
                        await deleteColumnApi(tableId, column.id);
                    }
                    successCount++;
                } catch {
                    failCount++;
                }
            }

            if (successCount > 0) {
                await loadTableMetadata();
                toast.success(successCount === 1 ? 'Column deleted successfully' : `${successCount} columns deleted successfully`);
            }

            if (failCount > 0) {
                toast.error(
                    failCount === 1
                        ? 'Failed to delete 1 column. It may have dependencies.'
                        : `Failed to delete ${failCount} columns. They may have dependencies.`
                );
            }
        } finally {
            setIsDeletingColumns(false);
            setIsDeleteColumnsModalOpen(false);
            setSelectedColumnIds(new Set());
            setColumnContextMenu(null);
        }
    }, [isAuthReady, tableId, tableDataRef, selectedColumnIds, deleteWaterfallGroup, deleteColumnApi, loadTableMetadata]);

    return {
        togglingColumnId,
        visibleColumnsCount,
        totalColumnsCount,
        hasHiddenColumns,

        // selection/context menu
        selectedColumnIds,
        setSelectedColumnIds,
        columnContextMenu,
        setColumnContextMenu,
        handleColumnSelect,
        handleColumnContextMenu,
        handleClearSelectedColumns,

        // operations
        handleToggleSingleColumn,
        handleShowHiddenColumns,
        handleHideAllVisibleColumns,
        handleReorderColumns,
        isHidingColumns,

        // delete flow
        isDeleteColumnsModalOpen,
        setIsDeleteColumnsModalOpen,
        isDeletingColumns,
        handleRequestDeleteSelectedColumns,
        handleConfirmDeleteSelectedColumns,
        handleHideSelectedColumns,
    };
}

