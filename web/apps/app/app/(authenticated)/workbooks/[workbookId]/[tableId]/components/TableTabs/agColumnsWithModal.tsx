/**
 * AG Grid Column Definitions with Modals
 * 
 * Refactored to use extracted components and hooks.
 * This component now focuses on:
 * - Orchestrating column definitions via useAgColumnDefs hook
 * - Managing modal/panel state
 * - Handling column operations (create, delete, type change)
 * 
 * The render-props pattern has been removed in favor of direct composition.
 */

import type { SelectionState } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/ProspectDetailTable/hooks/useTableRowOperations';
import type { BulkCellEdit, CellData, TableColumn, TableRowData } from '@/services/types';
import type { ReactNode, RefObject } from 'react';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useUser } from '@/store/hooks/useUser';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { useCreditsContext } from '@/app/(authenticated)/providers/CreditsProvider';
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from "@repo/design-system/components/ui/alert-dialog";
import { toast } from "@repo/design-system/components/ui/sonner";
import { TexAuLogo } from "@repo/design-system/components/ui/TexAuLogo";
import type { GridApi, GridReadyEvent } from 'ag-grid-community';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { AGDataTable } from './AGDataTable';
import { pickPreviewRow } from './ProspectDetailTable/components/ActionsPanel/SlackFieldsInput';
import { EditColumnModal } from './MenuModalBody/EditColumnModal';
import { FormulaGenerator } from './MenuModalBody/FormulaGenerator';
import { JSONResponseModal } from './MenuModalBody/JSONResponseModal';
import { MergeColumnsModal } from './MenuModalBody/MergeColumnsModal';
import { MessageGenerator } from './MenuModalBody/MessageGenerator/MessageGenerator';
import Waterfall from './MenuModalBody/Waterfall';
import { AddRowControls } from './ProspectDetailTable/components/AddRowControls';
import { hasBrokenInputMapping, SCROLL_TO_COLUMN_PREFIX, useAgColumnDefs, type WorkflowSettingsAction } from './hooks/useAgColumnDefs';
import { useColumnMutations } from './hooks/useColumnMutations';
import { useColumnRunner } from './hooks/useColumnRunner';
import { useV3 } from '@/providers/V3Provider';
import { useRole } from '@/hooks/useRole';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { isFreeFormulaRun, isPureDerivedColumn } from '@/lib/runPlan';
import type { RunScope } from './ProspectDetailTable/components/v3/RunPopover';
import { cellView, lowerEmail, isEmailType, primaryValue, providerLabels, texauService } from '@/lib/cells';
import { ColumnDependencyDialog } from './components/dialogs/ColumnDependencyDialog';
import { DeleteColumnDialog } from './components/dialogs/DeleteColumnDialog';
import { HideColumnDialog } from './components/dialogs/HideColumnDialog';
import { WaterfallDependencyDialog } from './components/dialogs/WaterfallDependencyDialog';

export interface AgColumnsWithModalProps {
    /** Filled with the live AG Grid API instance once ready, cleared on unmount. */
    gridApiRef?: React.MutableRefObject<GridApi<TableRowData> | null>;
    /** Filled with a function that fits column widths to content (v3 only). */
    fitColumnsRef?: React.MutableRefObject<(() => void) | null>;
    /** Filled with runner.runColumn so header context menus can run/rerun columns directly. */
    runColumnRef?: React.MutableRefObject<((mode: 'first-10' | 'all', columnId: string, options?: { onlyEmpty?: boolean }) => Promise<boolean | void> | void) | null>;
    columns: TableColumn[];
    tableId: string;
    data: TableRowData[];
    /** Total table row count from metadata (not paginated loaded rows) */
    tableRowCount?: number;
    /** Unfiltered total, the denominator for column fill bars */
    fillRowCount?: number;
    hasProcessorColumns: boolean;
    /** When set, AG Grid will horizontally scroll to this column */
    scrollToColumnId?: string | null;
    /** Called when a column menu link (parent / used in) picks a column to scroll to */
    onScrollToColumn?: (columnId: string) => void;
    /** Grid row height in px (30 / 34 / 44) */
    rowHeightPx?: number;
    /** Column IDs currently being polled (for header loading state) */
    pollingColumnIds?: string[];
    onCellUpdate?: (rowId: string, columnId: string, value: string | number | boolean | null) => Promise<void>;
    onToggleManualOverride?: (rowId: string, columnId: string, locked: boolean) => Promise<void> | void;
    onBulkCellUpdate?: (edits: BulkCellEdit[]) => Promise<void>;
    onTabularPaste?: (startRowIndex: number, startColId: string, matrix: string[][]) => Promise<void>;
    onRowUpdate?: (updatedRow: TableRowData) => void;
    onColumnsChange?: (columns: TableColumn[]) => void;
    onColumnsRefetch?: () => void;
    onPollTableRows?: (pollInterval: number, targetType: string, targetIds: string[], jobId?: string | string[]) => void;
    onInvalidateRunCache?: () => void;
    onRowSelectionChange?: (rowIds: string[]) => void;
    onScroll?: (scrollTop: number, scrollHeight: number, clientHeight: number) => Promise<void>;
    /** Quick filter text for global search across all columns */
    quickFilterText?: string;
    /** Callback to open Add Enrichment modal */
    onOpenAddEnrichment?: (dataSemanticType?: string, columnOrder?: number) => void;
    /** Callback to open the ActionsPanel's "Edit Column" deep-link view for an existing column */
    onOpenEditColumn?: (column: TableColumn) => void;
    onTraceInWorkflow?: (columnId: string) => void;
    workflowSettingsRef?: RefObject<((columnId: string, action: WorkflowSettingsAction) => void) | null>;
    /** Callback to open the ActionsPanel's "Edit Webhook" deep-link view for this webhook config id */
    onOpenEditWebhook?: (webhookConfigId: string) => void;
    /** Callback to open the ActionsPanel's "Edit HTTP Column" deep-link view for an existing column */
    onOpenEditHttpColumn?: (column: TableColumn) => void;
    /** Callback to open the ActionsPanel's "AI Column" creation deep-link view */
    onOpenAiColumn?: (sampleRowData?: Record<string, unknown>, sampleRowId?: string) => void;
    /** Callback to open the ActionsPanel's "HTTP Column" creation deep-link view at a position */
    onOpenHttpColumnCreate?: (columnOrder: number) => void;
    /** Callback to open the ActionsPanel's "Create Formula" deep-link view at a position */
    onOpenCreateFormula?: (referenceColumnId: string | null | undefined, columnOrder: number) => void;
    /** Number of currently selected rows */
    selectedRowCount?: number;
    /** Whether rows are currently running */
    isRunning?: boolean;
    /** Whether row/column/cell polling is currently active */
    isPolling?: boolean;
    /** Credit cost estimate per row */
    creditCostEstimate?: number | string;
    /** Callback to run all selected rows (toolbar "Run" button) */
    onRunSelectedRows?: () => void;
    /** Callback to cancel all table jobs */
    onCancelJobs?: () => void;
    /** Callback to run specific rows by ID (context menu from highlighted cells) */
    onRunRows?: (rowIds: string[]) => void;
    /** Whether the current user can edit cells (false for Viewer role) */
    canEditCells?: boolean;
    /** Callback when column is sorted */
    onSort?: (columnId: string, order: 'asc' | 'desc') => void;
    /** Current sort column ID */
    sortBy?: string;
    /** Current sort order */
    sortOrder?: 'asc' | 'desc';
    /** Column IDs currently selected via header multi-select */
    selectedColumnIds?: Set<string>;
    /** Callback when a column header is Cmd/Ctrl+clicked */
    onColumnSelect?: (columnId: string, isMulti: boolean) => void;
    /** Callback when a column header is right-clicked */
    onColumnContextMenu?: (columnId: string, clientX: number, clientY: number) => void;
    /** Callback to clear header-based column selection when user interacts with cells */
    onClearSelectedColumns?: () => void;
    /**
     * Virtual selection state ref — passed through to useAgColumnDefs for RowSelectCell/RowSelectHeader.
     * Always initialized via useRef({...}) in useTableRowOperations, so .current is never null.
     * React 19: RefObject<T> is the unified non-nullable ref type; MutableRefObject is deprecated.
     */
    selectionStateRef?: RefObject<SelectionState>;
    /** Incremented on batch select/deselect ops; triggers full serial-column cell refresh */
    fullRefreshVersion?: number;
    /** Whether an add-row request is in flight */
    isAddRowLoading?: boolean;
    /** Callback to add rows (footer "+ Add" button) */
    onAddRowClick?: (count: number, sourceRowId?: string) => void;
    /** Opens the CSV import flow from the add-rows strip. */
    onImportCsv?: () => void;
    /** Fetches the next batch of leads for a lead-search datasource column. */
    onLoadMoreLeads?: () => void;
    /** Whether a "Load more leads" request/run is currently in progress. */
    isLoadingMoreLeads?: boolean;
    /** Whether the datasource column is already at the maximum lead limit (1000). */
    isLoadMoreLeadsAtMax?: boolean;
    /** Shown over the grid body (header stays visible) when there are no rows. */
    emptyState?: ReactNode;
    /** Whether more rows are currently being fetched for pagination */
    isLoadingMore?: boolean;
    /** Flag-on column menu opens the run popover with this column ticked. */
    onOpenRunPopover?: (columnId: string, initialScope?: RunScope) => void;
    /** Flag-on serial control opens the row sheet. */
    onOpenRow?: (rowId: string, rowIds: string[]) => void;
}

export const AgColumnsWithModal = ({
    gridApiRef,
    fitColumnsRef,
    runColumnRef,
    columns: apiColumns,
    tableId,
    data,
    tableRowCount,
    fillRowCount,
    hasProcessorColumns,
    scrollToColumnId = null,
    onScrollToColumn,
    rowHeightPx,
    pollingColumnIds,
    onCellUpdate,
    onToggleManualOverride,
    onBulkCellUpdate,
    onTabularPaste,
    onColumnsChange: _onColumnsChange,
    onColumnsRefetch,
    onPollTableRows,
    onInvalidateRunCache,
    onRowSelectionChange,
    onScroll,
    quickFilterText,
    onOpenAddEnrichment,
    onOpenEditColumn,
    onTraceInWorkflow,
    workflowSettingsRef,
    onOpenEditWebhook,
    onOpenEditHttpColumn,
    onOpenAiColumn,
    onOpenHttpColumnCreate,
    onOpenCreateFormula,
    selectedRowCount,
    isRunning,
    isPolling,
    creditCostEstimate,
    onRunSelectedRows,
    onCancelJobs,
    onRunRows,
    canEditCells = true,
    onSort,
    sortBy,
    sortOrder,
    selectedColumnIds,
    onColumnSelect,
    onColumnContextMenu,
    onClearSelectedColumns,
    selectionStateRef,
    fullRefreshVersion,
    isAddRowLoading = false,
    onAddRowClick,
    onImportCsv,
    onLoadMoreLeads,
    isLoadingMoreLeads = false,
    isLoadMoreLeadsAtMax = false,
    emptyState,
    isLoadingMore = false,
    onOpenRunPopover,
    onOpenRow,
}: AgColumnsWithModalProps) => {
    const v3 = useV3();
    const { createColumn, deleteColumn: deleteColumnApi, deleteWaterfallGroup, updateColumn, isAuthReady, runTable } = useWorkspaceTablesApi();
    const { user } = useUser();
    const activeWorkspace = useActiveWorkspace();
    const { credits } = useCreditsContext();

    // Modal state
    const [isFormulaModalOpen, setIsFormulaModalOpen] = useState(false);
    const [isMessageModalOpen, setIsMessageModalOpen] = useState(false);
    const [isMergeColumnsModalOpen, setIsMergeColumnsModalOpen] = useState(false);
    const [isWaterfallModalOpen, setIsWaterfallModalOpen] = useState(false);
    const [waterfallContext, setWaterfallContext] = useState<{ dataSemanticType?: string } | null>(null);
    const [isEditColumnModalOpen, setIsEditColumnModalOpen] = useState(false);
    const [columnToEdit, setColumnToEdit] = useState<TableColumn | null>(null);
    const [isJsonResponseModalOpen, setIsJsonResponseModalOpen] = useState(false);
    const [jsonResponseData, setJsonResponseData] = useState<object | null>(null);
    const [jsonModalContext, setJsonModalContext] = useState<{ rowId: string; columnId: string } | null>(null);

    const mutations = useColumnMutations({
        tableId,
        apiColumns,
        isAuthReady,
        createColumn,
        deleteColumnApi,
        deleteWaterfallGroup,
        updateColumn,
        onColumnsRefetch,
        _onColumnsChange,
    });

    const runner = useColumnRunner({
        tableId,
        apiColumns,
        data,
        tableRowCount,
        credits,
        user,
        activeWorkspace,
        isAuthReady,
        runTable,
        onPollTableRows,
        onInvalidateRunCache,
        creditCostEstimate,
    });

    const calculateColumnOrder = mutations.calculateColumnOrder;

    // Handle panel open
    const handlePanelOpen = useCallback((columnId: string | null, type: string, data?: unknown) => {
        const column = columnId ? apiColumns.find(col => col.id === columnId) : null;

        // Extract parentAction from data if it exists
        const parentAction = (data as { parentAction?: string })?.parentAction;

        if (type === 'enrichWithWaterfall') {
            setWaterfallContext({ dataSemanticType: column?.dataSemanticType });
            setIsWaterfallModalOpen(true);
            return;
        }

        if (type === 'formulaGenerator') {
            setIsFormulaModalOpen(true);
            return;
        }

        if (type === 'messageGenerator') {
            setIsMessageModalOpen(true);
            return;
        }

        if (type === 'mergeColumns') {
            setIsMergeColumnsModalOpen(true);
            return;
        }

        if (type === 'deleteColumn') {
            if (column) {
                mutations.deleteDialog.openForColumn(column);
            }
            return;
        }

        if (type === 'hideColumn') {
            if (column) {
                mutations.hideDialog.openForColumn(column);
            }
            return;
        }

        if (type === 'editWebhook') {
            if (column?.webhookConfigId) {
                if (!activeWorkspace?.id) {
                    toast.error('Workspace context is not ready yet. Please wait a moment and try again.');
                    return;
                }
                onOpenEditWebhook?.(column.webhookConfigId);
            }
            return;
        }

        if (type === 'httpColumn') {
            const columnOrder = calculateColumnOrder(columnId, parentAction);
            onOpenHttpColumnCreate?.(columnOrder);
            return;
        }

        if (type === 'editHttpColumn') {
            if (column) {
                onOpenEditHttpColumn?.(column);
            }
            return;
        }

        if (type === 'addEnrichment') {
            if (onOpenAddEnrichment) {
                // WE ARE INCREMENTING THE COLUMN ORDER BY 1 BECAUSE WE WANT THE NEW CHILD COLUMNS TO BE INSERTED BEFORE THE PARENT COLUMN, WE ILL DECREMENT IT LATER WHEN WE CREATE THE MAIN COLUMN. SINCE BACKEND ALWAYS ADDS THE PREVIOUS COLUMN TO THE RIGHT OF THE REFERENCE COLUMN.
                const columnOrder = calculateColumnOrder(columnId, parentAction) + 1;
                onOpenAddEnrichment(column?.dataSemanticType, columnOrder);

            }
            return;
        }

        if (type === 'editColumn' && column && (column.columnType === 'processor' || column.columnType === 'datasource' || column.columnType === 'static')) {
            onOpenEditColumn?.(column);
            return;
        }

        if (type === 'editColumn' || type === 'editFormulaColumn' || type === 'editWaterfallColumn') {
            if (column) {
                setColumnToEdit(column);
                setIsEditColumnModalOpen(true);
            }
            return;
        }

        if (type === 'aiColumn') {
            onOpenAiColumn?.(
                (firstUsableRow as Record<string, unknown> | null) ?? undefined,
                (firstUsableRow as Record<string, any> | null)?.id
            );
            return;
        }

        if (type === 'createFormula') {
            const columnOrder = calculateColumnOrder(columnId, parentAction);
            onOpenCreateFormula?.(columnId, columnOrder);
            return;
        }

        // Unhandled type (e.g. legacy "editAIColumn" menu entry) — no panel destination.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [apiColumns, calculateColumnOrder, mutations.deleteDialog, mutations.hideDialog, onOpenAddEnrichment, onOpenEditColumn, onOpenEditWebhook, onOpenEditHttpColumn, onOpenAiColumn, onOpenHttpColumnCreate, onOpenCreateFormula, activeWorkspace?.id, tableId]);

    useLayoutEffect(() => {
        if (!workflowSettingsRef) return;
        workflowSettingsRef.current = handlePanelOpen;
        return () => { workflowSettingsRef.current = null; };
    }, [workflowSettingsRef, handlePanelOpen]);

    const handleCreateColumn = mutations.createColumn;
    const handleRunColumn = runner.runColumn;

    // Handle column type change (insert or edit)
    const handleTypeChange = useCallback(async (columnId: string, type: string, parentAction?: string) => {
        if (type.startsWith(SCROLL_TO_COLUMN_PREFIX)) {
            onScrollToColumn?.(type.slice(SCROLL_TO_COLUMN_PREFIX.length));
            return;
        }
        const isInsertAction = parentAction === 'insertColumnRight' || parentAction === 'insertColumnLeft';

        if (isInsertAction) {
            // For formula type, open the creation modal instead of creating immediately
            if (type === 'formula') {
                handlePanelOpen(columnId, 'createFormula', { parentAction });
                return;
            }

            const createdColumn = await handleCreateColumn(type, columnId, parentAction);
            if (createdColumn && ['message', 'enrichWithWaterfall', 'waterfall'].includes(type)) {
                handlePanelOpen(createdColumn.id, type, { column: createdColumn, parentAction } as Record<string, unknown>);
            }
            return;
        }

        // Run/rerun column: the run popover shows the estimate and asks to confirm.
        if (type === 'runColumn' || type === 'rerunColumn') {
            const column = apiColumns.find((col) => col.id === columnId);
            // Free formulas must recompute on Run, so skip the estimate popover for them.
            // A formula that is not free cascades to paid columns, so Run scopes to all rows like Rerun.
            if (v3 && onOpenRunPopover && !(column && isFreeFormulaRun(column, apiColumns))) {
                if (type === 'rerunColumn' || (column && isPureDerivedColumn(column))) {
                    onOpenRunPopover(columnId, 'all');
                } else {
                    onOpenRunPopover(columnId);
                }
                return;
            }
            handleRunColumn('all', columnId, { onlyEmpty: type === 'runColumn' });
            return;
        }

        if (type === 'duplicateColumn') {
            const column = apiColumns.find(col => col.id === columnId);
            if (!canEditCells || !column?.columnType || !column.dataType || !tableId) return;
            const base = column.displayName || column.name;
            const taken = new Set(apiColumns.map(col => (col.displayName || col.name).toLowerCase()));
            let displayName = `${base} (Copy)`;
            for (let i = 2; taken.has(displayName.toLowerCase()); i++) displayName = `${base} (Copy ${i})`;
            const processorConfig = { ...column.processorConfig };
            delete processorConfig.input_schema;
            if (processorConfig.output_mapping) {
                // Creation takes true for a new child column. Keep explicit cross-table targets.
                processorConfig.output_mapping = Object.fromEntries(
                    Object.entries(processorConfig.output_mapping).map(([field, target]) =>
                        [field, typeof target === 'string' ? Boolean(target) : target])
                );
            }
            const settings = {
                displayName, columnType: column.columnType, dataType: column.dataType,
                dataSemanticType: column.dataSemanticType, validationRules: column.validationRules,
                isRequired: column.isRequired, actionId: column.actionId ?? undefined,
                accountId: column.accountId ?? undefined, derivedConfig: column.derivedConfig,
                processorConfig: column.processorConfig ? processorConfig : undefined,
                promptId: processorConfig.prompt_id ?? processorConfig.promptId ?? column.promptId ?? undefined,
            };
            try {
                const { data: copy } = await createColumn(tableId, settings);
                await onColumnsRefetch?.();
                onScrollToColumn?.(copy.id);
            } catch {
                toast.error('Could not duplicate column');
            }
            return;
        }

        // For existing columns, route to appropriate panel/modal
        handlePanelOpen(columnId, type);
    }, [apiColumns, canEditCells, createColumn, handleCreateColumn, handlePanelOpen, handleRunColumn, onColumnsRefetch, onOpenRunPopover, onScrollToColumn, tableId, v3]);

    // Handle adding new column from global add button
    const handleAddColumn = useCallback(async (type: string) => {
        const createdColumn = await handleCreateColumn(type, null);
        if (createdColumn && ['formula', 'message', 'enrichWithWaterfall', 'waterfall'].includes(type)) {
            handlePanelOpen(createdColumn.id, type, { column: createdColumn });
        }
    }, [handleCreateColumn, handlePanelOpen]);
    const handleRunRow = runner.runRow;
    const handleRunCell = runner.runCell;

    // Handle opening JSON response modal
    const handleOpenJsonModal = useCallback((jsonData: object, rowId: string, columnId: string) => {
        setJsonResponseData(jsonData);
        setJsonModalContext({ rowId, columnId });
        setIsJsonResponseModalOpen(true);
    }, []);

    const { can } = useRole();
    const billingOn = useBillingEnabled();
    const { richApiRequired } = useCapabilities();
    const responseSummary = useMemo(() => {
        if (!v3 || !jsonModalContext) return undefined;
        const column = apiColumns.find((c) => c.id === jsonModalContext.columnId);
        const row = data.find((r) => r.id === jsonModalContext.rowId);
        const cell = row?.[jsonModalContext.columnId];
        if (!column || !cell || typeof cell !== 'object' || !('status' in cell)) return undefined;
        const cd = cell as CellData & { credits?: number; finishedAt?: string };
        const { provider, key } = providerLabels(column.action, richApiRequired);
        const view = cellView(cd, { provider, key, billing: billingOn, richApiRequired, service: texauService(column, apiColumns, richApiRequired) });
        const found = primaryValue(cd.value);
        const rowId = jsonModalContext.rowId;
        const columnId = jsonModalContext.columnId;
        return {
            value: found && isEmailType(column.dataSemanticType) ? lowerEmail(found) : found,
            status: view.state === 'found' ? 'Found' : view.state === 'failed' ? 'Failed' : view.state === 'no-match' ? 'Not found' : view.message,
            provider,
            credits: billingOn && typeof cd.credits === 'number' ? cd.credits : undefined, // Backend does not send credits yet; row stays hidden
            finishedAt: cd.finishedAt && !Number.isNaN(new Date(cd.finishedAt).getTime()) ? new Date(cd.finishedAt).toLocaleString() : undefined,
            onRerun: can('member') ? () => { void handleRunCell(rowId, columnId); setIsJsonResponseModalOpen(false); } : undefined,
        };
    }, [v3, jsonModalContext, apiColumns, data, billingOn, richApiRequired, can, handleRunCell]);

    const sourceColumnOrder = useMemo(() => {
        const col = apiColumns.find((c) => c.id === jsonModalContext?.columnId);
        return col != null && jsonModalContext ? (col.columnOrder ?? 0) + 1 : undefined;
    }, [apiColumns, jsonModalContext?.columnId]);

    // Filter out hidden columns before generating column definitions
    const visibleColumns = useMemo(() => {
        return apiColumns.filter(column => column.isVisible !== false);
    }, [apiColumns]);

    const processorColumnIds = useMemo(() => {
        return apiColumns
            .filter((c) => (c.columnType ?? c.type) === 'processor')
            .map((c) => c.id);
    }, [apiColumns]);

    const actionColumnIds = useMemo(() => {
        const existingIds = new Set(apiColumns.map((c) => c.id));
        return apiColumns
            .filter((c) => {
                const colType = c.columnType ?? c.type;
                const isWaterfallChild = Boolean(c.parentColumnId && (c.waterfallGroupId ?? c.waterfallGroup?.id));
                if (isWaterfallChild) return false;
                if (hasBrokenInputMapping(c, existingIds)) return false;
                return colType === 'processor' || colType === 'derived' || colType === 'out';
            })
            .map((c) => c.id);
    }, [apiColumns]);

    // Generate column definitions using the hook
    const { columnDefs, brokenMappingColumnNames } = useAgColumnDefs(visibleColumns, {
        hasProcessorColumns,
        onTypeChange: handleTypeChange,
        onPanelOpen: handlePanelOpen,
        onTraceInWorkflow,
        onAddColumn: handleAddColumn,
        onRunRow: handleRunRow,
        onOpenRow,
        onRunCell: handleRunCell,
        onRunColumn: handleRunColumn,
        onOpenJsonModal: handleOpenJsonModal,
        rowCount: tableRowCount ?? data.length,
        fillRowCount,
        selectedRowCount,
        isRunning,
        isPolling,
        creditCostEstimate,
        pollingColumnIds,
        onRunSelectedRows,
        onCancelJobs,
        canEditCells,
        onSort,
        sortBy,
        sortOrder,
        onRenameColumn: async (columnId: string, newName: string) => {
            if (!isAuthReady || !tableId) {
                return;
            }

            try {
                await updateColumn(tableId, columnId, { displayName: newName });
                toast.success('Column renamed successfully');

                // Refresh columns to show updated name
                if (onColumnsRefetch) {
                    onColumnsRefetch();
                }
            } catch (error) {
                // Error is automatically toasted by API client
                console.error('Failed to rename column:', error);
            }
        },
        selectedColumnIds,
        onColumnSelect,
        onColumnContextMenu,
        selectionStateRef,
    });

    // Ref to the AG Grid API — used to call refreshHeader() without rebuilding columnDefs.
    const tableGridRef = useRef<{ api: GridApi<TableRowData> | undefined; fitColumns?: () => void }>(null);
    useEffect(() => {
        if (!gridApiRef) return;
        gridApiRef.current = tableGridRef.current?.api ?? null;
        return () => {
            gridApiRef.current = null;
        };
    }, [gridApiRef]);
    const handleGridReady = useCallback((event: GridReadyEvent<TableRowData>) => {
        if (gridApiRef) {
            gridApiRef.current = event.api ?? tableGridRef.current?.api ?? null;
        }
    }, [gridApiRef]);
    useEffect(() => {
        if (fitColumnsRef) fitColumnsRef.current = () => tableGridRef.current?.fitColumns?.();
    }, [fitColumnsRef]);
    useEffect(() => {
        if (runColumnRef) runColumnRef.current = handleRunColumn;
    }, [runColumnRef, handleRunColumn]);

    // Track the previous fullRefreshVersion so individual row-click effects (which only
    // bump selectionVersion / selectedRowCount) don't trigger an expensive full-column
    // refreshCells.  Only select-all / deselect-all ops bump fullRefreshVersion.
    const prevFullRefreshVersionRef = useRef(fullRefreshVersion ?? 0);

    // When volatile serial-header props change, refresh the header row.
    // When a batch selection op (select-all/deselect-all) occurs, also refresh all
    // serial-column cells so their checked state updates immediately.
    useEffect(() => {
        const api = tableGridRef.current?.api;
        if (!api) return;
        api.refreshHeader();
        const current = fullRefreshVersion ?? 0;
        if (current !== prevFullRefreshVersionRef.current) {
            api.refreshCells();
            api.refreshCells({ columns: ['rowNumber', 'rowSelect', 'rowActions'], force: true });
            prevFullRefreshVersionRef.current = current;
        }
    }, [selectedRowCount, isRunning, isPolling, creditCostEstimate, pollingColumnIds, selectedColumnIds, fullRefreshVersion]);

    const onCellValueChanged = useMemo(() => {
        if (!onCellUpdate) return undefined;
        return async (rowId: string, columnId: string, newValue: unknown, _oldValue: unknown) => {
            await onCellUpdate(rowId, columnId, newValue as string | number | boolean | null);
        };
    }, [onCellUpdate]);

    const firstUsableRow = useMemo(() => {
        const columnIds = new Set(apiColumns.map((col) => col.id));
        return pickPreviewRow(data, columnIds) ?? null;
    }, [apiColumns, data]);

    return (
        <div className='flex h-full w-full overflow-hidden'>
            {/* AG Grid Table */}
            <div className='flex min-w-0 flex-1 flex-col overflow-hidden'>
                <div className='relative min-h-0 flex-1 overflow-hidden'>
                    <AGDataTable
                        ref={tableGridRef}
                        onGridReady={handleGridReady}
                        columnDefs={columnDefs}
                        data={data}
                        handleScroll={onScroll || (async () => { /* no-op scroll handler */ })}
                        onRowSelectionChange={onRowSelectionChange}
                        onCellValueChanged={onCellValueChanged}
                        onBulkCellValueChanged={onBulkCellUpdate}
                        onTabularPaste={onTabularPaste}
                        quickFilterText={quickFilterText}
                        onDuplicateRow={canEditCells && onAddRowClick && !isAddRowLoading ? id => onAddRowClick(1, id) : undefined}
                        onRunRows={onRunRows}
                        onOpenRow={onOpenRow}
                        onRunRow={handleRunRow}
                        onRunCell={handleRunCell}
                        onRunColumn={handleRunColumn}
                        actionColumnIds={actionColumnIds}
                        onToggleManualOverride={onToggleManualOverride}
                        selectionStateRef={selectionStateRef}
                        creditCostEstimate={creditCostEstimate}
                        processorColumnIds={processorColumnIds}
                        selectedColumnIds={selectedColumnIds}
                        onClearSelectedColumns={onClearSelectedColumns}
                        scrollToColumnId={scrollToColumnId}
                        rowHeightPx={rowHeightPx}
                    />

                    {isLoadingMore && (
                        <div className='absolute inset-x-0 bottom-0 flex items-center justify-center bg-linear-to-t from-background via-background/90 to-transparent py-4'>
                            <div className='flex items-center gap-2 rounded-full bg-background px-4 py-2 shadow-lg'>
                                <div className='animate-pulse'>
                                    <TexAuLogo size="sm" iconOnly />
                                </div>
                                <span className='text-muted-foreground text-sm'>Loading more rows...</span>
                            </div>
                        </div>
                    )}
                    {data.length === 0 && emptyState ? (
                        <div className='absolute inset-x-0 bottom-0 z-10 flex items-center-safe justify-center overflow-y-auto bg-background max-sm:px-3' style={{ top: (v3 ? 36 : 34) * (apiColumns.some((c) => c.waterfallGroup?.id || c.waterfallGroupId) ? 2 : 1) }}>
                            {emptyState}
                        </div>
                    ) : null}
                </div>

                {onAddRowClick && (
                    <AddRowControls
                        isAddRowLoading={isAddRowLoading}
                        onAddRowClick={(count) => onAddRowClick(count)}
                        onImportCsv={onImportCsv}
                        onLoadMoreLeads={onLoadMoreLeads}
                        isLoadingMoreLeads={isLoadingMoreLeads}
                        isLoadMoreLeadsAtMax={isLoadMoreLeadsAtMax}
                    />
                )}
            </div>


            {/* Modals */}
            <FormulaGenerator
                isOpen={isFormulaModalOpen}
                onClose={() => setIsFormulaModalOpen(false)}
            />
            <MessageGenerator
                isOpen={isMessageModalOpen}
                onClose={() => setIsMessageModalOpen(false)}
            />
            <MergeColumnsModal
                isOpen={isMergeColumnsModalOpen}
                onClose={() => setIsMergeColumnsModalOpen(false)}
            />
            <Waterfall
                isOpen={isWaterfallModalOpen}
                onClose={() => setIsWaterfallModalOpen(false)}
                dataSemanticType={waterfallContext?.dataSemanticType ?? undefined}
                onSuccess={() => {
                    onColumnsRefetch?.();
                }}
            />
            <EditColumnModal
                isOpen={isEditColumnModalOpen}
                onClose={() => {
                    setIsEditColumnModalOpen(false);
                    setColumnToEdit(null);
                }}
                column={columnToEdit}
                tableId={tableId}
                onSuccess={() => {
                    if (onColumnsRefetch) {
                        onColumnsRefetch();
                    }
                }}
                onPollTableRows={onPollTableRows}
                sampleRowData={firstUsableRow ?? undefined}
            />
            {/* JSON Response Modal */}
            <JSONResponseModal
                open={isJsonResponseModalOpen}
                onOpenChange={(open) => {
                    setIsJsonResponseModalOpen(open);
                    if (!open) {
                        setJsonResponseData(null);
                        setJsonModalContext(null);
                    }
                }}
                jsonData={jsonResponseData}
                summary={responseSummary}
                tableId={tableId}
                existingColumns={apiColumns}
                onColumnCreated={(createdColumnId) => {
                    if (onColumnsRefetch) {
                        onColumnsRefetch();
                    }
                    if (createdColumnId) {
                        void handleRunColumn("all", createdColumnId);
                    }
                }}
                showExistingMapping={false}
                makeDerivedColumn={true}
                sourceColumnId={jsonModalContext?.columnId ?? undefined}
                sourceColumnOrder={sourceColumnOrder}
            />

            <DeleteColumnDialog
                open={mutations.deleteDialog.isOpen}
                onOpenChange={mutations.deleteDialog.onOpenChange}
                column={mutations.deleteDialog.column}
                isProcessing={mutations.deleteDialog.isProcessing}
                onConfirm={() => mutations.deleteDialog.onConfirm()}
            />

            <AlertDialog
                open={runner.lowCreditsDialog.isOpen}
                onOpenChange={runner.lowCreditsDialog.onOpenChange}
            >
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>Running low on credits</AlertDialogTitle>
                        <AlertDialogDescription>
                            This run is estimated to use ~{runner.lowCreditsDialog.info?.estimatedCost ?? 0} credits for{' '}
                            {runner.lowCreditsDialog.info?.rowCount ?? 0} rows
                            {runner.lowCreditsDialog.info?.perRowEstimate != null
                                ? ` (${runner.lowCreditsDialog.info.perRowEstimate} credits/row)`
                                : ''}
                            , but you only have {runner.lowCreditsDialog.info?.availableCredits ?? 0} credits available. If you continue,
                            we'll do a partial run and process as many rows as your credits allow.
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                        <AlertDialogAction onClick={runner.lowCreditsDialog.onConfirm}>Run Anyway</AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>

            <HideColumnDialog
                open={mutations.hideDialog.isOpen}
                onOpenChange={mutations.hideDialog.onOpenChange}
                column={mutations.hideDialog.column}
                isHiding={mutations.hideDialog.isHiding}
                onConfirm={mutations.hideDialog.onConfirm}
            />

            <ColumnDependencyDialog
                open={mutations.deleteDialog.isDependencyOpen}
                onOpenChange={mutations.deleteDialog.onDependencyOpenChange}
                dependencyError={mutations.deleteDialog.dependencyError}
                isProcessing={mutations.deleteDialog.isProcessing}
                onConfirmParentOnly={mutations.deleteDialog.onConfirmParentOnly}
                onConfirmCascade={mutations.deleteDialog.onConfirmCascade}
            />

            <WaterfallDependencyDialog
                open={mutations.deleteDialog.isStaticDependencyOpen}
                onOpenChange={mutations.deleteDialog.onStaticDependencyOpenChange}
                dependencyError={mutations.deleteDialog.staticDependencyError}
                isProcessing={mutations.deleteDialog.isProcessing}
                onConfirmForce={mutations.deleteDialog.onConfirmStaticDependency}
                title="Cannot delete column"
            />

            <WaterfallDependencyDialog
                open={mutations.deleteDialog.isWaterfallDependencyOpen}
                onOpenChange={mutations.deleteDialog.onWaterfallDependencyOpenChange}
                dependencyError={mutations.deleteDialog.waterfallDependencyError}
                isProcessing={mutations.deleteDialog.isForceDeleting}
                onConfirmForce={mutations.deleteDialog.onConfirmForceDeleteWaterfall}
            />
        </div>
    );
};
