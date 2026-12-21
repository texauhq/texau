import { Button } from '@repo/design-system/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { TableEmptyState } from './components/TableEmptyState';
import { CreditsDisplay } from "@/billing/components/CreditsDisplay";
import { useHeader } from "@/app/(authenticated)/components/HeaderContext";
import { useSchedulersApi } from "@/services/schedulersApi";
import { useTablesApi } from "@/services/tablesApi";
import type { ApiFilter, RowSelection, TableRowData } from "@/services/types";
import type { ImportCreateRequest } from "@/services/types";
import type { TableColumn } from "@/services/types";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { useUser } from '@/store/hooks/useUser';
import { useRole } from "@/hooks/useRole";
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { markStep, type Step } from "@/lib/gettingStarted";
import { useSelector, useDispatch } from "react-redux";
import { selectActiveWorkbookName, selectActiveWorkbookDescription, selectActiveWorkspaceId } from "@/store/selectors";
import { setActiveWorkbookName, setActiveWorkbookDescription } from "@/store/slices/workbookSlice";
import { useWorkbooksApi } from "@/services/workbooksApi";
import { useCreditsContext } from "@/app/(authenticated)/providers/CreditsProvider";
import { handleError, toast } from "@repo/design-system/lib/utils";
import { runColumnsInOrder } from "../hooks/useColumnRunner";
import * as Sentry from '@sentry/nextjs';
import type { GridApi } from 'ag-grid-community';
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { memo, useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { FilterCondition } from "@/components/FilterBuilder";
import dynamic from "next/dynamic";
import { AgColumnsWithModal } from "../agColumnsWithModal";
import { TableSkeleton } from "../../TableSkeleton";
import { chargeLines, SPEND_TOAST_MS } from "@/billing/money";
import { TableHeader } from "../components/TableHeader";
import { panelsAfterOpen, resetViewThen, unfilteredRowTotal } from "./toolbarLogic";
import { SearchHighlightContext } from "../searchHighlight";
import { convertWallClockToUTCReliable, convertUTCToWallClock, scheduleDateRange } from "@/utils/timezoneUtils";
import { ColumnContextMenu } from "./components/ColumnContextMenu";
import { ConfirmDeleteColumnsDialog } from "./components/ConfirmDeleteColumnsDialog";
import { ConfirmDeleteRowsDialog } from "./components/ConfirmDeleteRowsDialog";
import { LowCreditsDialog } from "./components/LowCreditsDialog";
import { ScheduleConflictModal } from "./components/ScheduleConflictModal";
import { ActionsPanel } from "./components/ActionsPanel";
import { FormulaReferenceDockContext } from "../MenuModalBody/FormulaReferencePanel";
import { pickPreviewRow } from "./components/ActionsPanel/SlackFieldsInput";
import { ColumnsPanel } from "./components/ColumnsPanel";
import { FiltersPanel } from "./components/FiltersPanel";
import { ResponsiveSidePanel } from "@repo/design-system/components/ui/responsive-side-panel";
import { SearchFilterToolbar } from "./components/SearchFilterToolbar";
import { ProspectDetailTableContext } from "./context/ProspectDetailTableContext";
import { useEnrichmentOperations } from "./hooks/useEnrichmentOperations";
import { useImportExport } from "./hooks/useImportExport";
import { useCsvImportProgress } from "./hooks/useCsvImportProgress";
import { useSchedulerOperations } from "./hooks/useSchedulerOperations";
import { useTableColumnOperations } from "./hooks/useTableColumnOperations";
import { toAdvancedFilter } from "./toolbarLogic";
import { useTableFilters } from "./hooks/useTableFilters";
import { useRunPrecheck } from "./hooks/useRunPrecheck";
import { tableRunSelection, useTableRowOperations } from "./hooks/useTableRowOperations";
import { useTableData } from "./hooks/useTableData";
import { useTableViews } from "./hooks/useTableViews";
import { useTableViewsApi } from "@/services/tableViewsApi";
import { useV3 } from "@/providers/V3Provider";
import { RowHistoryDialog } from "@/components/v3/workbook-data/RowHistoryDialog";
import { HubSpotSyncDrawer } from "@/components/crm-sync/HubSpotSyncDrawer";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { useMoney } from "@/hooks/useMoney";
import { plural, runJobIds, runPopoverColumns } from "@/lib/runPlan";
import type { RunScope } from "./components/v3/RunPopover";
import { activeColumnIds, activeJobId, columnRunName, restoredProgress, runEndNotice, type RunFinished } from "@/lib/runSummary";
import { type RunEstimate, runApi, useActiveJobsQuery, useGetColumnStatsQuery } from "@/store/api/runApi";
import { RunBar, RunProgressContext } from "./components/v3/RunBar";
import { EnrichmentPanel, confirmDiscard, enrichmentOpenAction, type EnrichmentSlot } from "./components/v3/EnrichmentPanel";
import { RowDetail, RowSheetSource } from "./components/v3/RowDetail";
import { ReconnectingIndicator } from "./components/ReconnectingIndicator";
import { LEAD_SEARCH_ACTION_ID } from "@/constants/actions";
import {
    LEAD_SEARCH_MAX_LIMIT,
    buildLoadMoreDatasourceConfig,
    findLeadSearchDatasourceColumn,
    getDatasourceLimit,
    getNextLeadSearchLimit,
} from "./leadSearchPagination";
import { getBrokenMappingColumnNames, hasBrokenInputMapping, type WorkflowSettingsAction } from "../hooks/useAgColumnDefs";
import { useWebhookOperations } from "./hooks/useWebhookOperations";
import { useScheduleConflict } from "./hooks/useScheduleConflict";
import { prepareWorkflowColumn, useWorkflowNavigation } from "./workflowNavigation";

/**
 * `ProspectDetailTable` is the orchestration layer for the table experience:
 * - wires service APIs + domain hooks (`./hooks/*`)
 * - owns cross-cutting UI state (modals, selection helpers, header wiring)
 * - renders the grid, toolbars, and associated dialogs/modals
 *
 * This file intentionally centralizes wiring, while domain logic lives in hooks.
 *
 * @remarks
 * React hook call order is an invariant here. Avoid reordering `use*` calls.
 * The grid and bulk actions share the exact filter accepted by the data API.
 */

const WorkflowMap = dynamic(
    () => import("@/components/workflow-map/WorkflowMap").then(mod => mod.WorkflowMap),
    { ssr: false, loading: () => <p role="status" className="p-4 text-sm text-muted-foreground">Loading workflow…</p> }
);

/** Heavy modals loaded dynamically to reduce initial bundle size. */
const CSVImportFlow = dynamic(
    () => import("../CSVImport").then(mod => ({ default: mod.CSVImportFlow })),
    { ssr: false }
);
const IncomingWebhookModal = dynamic(
    () => import("../MenuModalBody/WebhooksModal/IncomingWebhookModal").then(mod => ({ default: mod.IncomingWebhookModal })),
    { ssr: false }
);
const OutgoingWebhookModal = dynamic(
    () => import("../MenuModalBody/WebhooksModal/OutgoingWebhookModal").then(mod => ({ default: mod.OutgoingWebhookModal })),
    { ssr: false }
);
const WebhookTypeSelectionDialog = dynamic(
    () => import("../MenuModalBody/WebhooksModal/WebhookTypeSelectionDialog").then(mod => ({ default: mod.WebhookTypeSelectionDialog })),
    { ssr: false }
);
const SaveTableAsTemplateDialog = dynamic(
    () => import("../components/SaveTableAsTemplateDialog").then(mod => ({ default: mod.SaveTableAsTemplateDialog })),
    { ssr: false }
);
const EditSchedulerModal = dynamic(
    () => import("@/app/(authenticated)/schedulers/components/EditSchedulerModal").then(mod => ({ default: mod.EditSchedulerModal })),
    { ssr: false }
);
const SchedulerDetailsSidebar = dynamic(
    () => import("@/app/(authenticated)/schedulers/components/SchedulerDetailsSidebar").then(mod => ({ default: mod.SchedulerDetailsSidebar })),
    { ssr: false }
);

/** Configurable page size. Defaults to 150 rows for performance. */
const PAGE_SIZE = Number(process.env.NEXT_PUBLIC_TABLE_PAGE_SIZE) || 100;

/**
 * Delay before allowing another scroll-triggered pagination request.
 * Prevents rapid duplicate requests when the scroll handler fires repeatedly.
 */
const SCROLL_GUARD_RESET_DELAY_MS = 200;

/** Default user timezone used for scheduler forms when none is provided. */
const DEFAULT_TIMEZONE = 'America/New_York';

/**
 * Validate and normalize schedule status from the API to the allowed union.
 * Unknown values are treated as `inactive`.
 */
const validateSchedulerStatus = (status: string): 'active' | 'inactive' | 'completed' | 'paused' | 'failed' => {
    const validStatuses = ['active', 'inactive', 'completed', 'paused', 'failed'] as const;
    const normalizedStatus = status.toLowerCase() as typeof validStatuses[number];
    return validStatuses.includes(normalizedStatus) ? normalizedStatus : 'inactive';
};

const ProspectDetailTable = () => {
    // ---------------------------------------------------------------------------
    // Router and URL-derived flags
    // ---------------------------------------------------------------------------
    const { tableId, workbookId } = useParams();
    const searchParams = useSearchParams();
    const router = useRouter();
    const editWebhookIdFromUrl = searchParams.get('editWebhook');
    const guidedOpenFromUrl = searchParams.get('guidedOpen');
    const openDataSourceFromUrl = searchParams.get('openDataSource');
    const dataSourceActionIdFromUrl = searchParams.get('dataSourceActionId');
    const dataSourcePackageIdFromUrl = searchParams.get('dataSourcePackageId');
    // Deep link from Guided Setup: a data-source column run kicked off before navigating here.
    const runColumnIdFromUrl = searchParams.get('runColumnId');
    const runJobIdFromUrl = searchParams.get('runJobId');
    // Saved-view deep link: which view (if any) was last applied, so a refresh/shared
    // link reapplies it instead of resetting to the unfiltered default.
    const viewIdFromUrl = searchParams.get('view');
    const exportTemplateFromUrl = searchParams.get('exportTemplate');

    // ---------------------------------------------------------------------------
    // Service and context hooks (API clients, current user, credits, header wiring)
    // ---------------------------------------------------------------------------
    const {
        getWorkspaceTable,
        getTableRows,
        updateCellValue,
        bulkUpdateCells,
        updateColumn,
        isAuthReady,
        updateColumnsVisibility,
        createRow,
        runTable,
        cancelJobs,
        getActiveJobIds,
        uploadImportFile,
        createImport,
        deleteRows,
        saveTableAsTemplate,
        deleteColumn: deleteColumnApi,
        deleteWaterfallGroup,
    } = useWorkspaceTablesApi();
    const { user } = useUser();
    const activeWorkspace = useActiveWorkspace();
    const { can } = useRole();
    const dispatch = useDispatch();
    const invalidateRunCache = useCallback(() => {
        dispatch(runApi.util.invalidateTags(['Run']));
    }, [dispatch]);
    const activeWorkspaceId = useSelector(selectActiveWorkspaceId);
    const markGs = useCallback((step: Step) => {
        const wid = activeWorkspaceId;
        if (wid && typeof workbookId === 'string' && typeof tableId === 'string') {
            markStep(wid, step, `/workbooks/${workbookId}/${tableId}`);
        }
    }, [activeWorkspaceId, workbookId, tableId]);
    const activeWorkbookName = useSelector(selectActiveWorkbookName);
    const activeWorkbookDescription = useSelector(selectActiveWorkbookDescription);
    const { credits } = useCreditsContext();
    const runPrecheck = useRunPrecheck(typeof tableId === 'string' ? tableId : '');
    const { setCustomHeader } = useHeader();
    const { createSchedule, getSchedulesByTableId, getSchedule, updateSchedule, deleteSchedule } = useSchedulersApi();
    const { updateTable, createExport, getExportStatus } = useTablesApi();
    const { updateWorkbook } = useWorkbooksApi();

    // ---------------------------------------------------------------------------
    // Refs (imperative bridges for grid and one-shot behaviors)
    // ---------------------------------------------------------------------------
    const gridApiRef = useRef<GridApi<TableRowData> | null>(null);
    const fitColumnsRef = useRef<(() => void) | null>(null);
    const runColumnRef = useRef<((mode: 'first-10' | 'all', columnId: string, options?: { onlyEmpty?: boolean }) => Promise<boolean | void> | void) | null>(null);
    const hasAutoOpenedDataSourceRef = useRef(false);
    const hasHandledGuidedOpenRef = useRef(false);
    const hasHandledRunColumnRef = useRef(false);
    const hasRestoredViewFromUrlRef = useRef(false);
    const filterStateRef = useRef<ApiFilter | undefined>(undefined);
    const [filterForSelection, setFilterForSelection] = useState<ApiFilter>();
    const onFilterApplied = useCallback((filter?: ApiFilter) => {
        filterStateRef.current = filter;
        setFilterForSelection(filter);
    }, []);

    // ---------------------------------------------------------------------------
    // Feature hooks (do not reorder)
    // ---------------------------------------------------------------------------
    const {
        isIncomingWebhookModalOpen,
        setIsIncomingWebhookModalOpen,
        isOutgoingWebhookModalOpen,
        setIsOutgoingWebhookModalOpen,
        isWebhookTypeSelectionOpen,
        setIsWebhookTypeSelectionOpen,
        handleOpenWebhooks,
    } = useWebhookOperations();

    // ---------------------------------------------------------------------------
    // Local UI state
    // ---------------------------------------------------------------------------
    const [isActionsOpen, setIsActionsOpen] = useState(false);
    const [isColumnsOpen, setIsColumnsOpen] = useState(false);
    // T2: row density, kept per browser and user. Cross-device saving needs a preferences API.
    const densityKey = `texau:grid-density:${user?.id ?? 'local'}`;
    const [density, setDensity] = useState(34);
    useEffect(() => {
        try {
            const saved = Number(window.localStorage?.getItem(densityKey));
            if ([30, 34, 44].includes(saved)) setDensity(saved);
        } catch { /* storage blocked */ }
    }, [densityKey]);
    const handleDensityChange = useCallback((px: number) => {
        setDensity(px);
        try { window.localStorage?.setItem(densityKey, String(px)); } catch { /* storage blocked */ }
    }, [densityKey]);
    const [isSaveAsTemplateDialogOpen, setIsSaveAsTemplateDialogOpen] = useState(false);
    const [isLowCreditsDialogOpen, setIsLowCreditsDialogOpen] = useState(false);
    const pendingRunRef = useRef<(() => Promise<void>) | null>(null);
    const [lowCreditsDialogInfo, setLowCreditsDialogInfo] = useState<{
        estimatedCost: number;
        availableCredits: number;
        rowCount: number;
        perRowEstimate: number;
    } | null>(null);
    const [initialDataSourceActionId, setInitialDataSourceActionId] = useState<string | null>(null);
    const [initialDataSourcePackageId, setInitialDataSourcePackageId] = useState<string | null>(null);
    const [sourcesRequestId, setSourcesRequestId] = useState(0);
    const [initialSourceSubView, setInitialSourceSubView] = useState<"csv-import" | "webhook-incoming" | null>(null);
    // Deep link: jump straight to editing this column (bypasses the ActionsPanel's tabs) when set
    const [editColumnRequest, setEditColumnRequest] = useState<TableColumn | null>(null);
    // Deep link: jump straight to editing this webhook (bypasses the ActionsPanel's tabs) when set
    const [editWebhookConfigId, setEditWebhookConfigId] = useState<string | null>(null);
    const [isHubSpotSyncOpen, setIsHubSpotSyncOpen] = useState(false);
    const hasAutoOpenedEditWebhookRef = useRef(false);
    // Deep link: jump straight to editing this HTTP column (bypasses the ActionsPanel's tabs) when set
    const [editHttpColumnRequest, setEditHttpColumnRequest] = useState<TableColumn | null>(null);
    // Deep link: jump straight to creating an AI column (bypasses the ActionsPanel's tabs) when set
    const [aiColumnRequest, setAiColumnRequest] = useState<{ sampleRowData?: Record<string, unknown>; sampleRowId?: string } | null>(null);
    // Deep link: jump straight to creating an HTTP column at this position when set
    const [httpColumnCreateRequest, setHttpColumnCreateRequest] = useState<{ columnOrder: number } | null>(null);
    // Deep link: jump straight to creating a formula column at this position when set
    const [createFormulaRequest, setCreateFormulaRequest] = useState<{ referenceColumnId?: string | null; columnOrder: number } | null>(null);
    const [isAddRowLoading, setIsAddRowLoading] = useState(false);
    const [searchValue, setSearchValue] = useState('');
    // The term the currently displayed rows match. Set when a search actually commits
    // (via the debounced/Enter path) so highlighted matches stay in sync with the fetched rows.
    const [scrollToColumnId, setScrollToColumnId] = useState<string | null>(null);
    const [enrichmentPanel, setEnrichmentPanel] = useState<EnrichmentSlot & { dataSemanticType?: string; columnOrder?: number } | null>(null);
    const [rowSheet, setRowSheet] = useState<{ rowId: string; rowIds: string[] } | null>(null);
    const enrichmentPanelRef = useRef<EnrichmentSlot | null>(null);
    const enrichmentDirtyRef = useRef(false);
    const workflowSettingsRef = useRef<((columnId: string, action: WorkflowSettingsAction) => void) | null>(null);
    enrichmentPanelRef.current = enrichmentPanel;

    // ---------------------------------------------------------------------------
    // Permissions
    // ---------------------------------------------------------------------------
    // Determine if user can edit cells based on their workspace role
    // Viewers should not be able to edit anything
    const canEditCells = useMemo(() => {
        const role = activeWorkspace?.role?.toUpperCase();
        return role !== 'VIEWER';
    }, [activeWorkspace?.role]);

    // ---------------------------------------------------------------------------
    // Filter mapping (FilterBuilder -> API payload)
    // ---------------------------------------------------------------------------
    // Transform FilterBuilder output to API format
    const transformFilterToApiFormat = useCallback((conditions: FilterCondition[], operator: 'and' | 'or') => {
        if (conditions.length === 0) return undefined;
        return { advancedFilter: toAdvancedFilter(conditions, operator) };
    }, []);

    const getFilterForApi = useCallback(() => filterStateRef.current, []);

    const v3 = useV3();
    const billing = useBillingEnabled();
    const { pricing, left, creditsExit } = useMoney();
    const tableIdString = typeof tableId === 'string' ? tableId : '';
    const forgetDeletedRowsRef = useRef<(tableId: string, rowIds: string[]) => void>(() => undefined);
    const activeJobsQuery = useActiveJobsQuery(tableIdString, { skip: !v3 || tableIdString === '' });
    const columnStatsQuery = useGetColumnStatsQuery(tableIdString, { skip: !v3 || tableIdString === '' });
    const onRunFinishedRef = useRef<(finished: RunFinished) => void>(() => undefined);
    const onBulkRowsAddedRef = useRef<(id: string) => void>(() => undefined);
    const [finishedRuns, setFinishedRuns] = useState<RunFinished[]>([]);

    // ---------------------------------------------------------------------------
    // Data + grid orchestration
    // ---------------------------------------------------------------------------
    const {
        tableData,
        setTableData,
        tableDataRef,
        isMetadataLoading,
        loadTableMetadata,
        data,
        setData,
        setCurrentPage,
        setTotalPages,
        totalRows,
        setTotalRows,
        loading,
        setLoading,
        isLoadingMore,
        sortBy,
        sortOrder,
        setSort,
        handleSort,
        onSearch,
        handleScroll,
        handleCellUpdate,
        handleBulkCellUpdate,
        handleTabularPaste,
        handleRowUpdate,
        handleColumnsChange,
        isRunning,
        runningRowCount,
        pollingColumnIds,
        runColumns: liveRunColumns,
        settledColumnIds,
        settledJobIds,
        registerActiveJobs,
        handlePollTableRows,
        hasProcessorColumns,
        handleCancelJobs: handleCancelJobsFromData,
        appliedSearch,
        getAppliedSearch,
        getAppliedSort,
        refreshTableData,
        liveUpdatesState,
    } = useTableData({
        tableId: typeof tableId === 'string' ? tableId : null,
        isAuthReady,
        pageSize: PAGE_SIZE,
        scrollGuardResetDelayMs: SCROLL_GUARD_RESET_DELAY_MS,
        getFilterForApi,
        getWorkspaceTable,
        getTableRows,
        updateCellValue,
        bulkUpdateCells,
        createRow,
        canEditCells,
        getActiveJobIds,
        gridApiRef,
        onRunFinished: (finished) => onRunFinishedRef.current(finished),
        onCellsStarted: (columnIds) => onCellsStartedRef.current(columnIds),
        onRowsDeleted: (deletedTableId, rowIds) => forgetDeletedRowsRef.current(deletedTableId, rowIds),
        onBulkRowsAdded: (id) => onBulkRowsAddedRef.current(id),
        onInvalidateRunCache: invalidateRunCache,
        summarizeRuns: v3,
    });

    const filteredActiveJobsData = useMemo(() => {
        if (!activeJobsQuery.data) return undefined;
        const settledJobs = new Set(settledJobIds);
        if (settledJobs.size === 0 || !activeJobsQuery.data.jobs) return activeJobsQuery.data;
        return {
            ...activeJobsQuery.data,
            jobs: activeJobsQuery.data.jobs.filter((job) => !job.jobId || !settledJobs.has(job.jobId)),
        };
    }, [activeJobsQuery.data, settledJobIds]);

    useEffect(() => {
        if (!v3 || !activeJobsQuery.isSuccess || activeJobsQuery.isFetching || !filteredActiveJobsData?.jobs?.length) {
            return;
        }
        registerActiveJobs(filteredActiveJobsData.jobs);
    }, [v3, activeJobsQuery.isSuccess, activeJobsQuery.isFetching, filteredActiveJobsData, registerActiveJobs]);

    // A snapshot fetched before a run started would call its new cells interrupted.
    // A refetch counts as loading, and columns with live SSE progress count as active.
    const jobs = useMemo(() => {
        if (activeJobsQuery.isFetching) {
            return { status: 'loading' as const, columnIds: [] as string[] };
        }
        if (activeJobsQuery.isSuccess) {
            const ids = new Set([...activeColumnIds(filteredActiveJobsData), ...pollingColumnIds]);
            return { status: 'success' as const, columnIds: [...ids] };
        }
        if (activeJobsQuery.isError) {
            return { status: 'error' as const, columnIds: [] as string[] };
        }
        return { status: 'loading' as const, columnIds: [] as string[] };
    }, [activeJobsQuery.isFetching, activeJobsQuery.isSuccess, activeJobsQuery.isError, filteredActiveJobsData, pollingColumnIds]);
    // An SSE cell started in a column the snapshot does not know: fetch jobs again.
    const onCellsStartedRef = useRef<(columnIds: string[]) => void>(() => undefined);
    onCellsStartedRef.current = (columnIds) => {
        if (!v3 || jobs.status !== 'success') return;
        if (columnIds.some((id) => !jobs.columnIds.includes(id))) void activeJobsQuery.refetch();
    };

    const handleSearchCommit = useCallback((value: string) => onSearch(value.trim()), [onSearch]);

    const { enqueue: enqueueCsvImport, observeBulkRows } = useCsvImportProgress({
        workspaceId: activeWorkspaceId ?? null,
        workbookId: typeof workbookId === 'string' ? workbookId : null,
        tableId: typeof tableId === 'string' ? tableId : null,
        refresh: () => Promise.all([loadTableMetadata(), refreshTableData()]),
        onImported: () => markGs('import'),
    });
    onBulkRowsAddedRef.current = observeBulkRows;

    // Keep header/table metadata in sync when renamed from the workbook strip.
    useEffect(() => {
        const handler = (event: Event) => {
            const e = event as CustomEvent<{ tableId: string; name: string }>;
            if (!e.detail?.tableId || !e.detail?.name) return;
            if (typeof tableId !== 'string') return;
            if (e.detail.tableId !== tableId) return;
            setTableData((prev) => (prev ? { ...prev, name: e.detail.name } : prev));
        };
        window.addEventListener('texau:table-renamed', handler);
        return () => window.removeEventListener('texau:table-renamed', handler);
    }, [setTableData, tableId]);

    // Reload columns + rows when a column is added to this table from outside the grid (e.g. the
    // guided data-source / enrichment flow reuses the table we're already viewing, so the route
    // doesn't change and metadata wouldn't otherwise refetch).
    useEffect(() => {
        const handler = (event: Event) => {
            const e = event as CustomEvent<{ tableId?: string }>;
            if (typeof tableId !== 'string') return;
            if (e.detail?.tableId && e.detail.tableId !== tableId) return;
            void loadTableMetadata();
            void refreshTableData();
        };
        window.addEventListener('texau:table-refresh', handler);
        return () => window.removeEventListener('texau:table-refresh', handler);
    }, [tableId, loadTableMetadata, refreshTableData]);

    // Open Save-as-Template dialog when triggered from the workbook table tab dropdown.
    useEffect(() => {
        const handler = (event: Event) => {
            const e = event as CustomEvent<{ tableId?: string }>;
            if (typeof tableId !== 'string') return;
            if (e.detail?.tableId && e.detail.tableId !== tableId) return;
            setIsSaveAsTemplateDialogOpen(true);
        };
        window.addEventListener('texau:open-save-template', handler);
        return () => window.removeEventListener('texau:open-save-template', handler);
    }, [tableId]);

    useEffect(() => {
        if (exportTemplateFromUrl !== '1' || tableData === null) return;
        setIsSaveAsTemplateDialogOpen(true);
        const newUrl = new URL(window.location.href);
        newUrl.searchParams.delete('exportTemplate');
        router.replace(newUrl.pathname + newUrl.search);
    }, [exportTemplateFromUrl, tableData, router]);

    // ---------------------------------------------------------------------------
    // Filters (UI state + applying/clearing)
    // ---------------------------------------------------------------------------
    const actualTotalRows =
        totalRows === 0 && data.length > 0
            ? data.length
            : (totalRows ?? tableData?.rowCount ?? data.length);

    const {
        filterConditions,
        setFilterConditions,
        filterOperator,
        setFilterOperator,
        isFilterPopoverOpen,
        pendingFilterConditions,
        pendingFilterOperator,
        isApplyingFilter,
        filterBuilderKey,
        filterBuilderInitialConditions,
        filterBuilderInitialOperator,
        handleFilterChange,
        handleApplyFilter,
        handleClearFilter,
        handleFilterPopoverOpenChange,
        setPendingFilterConditions,
        setPendingFilterOperator,
        setFilteredTotal,
        filteredTotal,
        unfilteredTotal,
        applyConditions,
        cancelPendingFilter,
        isStaleRequest,
    } = useTableFilters({
        tableId: typeof tableId === 'string' ? tableId : null,
        getTableRows,
        pageSize: PAGE_SIZE,
        getAppliedSearch,
        onFilterApplied,
        getAppliedSort,
        transformFilterToApiFormat,
        setData,
        setTotalPages,
        setCurrentPage,
        setLoading,
        totalRows: actualTotalRows,
        setTotalRows,
    });

    // ---------------------------------------------------------------------------
    // Saved views
    // ---------------------------------------------------------------------------
    const { createTableView, updateTableView, deleteTableView } = useTableViewsApi();

    const {
        views,
        setViews,
        activeViewId,
        canSaveNewView,
        isSaveDialogOpen,
        saveDialogMode,
        viewBeingRenamed,
        isSavingView,
        openSaveDialog,
        openRenameDialog,
        closeSaveDialog,
        handleSaveView,
        applyView,
        clearActiveView,
        handleDeleteView,
    } = useTableViews({
        tableId: typeof tableId === 'string' ? tableId : null,
        initialViews: tableData?.views ?? [],
        pageSize: PAGE_SIZE,
        getAppliedSearch,
        onFilterApplied,
        getTableRows,
        createTableView,
        updateTableView,
        deleteTableView,
        filterConditions,
        filterOperator,
        setFilterConditions,
        setFilterOperator,
        setPendingFilterConditions,
        setPendingFilterOperator,
        setFilteredTotal,
        cancelPendingFilter,
        isStaleRequest,
        sortBy,
        sortOrder,
        setSort,
        setData,
        setTotalPages,
        setTotalRows,
        setCurrentPage,
        setLoading,
    });

    // Table metadata already returns `views` inline (no extra fetch) — keep the
    // views list in sync whenever metadata reloads (e.g. after a rename event).
    useEffect(() => {
        if (tableData?.views) setViews(tableData.views);
    }, [tableData?.views, setViews]);

    // Deep link / refresh-safe restore: once the views list has loaded, reapply
    // whichever view the `?view=` URL param names (if any), once. An unknown/stale
    // id (e.g. the view was deleted) just strips the param instead of erroring.
    // Reads `tableData.views` directly (not the `views` hook state above) —
    // `views` is seeded via `useState(initialViews)` on first render, when
    // `tableData` is still null, so it only catches up one render after
    // `tableData` itself becomes non-null via the sync effect above. Reading
    // `tableData.views` avoids that lag: it's populated in the exact same
    // render where `tableData` transitions from null.
    useEffect(() => {
        if (hasRestoredViewFromUrlRef.current) return;
        if (tableData === null) return;
        hasRestoredViewFromUrlRef.current = true;
        if (!viewIdFromUrl) return;

        const matchedView = (tableData.views ?? []).find((v) => v.id === viewIdFromUrl);
        if (matchedView) {
            applyView(matchedView);
        } else {
            const newUrl = new URL(window.location.href);
            newUrl.searchParams.delete('view');
            router.replace(newUrl.pathname + newUrl.search);
        }
    }, [tableData, viewIdFromUrl, applyView, router]);

    // Mirror the currently-applied view into the URL (set on apply, removed once
    // no view is active) so a refresh or a shared link restores the same filter/sort.
    useEffect(() => {
        if (!hasRestoredViewFromUrlRef.current) return;
        if (searchParams.get('view') === activeViewId) return;

        const newUrl = new URL(window.location.href);
        if (activeViewId) {
            newUrl.searchParams.set('view', activeViewId);
        } else {
            newUrl.searchParams.delete('view');
        }
        router.replace(newUrl.pathname + newUrl.search);
    }, [activeViewId, searchParams, router]);

    // ---------------------------------------------------------------------------
    // Effects (preserve order)
    // ---------------------------------------------------------------------------
    const applyShowFailed = useCallback(async (columnId: string) => {
        clearActiveView();
        await applyConditions([{ id: `failed-${columnId}`, columnId, operator: 'failed' }], 'and');
    }, [applyConditions, clearActiveView]);

    useEffect(() => {
        onRunFinishedRef.current = (finished) => {
            if (!v3) return;
            void columnStatsQuery.refetch();
            setFinishedRuns((prev) => [...prev.filter((run) => run.columnId !== finished.columnId), finished]);

        };
    }, [v3, columnStatsQuery.refetch]);

    const warnGate = useCallback(
        (gate: { message: string; action: { label: string; href: string } | null }) => {
            const action = gate.action;
            toast.warning(
                gate.message,
                action
                    ? { duration: SPEND_TOAST_MS, action: { label: action.label, onClick: () => router.push(action.href) } }
                    : { duration: SPEND_TOAST_MS },
            );
        },
        [router],
    );

    // ---------------------------------------------------------------------------
    // Columns (visibility, selection, context menu, bulk actions)
    // ---------------------------------------------------------------------------
    const {
        visibleColumnsCount,
        totalColumnsCount,
        hasHiddenColumns,
        selectedColumnIds,
        setSelectedColumnIds,
        columnContextMenu,
        setColumnContextMenu,
        handleColumnSelect,
        handleColumnContextMenu,
        handleClearSelectedColumns,
        handleToggleSingleColumn,
        handleShowHiddenColumns,
        handleHideAllVisibleColumns,
        handleReorderColumns,
        isHidingColumns,
        isDeleteColumnsModalOpen,
        setIsDeleteColumnsModalOpen,
        isDeletingColumns,
        handleRequestDeleteSelectedColumns,
        handleConfirmDeleteSelectedColumns,
        handleHideSelectedColumns,
    } = useTableColumnOperations({
        isAuthReady,
        tableId: typeof tableId === 'string' ? tableId : null,
        tableColumns: tableData?.columns ?? [],
        tableDataRef,
        setTableData,
        updateColumnsVisibility,
        updateColumn,
        deleteColumnApi,
        deleteWaterfallGroup,
        loadTableMetadata,
    });

    // ---------------------------------------------------------------------------
    // Rows (selection + delete flows)
    // ---------------------------------------------------------------------------
    const {
        selectionStateRef,
        selectedRowCount,
        selectAllActive,
        getSelection,
        runRequestFields,
        fullRefreshVersion,
        forgetDeletedRows,
        handleDeselectRows,
        handleDeleteSelectedRows,
        isDeleteRowsModalOpen,
        setIsDeleteRowsModalOpen,
        isDeletingRows,
        handleConfirmDeleteRows,
    } = useTableRowOperations({
        data,
        totalRows: actualTotalRows,
        tableId: typeof tableId === 'string' ? tableId : null,
        isAuthReady,
        workspaceId: activeWorkspace?.id ?? null,
        deleteRows,
        filter: filterForSelection,
        searchValue: appliedSearch,
        refreshFromPageOne: refreshTableData,
    });
    forgetDeletedRowsRef.current = forgetDeletedRows;

    // ---------------------------------------------------------------------------
    // Enrichment flows (open action picker, column ordering)
    // ---------------------------------------------------------------------------
    const {
        enrichmentDataSemanticType,
        enrichmentColumnOrder,
        enrichmentRequestId,
        handleOpenAddEnrichment,
        openAddEnrichmentFromHeader,
    } = useEnrichmentOperations(() => tableDataRef.current?.columns?.length ?? 0);

    // ---------------------------------------------------------------------------
    // Scheduler flows (create/view/edit + sidebar)
    // ---------------------------------------------------------------------------
    const {
        isSchedulerModalOpen,
        setIsSchedulerModalOpen,
        hasExistingSchedule,
        setHasExistingSchedule,
        isScheduleSidebarOpen,
        setIsScheduleSidebarOpen,
        currentSchedule,
        setCurrentSchedule,
        isEditScheduleModalOpen,
        setIsEditScheduleModalOpen,
        scheduleToEdit,
        setScheduleToEdit,
        handleSetupScheduler: showScheduleEditor,
        handleViewSchedule: showScheduleView,
        handleEditSchedule: showScheduleEdit,
    } = useSchedulerOperations({
        isAuthReady,
        tableId: typeof tableId === 'string' ? tableId : null,
        getSchedulesByTableId,
        getSchedule,
    });

    const closeScheduleEditor = useCallback(() => {
        setIsSchedulerModalOpen(false);
        setIsEditScheduleModalOpen(false);
        setIsScheduleSidebarOpen(false);
    }, [setIsSchedulerModalOpen, setIsEditScheduleModalOpen, setIsScheduleSidebarOpen]);

    const closeActionsSlot = useCallback(() => {
        closeScheduleEditor();
        setIsActionsOpen(false);
        setIsColumnsOpen(false);
        handleFilterPopoverOpenChange(false);
        setInitialDataSourceActionId(null);
        setInitialDataSourcePackageId(null);
        setInitialSourceSubView(null);
        setEditColumnRequest(null);
        setEditWebhookConfigId(null);
        setEditHttpColumnRequest(null);
        setAiColumnRequest(null);
        setHttpColumnCreateRequest(null);
        setCreateFormulaRequest(null);
    }, [handleFilterPopoverOpenChange, closeScheduleEditor]);

    // The one place that opens the Actions panel, so Filters and Columns always close with it.
    const actionPreviewRow = useMemo(
        () => pickPreviewRow(data, new Set((tableData?.columns || []).map((c) => c.id))),
        [data, tableData?.columns],
    );
    const showActionsPanel = useCallback(() => {
        closeScheduleEditor();
        const next = panelsAfterOpen('actions');
        handleFilterPopoverOpenChange(next.filters);
        setIsColumnsOpen(next.columns);
        setIsActionsOpen(next.actions);
    }, [handleFilterPopoverOpenChange, closeScheduleEditor]);

    const leaveEnrichment = useCallback(() => {
        if (enrichmentPanelRef.current === null) {
            return true;
        }
        if (!confirmDiscard(enrichmentDirtyRef.current)) {
            return false;
        }
        enrichmentPanelRef.current = null;
        enrichmentDirtyRef.current = false;
        setEnrichmentPanel(null);
        return true;
    }, []);

    const prepareSchedulePanel = useCallback(() => {
        if (!leaveEnrichment()) return false;
        closeActionsSlot();
        setRowSheet(null);
        return true;
    }, [leaveEnrichment, closeActionsSlot]);

    const handleSetupScheduler = useCallback(() => {
        if (prepareSchedulePanel()) showScheduleEditor();
    }, [prepareSchedulePanel, showScheduleEditor]);

    const handleViewSchedule = useCallback(() => {
        if (prepareSchedulePanel()) void showScheduleView();
    }, [prepareSchedulePanel, showScheduleView]);

    const handleEditSchedule = useCallback(() => {
        if (prepareSchedulePanel()) void showScheduleEdit();
    }, [prepareSchedulePanel, showScheduleEdit]);

    const scrollColumnIntoView = useCallback((columnId: string) => {
        setScrollToColumnId(null);
        setTimeout(() => setScrollToColumnId(columnId), 0);
    }, []);

    const openActions = useCallback((apply: () => void) => {
        if (!leaveEnrichment()) {
            return;
        }
        setRowSheet(null);
        apply();
        showActionsPanel();
    }, [leaveEnrichment, showActionsPanel]);

    const openRowSheet = useCallback((rowId: string, rowIds: string[]) => {
        if (!leaveEnrichment()) {
            return;
        }
        closeActionsSlot();
        setRowSheet({ rowId, rowIds });
    }, [leaveEnrichment, closeActionsSlot]);

    const toggleColumns = useCallback(() => {
        if (isColumnsOpen) {
            setIsColumnsOpen(false);
            return;
        }
        if (!leaveEnrichment()) {
            return;
        }
        closeActionsSlot();
        setRowSheet(null);
        setIsColumnsOpen(panelsAfterOpen('columns').columns);
    }, [isColumnsOpen, leaveEnrichment, closeActionsSlot]);

    // Filters share the right slot with Columns, Actions, enrichment and the row sheet.
    const toggleFilters = useCallback((open: boolean) => {
        if (!open) {
            handleFilterPopoverOpenChange(false);
            return;
        }
        if (!leaveEnrichment()) {
            return;
        }
        closeActionsSlot();
        setRowSheet(null);
        handleFilterPopoverOpenChange(panelsAfterOpen('filters').filters);
    }, [handleFilterPopoverOpenChange, leaveEnrichment, closeActionsSlot]);

    const onActionsOpenChange = useCallback((open: boolean) => {
        if (!open) {
            setIsActionsOpen(false);
            return;
        }
        openActions(() => undefined);
    }, [openActions]);

    // Flag-on Add column opens the enrichment panel. Flag-off keeps the Actions enrichments tab.
    const openEnrichmentInActionsPanel = useCallback((dataSemanticType?: string, columnOrder?: number) => {
        if (!v3) {
            openActions(() => handleOpenAddEnrichment(dataSemanticType, columnOrder));
            return;
        }
        if (enrichmentOpenAction(enrichmentPanelRef.current, { draft: true }) === 'replace' && !leaveEnrichment()) {
            return;
        }
        closeActionsSlot();
        setRowSheet(null);
        enrichmentDirtyRef.current = false;
        const next = { draft: true, dataSemanticType, columnOrder };
        enrichmentPanelRef.current = next;
        setEnrichmentPanel(next);
    }, [v3, handleOpenAddEnrichment, leaveEnrichment, closeActionsSlot, openActions]);

    // Flag-on Edit column opens the enrichment panel and scrolls that column into view.
    const openEditColumnInActionsPanel = useCallback((column: TableColumn) => {
        if (!v3) {
            openActions(() => setEditColumnRequest(column));
            return;
        }
        const next = { columnId: column.id, draft: false };
        if (enrichmentOpenAction(enrichmentPanelRef.current, next) === 'keep') {
            closeActionsSlot();
            setRowSheet(null);
            if (column.isVisible !== false) scrollColumnIntoView(column.id);
            return;
        }
        if (!leaveEnrichment()) {
            return;
        }
        closeActionsSlot();
        setRowSheet(null);
        enrichmentDirtyRef.current = false;
        enrichmentPanelRef.current = next;
        setEnrichmentPanel(next);
        if (column.isVisible !== false) scrollColumnIntoView(column.id);
    }, [v3, leaveEnrichment, closeActionsSlot, scrollColumnIntoView, openActions]);

    const openEditWebhookInActionsPanel = useCallback((webhookConfigId: string) => {
        openActions(() => setEditWebhookConfigId(webhookConfigId));
    }, [openActions]);

    const openEditHttpColumnInActionsPanel = useCallback((column: TableColumn) => {
        openActions(() => setEditHttpColumnRequest(column));
    }, [openActions]);

    const openAiColumnInActionsPanel = useCallback((sampleRowData?: Record<string, unknown>, sampleRowId?: string) => {
        openActions(() => setAiColumnRequest({ sampleRowData, sampleRowId }));
    }, [openActions]);

    const openHttpColumnCreateInActionsPanel = useCallback((columnOrder: number) => {
        openActions(() => setHttpColumnCreateRequest({ columnOrder }));
    }, [openActions]);

    const openCreateFormulaInActionsPanel = useCallback((referenceColumnId: string | null | undefined, columnOrder: number) => {
        openActions(() => setCreateFormulaRequest({ referenceColumnId, columnOrder }));
    }, [openActions]);

    // Clears the one-shot deep-link source request so a later, normal open of the panel
    // doesn't keep forcing the Sources tab into the previously requested sub-view/action.
    const handleActionsPanelClose = closeActionsSlot;

    /**
     * One-shot deep link:
     * Auto-open the ActionsPanel's "Edit Webhook" view for a config id from a
     * URL param (e.g. a link from the webhooks settings page), then strip the
     * param (reload-safe).
     */
    useEffect(() => {
        if (hasAutoOpenedEditWebhookRef.current) return;
        if (!editWebhookIdFromUrl) return;

        hasAutoOpenedEditWebhookRef.current = true;
        if (leaveEnrichment()) {
            setRowSheet(null);
            setEditWebhookConfigId(editWebhookIdFromUrl);
            showActionsPanel();
        }

        const newUrl = new URL(window.location.href);
        newUrl.searchParams.delete('editWebhook');
        router.replace(newUrl.pathname + newUrl.search);
    }, [editWebhookIdFromUrl, router, leaveEnrichment, showActionsPanel]);

    /**
     * One-shot deep link:
     * Auto-open the ActionsPanel's Sources tab (pre-selecting a provider/action) from
     * URL params once, then strip params (reload-safe).
     */
    useEffect(() => {
        if (hasAutoOpenedDataSourceRef.current) return;
        if (openDataSourceFromUrl !== '1') return;
        if (!dataSourceActionIdFromUrl) return;
        // Wait for table metadata to load (tableData is null until fetch completes).
        // Do NOT gate on columns.length — a freshly created table has 0 columns and
        // should still open the panel so the user can add a data source.
        if (tableData === null) return;

        hasAutoOpenedDataSourceRef.current = true;
        if (leaveEnrichment()) {
            setRowSheet(null);
            setInitialDataSourceActionId(dataSourceActionIdFromUrl);
            setInitialDataSourcePackageId(dataSourcePackageIdFromUrl);
            showActionsPanel();
        }

        // Strip query params immediately so reload doesn't reopen the panel
        const newUrl = new URL(window.location.href);
        newUrl.searchParams.delete('openDataSource');
        newUrl.searchParams.delete('dataSourceActionId');
        newUrl.searchParams.delete('dataSourcePackageId');
        router.replace(newUrl.pathname + newUrl.search);
    }, [
        openDataSourceFromUrl,
        dataSourceActionIdFromUrl,
        dataSourcePackageIdFromUrl,
        tableData?.columns,
        router,
        leaveEnrichment,
        showActionsPanel,
    ]);

    // ---------------------------------------------------------------------------
    // Import/export flows
    // ---------------------------------------------------------------------------
    const {
        isImportModalOpen,
        setIsImportModalOpen,
        handleImportFromCsv,
        isCsvExporting,
        csvExportProgress,
        handleExportCsv,
    } = useImportExport({
        isAuthReady,
        tableId: typeof tableId === 'string' ? tableId : null,
        filterConditions,
        filterOperator,
        transformFilterToApiFormat,
        createExport,
        getExportStatus,
        onExported: () => markGs('export'),
    });

    // ---------------------------------------------------------------------------
    // Schedule conflict detection (for run warnings)
    // ---------------------------------------------------------------------------
    const {
        conflictState,
        prepareRun,
        handleRunNow: handleRunNowFromConflict,
        handleCancelRun: handleCancelRunFromConflict,
        handleCloseModal: handleCloseConflictModal,
    } = useScheduleConflict(currentSchedule, tableData?.rowCount);

    // ---------------------------------------------------------------------------
    // Handlers: rows, running, and credits guards
    // ---------------------------------------------------------------------------
    const onAddRowClick = async (count: number = 1, sourceRowId?: string) => {
        if (!count || count < 1 || !tableId || typeof tableId !== 'string') return;
        setIsAddRowLoading(true);
        try {
            const response = await createRow(tableId, count, sourceRowId);
            if (sourceRowId) {
                toast.success('Row duplicated');
                await refreshTableData();
                return;
            }
            const newRows = response.data as unknown as TableRowData[];
            setData(prevData => [...prevData, ...newRows]);
            setTotalRows(prev => prev + newRows.length);
        } catch (error) {
            Sentry.captureException(error);
            toast.error(sourceRowId ? 'Could not duplicate row' : 'Could not add rows');
        } finally {
            setIsAddRowLoading(false);
        }
    };

    // Row selection handler extracted to useTableRowOperations

    const handleCancelJobs = useCallback(async (jobId?: string) => {
        await handleCancelJobsFromData(cancelJobs, jobId);
    }, [cancelJobs, handleCancelJobsFromData]);

    const columnNames = useMemo(() => {
        const names: Record<string, string> = {};
        for (const column of tableData?.columns ?? []) {
            names[column.id] = columnRunName(column);
        }
        return names;
    }, [tableData?.columns]);


    // Helper to check if a row has any data in its columns
    const rowHasData = useCallback((row: TableRowData): boolean => {
        // System fields to exclude from the data check
        const systemFields = ['id', 'createdAt', 'updatedAt', 'tableId'];

        // If we have column definitions, use them; otherwise check all non-system keys
        const columnIds = tableData?.columns?.map(col => col.id) ||
            Object.keys(row).filter(key => !systemFields.includes(key));

        return columnIds.some(colId => {
            const cellValue = row[colId];
            // Check if the cell has a value (handle various formats)
            if (cellValue === null || cellValue === undefined) {
                return false;
            }
            if (typeof cellValue === 'string' && cellValue.trim() === '') {
                return false;
            }
            if (typeof cellValue === 'object' && 'value' in cellValue) {
                const val = (cellValue as { value: unknown }).value;
                if (val === null || val === undefined) {
                    return false;
                }
                if (typeof val === 'string' && val.trim() === '') {
                    return false;
                }
            }
            return true;
        });
    }, [tableData?.columns]);

    /** Shared flow: run rows by IDs (auth, filter empty, runTable, polling). Used by toolbar and context menu. */
    const runRowsByIds = useCallback(
        async (
            rowIds: string[],
            options?: { clearSelection?: 'rows' | 'cells' | 'none' }
        ) => {
            if (!isAuthReady || !tableId || typeof tableId !== 'string') return;
            if (!activeWorkspace?.orgId || !user?.id) return;
            if (rowIds.length === 0) return;

            const loaded = new Map(data.map((row) => [row.id, row]));
            // A manual pick that is not on the loaded page still runs. Only a loaded empty row is skipped.
            const idsToRun = rowIds.filter((id) => {
                const row = loaded.get(id);
                if (!row) return true;
                return rowHasData(row);
            });
            if (idsToRun.length === 0) {
                toast.error('No rows with data to run. Please add data to the selected rows.');
                return;
            }
            const skippedCount = rowIds.length - idsToRun.length;
            if (skippedCount > 0) {
                toast.info(`Skipping ${skippedCount} empty ${skippedCount === 1 ? 'row' : 'rows'}`);
            }

            const gate = await runPrecheck({ rowIds: idsToRun });
            if (gate.mode === 'v3' && !gate.ok) {
                warnGate(gate);
                return;
            }

            const perRowEstimateRaw = tableDataRef.current?.creditCostEstimate ?? tableData?.creditCostEstimate ?? 0;
            const perRowEstimate = typeof perRowEstimateRaw === 'string' ? Number(perRowEstimateRaw) : perRowEstimateRaw;
            const safePerRowEstimate = Number.isFinite(perRowEstimate) ? perRowEstimate : 0;
            const estimatedCost = gate.mode === 'v3' ? 0 : safePerRowEstimate * idsToRun.length;
            const availableCredits = credits?.availableCredits ?? Number.POSITIVE_INFINITY;

            if (billing && gate.mode !== 'v3' && safePerRowEstimate > 0 && availableCredits < safePerRowEstimate) {
                toast.warning(
                    `Not enough credits — 1 row costs ~${safePerRowEstimate} credits but you only have ${Number.isFinite(availableCredits) ? availableCredits : 0}.`
                );
                return;
            }

            const executeRun = async (partialRun: boolean) => {
                if (!activeWorkspace?.orgId || !user?.id) return;
                const runData = {
                    organizationId: activeWorkspace.orgId,
                    userId: user.id,
                    targetType: 'row',
                    rowIds: idsToRun,
                    jobType: 'table_execution',
                    partialRun: partialRun ? true : undefined,
                };
                const response = await runTable(tableId, runData);
                toast.success(`Running ${idsToRun.length} ${idsToRun.length === 1 ? 'row' : 'rows'}...`);
                handlePollTableRows(2000, 'row', idsToRun, runJobIds(response), idsToRun.length);

                const clearMode = options?.clearSelection ?? 'none';
                if (clearMode === 'rows') {
                    handleDeselectRows();
                } else if (clearMode === 'cells' && gridApiRef.current?.clearCellSelection) {
                    gridApiRef.current.clearCellSelection();
                }
            };

            if (billing && gate.mode !== 'v3' && estimatedCost > availableCredits) {
                if (idsToRun.length === 1) {
                    toast.warning(
                        `Not enough credits — this run requires ~${estimatedCost} credit(s), but you only have ${Number.isFinite(availableCredits) ? availableCredits : 0} available.`
                    );
                    return;
                }

                pendingRunRef.current = async () => {
                    await executeRun(true);
                };
                setLowCreditsDialogInfo({
                    estimatedCost,
                    availableCredits: Number.isFinite(availableCredits) ? availableCredits : 0,
                    rowCount: idsToRun.length,
                    perRowEstimate: safePerRowEstimate,
                });
                setIsLowCreditsDialogOpen(true);
                return;
            }
            try {
                await executeRun(false);
            } catch {
                // The request failed before any job was registered, so there is no running
                // state to clear; clearing it all would drop other in-flight runs.
            }
        },
        [
            tableId,
            isAuthReady,
            user,
            activeWorkspace?.orgId,
            data,
            rowHasData,
            credits?.availableCredits,
            tableData?.creditCostEstimate,
            runPrecheck,
            warnGate,
            runTable,
            billing,
            handlePollTableRows,
            handleDeselectRows,
        ]
    );

    const runRowsBySelection = useCallback(
        async (selection: Extract<RowSelection, { mode: 'all' }>, rowCount: number) => {
            if (!isAuthReady || !tableId || typeof tableId !== 'string') return;
            if (!activeWorkspace?.orgId || !user?.id) return;

            const gate = await runPrecheck({ selection });
            if (gate.mode === 'v3' && !gate.ok) {
                warnGate(gate);
                return;
            }

            const resolvedCount =
                gate.mode === 'v3' && gate.estimate ? gate.estimate.willRun : rowCount;
            const perRowEstimateRaw = tableDataRef.current?.creditCostEstimate ?? tableData?.creditCostEstimate ?? 0;
            const perRowEstimate = typeof perRowEstimateRaw === 'string' ? Number(perRowEstimateRaw) : perRowEstimateRaw;
            const safePerRowEstimate = Number.isFinite(perRowEstimate) ? perRowEstimate : 0;
            const estimatedCost = gate.mode === 'v3' ? 0 : safePerRowEstimate * rowCount;
            const availableCredits = credits?.availableCredits ?? Number.POSITIVE_INFINITY;

            if (billing && gate.mode !== 'v3' && safePerRowEstimate > 0 && availableCredits < safePerRowEstimate) {
                toast.warning(
                    `Not enough credits — 1 row costs ~${safePerRowEstimate} credits but you only have ${Number.isFinite(availableCredits) ? availableCredits : 0}.`
                );
                return;
            }

            const executeRun = async (partialRun: boolean) => {
                if (!activeWorkspace?.orgId || !user?.id) return;
                const response = await runTable(tableId, {
                    organizationId: activeWorkspace.orgId,
                    userId: user.id,
                    targetType: 'row',
                    selection,
                    jobType: 'table_execution',
                    partialRun: partialRun ? true : undefined,
                });
                toast.success(`Running ${resolvedCount} ${resolvedCount === 1 ? 'row' : 'rows'}...`);
                handlePollTableRows(2000, 'row', [], runJobIds(response), resolvedCount);
                handleDeselectRows();
            };

            if (billing && gate.mode !== 'v3' && estimatedCost > availableCredits) {
                if (rowCount <= 1) {
                    toast.warning(
                        `Not enough credits — this run requires ~${estimatedCost} credit(s), but you only have ${Number.isFinite(availableCredits) ? availableCredits : 0} available.`
                    );
                    return;
                }

                pendingRunRef.current = async () => {
                    await executeRun(true);
                };
                setLowCreditsDialogInfo({
                    estimatedCost,
                    availableCredits: Number.isFinite(availableCredits) ? availableCredits : 0,
                    rowCount,
                    perRowEstimate: safePerRowEstimate,
                });
                setIsLowCreditsDialogOpen(true);
                return;
            }
            try {
                await executeRun(false);
            } catch {
                // Nothing registered for this request; keep other runs' progress.
            }
        },
        [
            tableId,
            isAuthReady,
            user,
            activeWorkspace?.orgId,
            credits?.availableCredits,
            tableData?.creditCostEstimate,
            runPrecheck,
            warnGate,
            runTable,
            billing,
            handlePollTableRows,
            handleDeselectRows,
        ]
    );

    const handleRunSelectedRows = useCallback(async () => {
        const fields = runRequestFields();
        if (!fields) return;

        // Check for schedule conflict before running
        prepareRun(
            {
                triggerMethod: 'run-rows',
                selectedRowCount: selectedRowCount,
                totalRowCount: actualTotalRows,
            },
            async () => {
                if ('rowIds' in fields) {
                    await runRowsByIds(fields.rowIds, { clearSelection: 'rows' });
                    return;
                }
                if (fields.selection.mode === 'all') {
                    await runRowsBySelection(fields.selection, selectedRowCount);
                }
            }
        );
    }, [runRequestFields, selectedRowCount, runRowsByIds, runRowsBySelection, prepareRun, actualTotalRows]);

    const handleRunTable = useCallback(async () => {
        if (!isAuthReady || !tableId || typeof tableId !== 'string') return;
        if (!activeWorkspace?.orgId || !user?.id) return;

        // Check for schedule conflict before running
        prepareRun(
            {
                triggerMethod: 'run-table',
                selectedRowCount: actualTotalRows,
                totalRowCount: actualTotalRows,
            },
            async () => {
                try {
                    const matching = tableRunSelection(filterForSelection, appliedSearch);
                    if (matching?.mode === 'all') {
                        await runRowsBySelection(matching, actualTotalRows);
                        return;
                    }
                    const gate = await runPrecheck({});
                    if (gate.mode === 'v3' && !gate.ok) {
                        warnGate(gate);
                        return;
                    }
                    const runData = {
                        organizationId: activeWorkspace.orgId,
                        userId: user.id,
                        targetType: 'table',
                        jobType: 'table_execution',
                    };
                    const response = await runTable(tableId, runData);
                    toast.success('Running table…');
                    handlePollTableRows(2000, 'table', [], runJobIds(response), actualTotalRows);
                } catch (error) {
                    // No job was registered for this request; keep other runs' progress.
                    handleError(error);
                    Sentry.captureException(error);
                }
            }
        );
    }, [isAuthReady, tableId, user, activeWorkspace?.orgId, runPrecheck, warnGate, runTable, handlePollTableRows, prepareRun, actualTotalRows, filterForSelection, appliedSearch, runRowsBySelection]);

    const [runPopoverOpen, setRunPopoverOpen] = useState(false);
    const [runPopoverColumnId, setRunPopoverColumnId] = useState<string | undefined>();
    const [runPopoverScope, setRunPopoverScope] = useState<RunScope | undefined>();
    const openRunPopover = useCallback((columnId?: string, initialScope?: RunScope) => {
        setRunPopoverColumnId(columnId);
        setRunPopoverScope(initialScope);
        setRunPopoverOpen(true);
    }, []);
    const onRunPopoverOpenChange = useCallback((open: boolean) => {
        setRunPopoverOpen(open);
        if (!open) {
            setRunPopoverColumnId(undefined);
            setRunPopoverScope(undefined);
        }
    }, []);
    const previousRunScope = useRef({ selected: selectedRowCount > 0, filter: filterForSelection, search: appliedSearch });
    useLayoutEffect(() => {
        const previous = previousRunScope.current;
        if ((previous.selected && selectedRowCount === 0) || previous.filter !== filterForSelection || previous.search !== appliedSearch) {
            onRunPopoverOpenChange(false);
        }
        previousRunScope.current = { selected: selectedRowCount > 0, filter: filterForSelection, search: appliedSearch };
    }, [selectedRowCount, filterForSelection, appliedSearch, onRunPopoverOpenChange]);
    const runColumns = useMemo(
        () => runPopoverColumns(tableData?.columns ?? []),
        [tableData?.columns]
    );
    const confirmRun = useCallback(
        (execute: () => void) => {
            prepareRun(
                {
                    triggerMethod: 'run-table',
                    selectedRowCount: selectedRowCount > 0 ? selectedRowCount : actualTotalRows,
                    totalRowCount: actualTotalRows,
                },
                execute
            );
        },
        [prepareRun, selectedRowCount, actualTotalRows]
    );
    const onRan = useCallback(
        (columnIds: string[], jobId: string | string[] | undefined, willRun: number) => {
            const hasJob = Array.isArray(jobId) ? jobId.length > 0 : Boolean(jobId);
            const targetType =
                hasJob ? 'jobColumn' : columnIds.length === 1 ? 'column' : 'table';
            handlePollTableRows(2000, targetType, columnIds, jobId, willRun);
            markGs('run');
            toast.success('Running…');
        },
        [handlePollTableRows, markGs]
    );

    const [retryQuote, setRetryQuote] = useState<{ columnId: string; estimate: RunEstimate } | null>(null);
    const [retryPending, setRetryPending] = useState(false);
    const retryFailedRun = useCallback(async (columnId: string) => {
        const gate = await runPrecheck({ columnIds: [columnId], statusIn: ['failed'] });
        if (gate.mode === 'v3' && !gate.ok) {
            warnGate(gate);
            return;
        }
        const estimate = gate.mode === 'v3' ? gate.estimate : null;
        if (!estimate) {
            toast.error('The retry count and cost are unavailable. Open the column to retry specific rows.');
            return;
        }
        if (estimate.willRun === 0) {
            toast.info('There are no failed cells to retry in this column.');
            return;
        }
        setRetryQuote({ columnId, estimate });
    }, [runPrecheck, warnGate]);

    const confirmRetry = async () => {
        if (!retryQuote || retryPending || typeof tableId !== 'string' || !user?.id || !activeWorkspace?.orgId) return;
        const { columnId, estimate } = retryQuote;
        setRetryPending(true);
        try {
            const response = await runTable(tableId, {
                organizationId: activeWorkspace.orgId,
                userId: user.id,
                targetType: 'column',
                columnIds: [columnId],
                jobType: 'table_execution',
                statusIn: ['failed'],
            });
            setFinishedRuns((prev) => prev.filter((run) => run.columnId !== columnId));
            setRetryQuote(null);
            onRan([columnId], runJobIds(response), estimate.willRun);
        } catch (error) {
            handleError(error);
        } finally {
            setRetryPending(false);
        }
    };

    const mergedRunColumns = useMemo(() => {
        if (!filteredActiveJobsData) return liveRunColumns;
        const seen = new Set(liveRunColumns.map((column) => column.columnId));
        const settled = new Set(settledColumnIds);
        const restored = activeColumnIds(filteredActiveJobsData)
            .filter((columnId) => !seen.has(columnId) && !settled.has(columnId))
            .map((columnId) => ({
                columnId,
                name: columnNames[columnId] ?? columnRunName(undefined),
                jobId: activeJobId(filteredActiveJobsData, columnId),
                ...(restoredProgress(filteredActiveJobsData, columnId) ?? { done: 0, total: 0 }),
            }));
        return [...liveRunColumns, ...restored];
    }, [filteredActiveJobsData, liveRunColumns, settledColumnIds, columnNames]);

    const runProgress = useMemo(() => {
        const hosted = billing;
        return {
            columns: mergedRunColumns,
            names: columnNames,
            onStop: (jobId?: string) => { void handleCancelJobs(jobId); },
            jobs,
            settledIds: settledColumnIds,
            settledJobIds,
            onRegisterActiveJobs: registerActiveJobs,
            hosted,
            reconnecting: liveUpdatesState !== 'connected',
            finished: finishedRuns.map((run) => ({ run, link: runEndNotice(run, hosted, pricing, creditsExit).link })),
            onRetry: (columnId: string) => { void retryFailedRun(columnId); },
            onShowFailed: (columnId: string) => { void applyShowFailed(columnId); },
            onDismiss: () => setFinishedRuns([]),
        };
    }, [mergedRunColumns, columnNames, handleCancelJobs, jobs, settledColumnIds, settledJobIds, registerActiveJobs, billing, liveUpdatesState, pricing, creditsExit, finishedRuns, retryFailedRun, applyShowFailed]);

    const runnableSelectedColumnIds = useMemo(() => {
        const cols = tableData?.columns ?? [];
        const existingIds = new Set(cols.map((c) => c.id));
        return cols
            .filter((col) => {
                if (!selectedColumnIds.has(col.id)) return false;
                const colType = col.columnType || col.type;
                const isWaterfallChild = Boolean(col.parentColumnId && (col.waterfallGroupId ?? col.waterfallGroup?.id));
                if (isWaterfallChild) return false;
                if (hasBrokenInputMapping(col, existingIds)) return false;
                return colType === 'processor' || colType === 'derived' || colType === 'out';
            })
            .map((col) => col.id);
    }, [selectedColumnIds, tableData?.columns]);

    /** One run at a time: parallel runs share one low-credits prompt and can 409. */
    const runSelectedColumns = useCallback(
        async (onlyEmpty: boolean) => {
            const byId = new Map((tableData?.columns ?? []).map((c) => [c.id, c]));
            const columns = runnableSelectedColumnIds.flatMap((id) => byId.get(id) ?? []);
            const started = await runColumnsInOrder(columns, async (id) =>
                runColumnRef.current?.('all', id, { onlyEmpty })
            );
            if (started.length < columns.length) {
                toast.info('Some selected columns were not started: a run needs confirmation, failed, or an earlier auto-trigger column already covers it.');
            }
        },
        [runnableSelectedColumnIds, tableData?.columns]
    );

    /** Run specific rows by ID (from context menu when cells are highlighted). */
    const handleRunRows = useCallback(
        async (rowIds: string[]) => {
            // Check for schedule conflict before running
            prepareRun(
                {
                    triggerMethod: 'run-rows',
                    selectedRowCount: rowIds.length,
                    totalRowCount: actualTotalRows,
                },
                async () => {
                    await runRowsByIds(rowIds, { clearSelection: 'cells' });
                }
            );
        },
        [runRowsByIds, prepareRun, actualTotalRows]
    );

    const handleConfirmPartialRun = useCallback(async () => {
        try {
            await pendingRunRef.current?.();
        } finally {
            pendingRunRef.current = null;
            setLowCreditsDialogInfo(null);
            setIsLowCreditsDialogOpen(false);
        }
    }, []);

    /** Handle "Run Now & Cancel Schedule" - delete the schedule and run */
    const handleRunNowAndCancelSchedule = useCallback(async () => {
        if (!currentSchedule || !tableId || typeof tableId !== 'string') return;

        try {
            // Delete the schedule
            await deleteSchedule(currentSchedule.id);

            // Update schedule state
            setHasExistingSchedule(false);
            setCurrentSchedule(null);

            // Execute the pending run
            // Note: Don't show toast here - the pending run handler will show appropriate message
            // to avoid duplicate/incorrect notifications
            handleRunNowFromConflict();
        } catch (error) {
            handleError(error);
            Sentry.captureException(error);
        }
    }, [currentSchedule, tableId, deleteSchedule, setHasExistingSchedule, setCurrentSchedule, handleRunNowFromConflict]);

    // Delete selected rows flow extracted to useTableRowOperations

    // Guided Setup "crm" deep link (?guidedOpen=crm): jump straight to the ActionsPanel.
    const handleOpenDataSource = useCallback(() => {
        if (!leaveEnrichment()) {
            return;
        }
        setRowSheet(null);
        setSourcesRequestId((n) => n + 1);
        showActionsPanel();
    }, [leaveEnrichment, showActionsPanel]);

    const leadSearchColumn = useMemo(
        () => findLeadSearchDatasourceColumn(tableData?.columns),
        [tableData?.columns]
    );
    const currentLeadSearchLimit = useMemo(
        () => (leadSearchColumn ? getDatasourceLimit(leadSearchColumn) : 0),
        [leadSearchColumn]
    );
    const isLoadMoreLeadsAtMax = currentLeadSearchLimit >= LEAD_SEARCH_MAX_LIMIT;
    const [isLoadingMoreLeads, setIsLoadingMoreLeads] = useState(false);

    const handleLoadMoreLeads = useCallback(async () => {
        if (!isAuthReady || !tableId || typeof tableId !== 'string' || !leadSearchColumn) return;
        if (isLoadingMoreLeads || isRunning || isLoadMoreLeadsAtMax) return;

        const orgId = activeWorkspace?.orgId;
        const userId = user?.id;
        if (!orgId || !userId) {
            toast.error('Unable to load more leads: workspace session not ready.');
            return;
        }

        const nextLimit = getNextLeadSearchLimit(currentLeadSearchLimit, actualTotalRows);
        const updatedConfig = buildLoadMoreDatasourceConfig(leadSearchColumn, nextLimit);

        setIsLoadingMoreLeads(true);
        try {
            await updateColumn(tableId, leadSearchColumn.id, {
                datasourceConfig: updatedConfig,
            });
            const runResponse = await runTable(tableId, {
                organizationId: orgId,
                userId,
                targetType: 'column',
                columnIds: [leadSearchColumn.id],
                jobType: 'table_execution',
            });
            const jobIds = runJobIds(runResponse);
            if (jobIds.length > 0) {
                handlePollTableRows(2000, 'jobColumn', [leadSearchColumn.id], jobIds);
            }
            toast.success(`Loading up to ${nextLimit} leads...`);
            await loadTableMetadata();
        } catch (error) {
            handleError(error);
            Sentry.captureException(error);
        } finally {
            setIsLoadingMoreLeads(false);
        }
    }, [
        isAuthReady,
        tableId,
        leadSearchColumn,
        isLoadingMoreLeads,
        isRunning,
        isLoadMoreLeadsAtMax,
        user,
        activeWorkspace?.orgId,
        currentLeadSearchLimit,
        actualTotalRows,
        updateColumn,
        runTable,
        handlePollTableRows,
        loadTableMetadata,
    ]);

    /**
     * Called after creating or editing a webhook.
     *
     * @remarks
     * Refreshes columns first (metadata) and then refetches page 1 of rows while preserving
     * current search, sort, and advanced filter state.
     */
    const handleWebhookCreated = useCallback(async () => {
        // Refetch table metadata (columns) and table rows in background
        if (!isAuthReady || !tableId || typeof tableId !== 'string') return;

        try {
            // Refetch columns/metadata
            await Promise.all([loadTableMetadata(), refreshTableData()]);
        } catch (error) {
            Sentry.captureException(error);
        }
    }, [isAuthReady, tableId, loadTableMetadata, refreshTableData]);
    const handleSaveAsTemplate = useCallback(() => {
        setIsSaveAsTemplateDialogOpen(true);
    }, []);

    // Column operations extracted to useTableColumnOperations

    const handleSaveTemplate = useCallback(
        async (templateData: {
            templateName: string;
            description?: string;
            category?: string;
            tags?: string[];
            useCase?: string;
            targetPersona?: {
                goals?: string;
                roles?: string[];
                industry?: string;
            };
        }) => {
            if (!tableId || typeof tableId !== 'string') {
                throw new Error('Table ID is missing. Please refresh the page and try again.');
            }
            if (!isAuthReady) {
                throw new Error('Authentication is not ready. Please wait a moment and try again.');
            }
            if (!activeWorkspace?.id) {
                throw new Error('Workspace information is missing. Please refresh the page and try again.');
            }
            const workspaceId = activeWorkspace.id;
            try {
                await saveTableAsTemplate(tableId, {
                    ...templateData,
                    workspaceId,
                });
            } catch (error) {
                Sentry.captureException(error);
                // Re-throw to allow dialog component to handle user-facing error message
                throw error;
            }
        },
        [tableId, isAuthReady, activeWorkspace?.id, saveTableAsTemplate]
    );

    // Column selection + context menu + delete flows extracted to useTableColumnOperations

    /**
     * Queues CSV imports from the grid and refreshes the table.
     *
     * @remarks
     * Metadata is refreshed so newly created columns appear. Row updates are delivered via SSE.
     */
    const handleImportComplete = useCallback(async (importRequest: Omit<ImportCreateRequest, 'workspaceId'>): Promise<void> => {
        if (!isAuthReady) return;
        try {
            await enqueueCsvImport(importRequest.targetTableId, () => createImport(importRequest));
        } catch (error) {
            Sentry.captureException(error);
            handleError(error);
            throw error;
        }
    }, [isAuthReady, enqueueCsvImport, createImport]);

    /**
     * Persist edits made in the scheduler edit modal.
     *
     * @remarks
     * Handles the differences between once vs interval mode, including optional time windows,
     * and converts wall-clock inputs back to UTC for the backend.
     */
    const handleSaveEditedSchedule = useCallback(async (data: any) => {
        if (!scheduleToEdit) return;

        try {
            const isOnceMode = data.mode === 'once';
            const timezone = data.timezone || DEFAULT_TIMEZONE;

            const updateData: any = {
                name: data.name,
                mode: data.mode,
                userTimezone: data.userTimezone || timezone, // Use timezone if userTimezone not provided
            };

            if (isOnceMode && data.startDate && data.startTime) {
                // For once mode, only send scheduledAt
                updateData.scheduledAt = convertWallClockToUTCReliable(data.startDate, data.startTime, timezone);
            } else if (!isOnceMode) {
                // For interval mode, send cronExpression and optionally startDate/endDate
                updateData.cronExpression = data.cronExpression;

                const { startDate, endDate } = scheduleDateRange(data, timezone);
                if (startDate) updateData.startDate = startDate;
                if (endDate) updateData.endDate = endDate;
                else updateData.clearEndDate = true;
            }

            if (data.filter) {
                updateData.filter = data.filter;
            }

            await updateSchedule(scheduleToEdit.id, updateData);

            // Refresh schedule data
            if (tableId && typeof tableId === 'string') {
                const schedules = await getSchedulesByTableId(tableId);
                setCurrentSchedule(schedules[0] || null);
            }

            toast.success('Schedule updated successfully');
            setIsEditScheduleModalOpen(false);
        } catch (error) {
            handleError(error);
        }
    }, [scheduleToEdit, updateSchedule, getSchedulesByTableId, tableId]);

    /** Update table name/description and mirror changes locally for instant UI feedback. */
    const handleUpdateTable = useCallback(async (name: string, description: string) => {
        if (!workbookId || typeof workbookId !== 'string') {
            return;
        }
        try {
            await updateWorkbook(workbookId, { name, description });
            dispatch(setActiveWorkbookName(name));
            dispatch(setActiveWorkbookDescription(description));
            toast.success('Workbook updated successfully');
        } catch (_err) {
            throw _err;
        }
    }, [workbookId, updateWorkbook, dispatch]);

    /**
     * Header stability guard.
     *
     * @remarks
     * Setting header content via `HeaderContext` triggers a rerender of the provider, which
     * rerenders this page. If the header `ReactNode` changes identity each render (even when
     * the content is same), it can create an update loop.
     *
     * We therefore key header updates off stable primitive inputs only.
     */
    // Always use the calculated selectedRowCount which correctly accounts for
    // both manual selections and deselections when selectAllActive is true
    const headerSelectedRowCount = selectedRowCount;

    const hasBrokenMappings = useMemo(
        () => getBrokenMappingColumnNames(tableData?.columns ?? []).length > 0,
        [tableData?.columns]
    );

    const headerKey = useMemo(
        () =>
            JSON.stringify({
                workbookName: activeWorkbookName ?? null,
                workbookDescription: activeWorkbookDescription ?? null,
                tableName: tableData?.name ?? null,
                tableDescription: tableData?.description ?? null,
                creditCostEstimate: tableData?.creditCostEstimate ?? null,
                selectedRowCount: headerSelectedRowCount,
                runningRowCount,
                isRunning,
                hasProcessorColumns,
                hasExistingSchedule,
                hasHiddenColumns,
                isCsvExporting,
                rowCount: actualTotalRows,
                hasBrokenMappings,
            }),
        [
            activeWorkbookName,
            activeWorkbookDescription,
            tableData?.name,
            tableData?.description,
            tableData?.creditCostEstimate,
            headerSelectedRowCount,
            runningRowCount,
            isRunning,
            hasProcessorColumns,
            hasExistingSchedule,
            hasHiddenColumns,
            isCsvExporting,
            actualTotalRows,
            hasBrokenMappings,
        ]
    );

    useEffect(() => {
        setCustomHeader(
            <TableHeader
                tableName={tableData?.name}
                workbookId={typeof workbookId === 'string' ? workbookId : undefined}
                workbookName={activeWorkbookName ?? undefined}
                workbookDescription={activeWorkbookDescription}
                onUpdateTable={handleUpdateTable}
                creditsDisplay={
                    billing ? (
                    <div className="mr-3">
                        <CreditsDisplay />
                    </div>
                    ) : null
                }
            />
        );
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [headerKey, setCustomHeader, billing]);

    useEffect(() => () => setCustomHeader(null), [setCustomHeader]);

    /**
     * Guided Setup deep link.
     *
     * After the (blocking) Guided Setup panel creates a table, it routes here with
     * `?guidedOpen=<option>`; we open the matching fill flow once, then strip the param
     * (reload-safe, same pattern as the DataSource deep link). CSV / CRM / Webhook modals
     * live in this file; "empty" simply lands on the blank table. ("copy" is handled entirely
     * in the workbook layout, since it creates its own table.)
     */
    useEffect(() => {
        if (hasHandledGuidedOpenRef.current) return;
        if (!guidedOpenFromUrl) return;
        // Wait for metadata so the flows have table context (0-column tables are fine).
        if (tableData === null) return;

        hasHandledGuidedOpenRef.current = true;

        switch (guidedOpenFromUrl) {
            case 'csv':
                setIsImportModalOpen(true);
                break;
            case 'crm':
                handleOpenDataSource();
                break;
            case 'lead-search':
                if (leaveEnrichment()) {
                    setRowSheet(null);
                    setInitialDataSourceActionId(LEAD_SEARCH_ACTION_ID);
                    setSourcesRequestId((n) => n + 1);
                    showActionsPanel();
                }
                break;
            case 'schedule':
                handleSetupScheduler();
                break;
            case 'webhook':
                // Guided Setup jumps straight to the ActionsPanel's Sources tab, incoming-webhook
                // sub-view (the same in-panel flow the regular "add webhook" source item uses).
                if (leaveEnrichment()) {
                    setRowSheet(null);
                    setInitialSourceSubView('webhook-incoming');
                    showActionsPanel();
                }
                break;
            default:
                break;
        }

        const newUrl = new URL(window.location.href);
        newUrl.searchParams.delete('guidedOpen');
        router.replace(newUrl.pathname + newUrl.search);
    }, [
        guidedOpenFromUrl,
        tableData,
        setIsImportModalOpen,
        handleOpenDataSource,
        router,
        leaveEnrichment,
        showActionsPanel,
        handleSetupScheduler,
    ]);

    /**
     * Running-column deep link (from Guided Setup CRM / Lead Search):
     * the data-source column's run was started before we navigated here. Register it for polling
     * once, so the grid shows the running loader and refreshes on completion (mirrors an in-table
     * run), then strip the params (reload-safe).
     */
    useEffect(() => {
        if (hasHandledRunColumnRef.current) return;
        if (!runColumnIdFromUrl || !runJobIdFromUrl) return;
        // Wait for metadata so the column exists before we flag it as running.
        if (tableData === null) return;

        hasHandledRunColumnRef.current = true;
        handlePollTableRows(2000, 'jobColumn', [runColumnIdFromUrl], runJobIdFromUrl.split(','));

        const newUrl = new URL(window.location.href);
        newUrl.searchParams.delete('runColumnId');
        newUrl.searchParams.delete('runJobId');
        router.replace(newUrl.pathname + newUrl.search);
    }, [runColumnIdFromUrl, runJobIdFromUrl, tableData, handlePollTableRows, router]);

    const prospectDetailTableContextValue = useMemo(
        () => ({
            state: {
                searchValue,
                isFilterPopoverOpen,
                filterConditions,
                pendingFilterConditions,
                pendingFilterOperator,
                filterOperator,
                filterBuilderKey,
                filterBuilderInitialConditions,
                filterBuilderInitialOperator,
                isApplyingFilter,
                filteredTotal,
                unfilteredTotal: unfilteredRowTotal(unfilteredTotal, tableData?.rowCount),
                tableColumns: tableData?.columns || [],
                tableId: (tableId as string) ?? '',
                isColumnsOpen,
                visibleColumnsCount,
                totalColumnsCount,
                isCsvExporting,
                csvExportProgress,
                views,
                activeViewId,
                canSaveNewView,
                canManageViews: canEditCells,
                isSaveDialogOpen,
                saveDialogMode,
                viewBeingRenamed,
                isSavingView,
            },
            actions: {
                onSearchValueChange: setSearchValue,
                onSearch: handleSearchCommit,
                onFilterPopoverOpenChange: toggleFilters,
                onFilterChange: resetViewThen(clearActiveView, handleFilterChange),
                onApplyFilter: handleApplyFilter,
                onApplyConditions: applyConditions,
                onClearFilter: resetViewThen(clearActiveView, handleClearFilter),
                onToggleColumns: toggleColumns,
                onApplyView: applyView,
                onClearActiveView: clearActiveView,
                onOpenSaveViewDialog: openSaveDialog,
                onOpenRenameViewDialog: openRenameDialog,
                onCloseSaveViewDialog: closeSaveDialog,
                onSaveView: handleSaveView,
                onDeleteView: handleDeleteView,
            },
        }),
        [
            searchValue,
            isFilterPopoverOpen,
            filterConditions,
            pendingFilterConditions,
            pendingFilterOperator,
            filterOperator,
            filterBuilderKey,
            filterBuilderInitialConditions,
            filterBuilderInitialOperator,
            isApplyingFilter,
            tableData?.columns,
            tableId,
            isColumnsOpen,
            visibleColumnsCount,
            totalColumnsCount,
            isCsvExporting,
            csvExportProgress,
            views,
            activeViewId,
            canSaveNewView,
            canEditCells,
            isSaveDialogOpen,
            saveDialogMode,
            viewBeingRenamed,
            isSavingView,
            handleSearchCommit,
            toggleFilters,
            handleFilterChange,
            handleApplyFilter,
            applyConditions,
            filteredTotal,
            unfilteredTotal,
            tableData?.rowCount,
            handleClearFilter,
            toggleColumns,
            applyView,
            clearActiveView,
            openSaveDialog,
            openRenameDialog,
            closeSaveDialog,
            handleSaveView,
            handleDeleteView,
        ]
    );

    const viewId = useId();
    const tableTabRef = useRef<HTMLButtonElement>(null);
    const workflowEnabled = v3 && Boolean(tableIdString) && tableData?.id === tableIdString;
    const hasEditingGridCell = useCallback(() => Boolean(gridApiRef.current?.getEditingCells().length), []);
    const notifyInlineEdit = useCallback(() => toast.info('Finish or cancel the current edit, then open Workflow.'), []);
    const workflow = useWorkflowNavigation({
        enabled: workflowEnabled,
        tableId: tableIdString,
        columns: tableData?.id === tableIdString ? tableData.columns : [],
        canEditCells,
        canEditWebhook: Boolean(activeWorkspace?.id) && can('admin'),
        scrollColumnIntoView,
        openSettings: (columnId, action) => {
            if ((action === 'editFormulaColumn' || action === 'editWaterfallColumn') && !leaveEnrichment()) return;
            workflowSettingsRef.current?.(columnId, action);
        },
        prepareGridColumn: id => prepareWorkflowColumn(gridApiRef.current, id),
        notifyHiddenColumn: () => toast.info('This column is hidden. Use Columns in the table toolbar to show it.'),
        notifyUnavailableColumn: () => toast.info('This column is unavailable in the table grid.'),
        hasEditingGridCell,
        notifyInlineEdit,
    });

    const [tableFrame, setTableFrame] = useState<HTMLDivElement | null>(null);
    const [formulaReferenceDock, setFormulaReferenceDock] = useState<HTMLDivElement | null>(null);
    const workflowGridRef = workflow.gridProps.ref;
    const setWorkbookFrame = useCallback((frame: HTMLDivElement | null) => {
        workflowGridRef.current = frame;
        setTableFrame(frame);
    }, [workflowGridRef]);
    const panelTrigger = useRef<HTMLElement | null>(null);
    const panelClose = useRef<HTMLButtonElement | null>(null);
    const importTrigger = useRef<HTMLElement | null>(null);
    const openCsvImport = () => {
        importTrigger.current = panelTrigger.current;
        setIsImportModalOpen(true);
    };

    const capturePanelFocusReturn = useCallback(() => {
        const trigger = panelTrigger.current;
        const rowId = trigger?.closest('[row-id]')?.getAttribute('row-id');
        const label = trigger?.getAttribute('aria-label');
        return () => {
            if (!tableFrame?.isConnected || document.activeElement?.closest('[role="dialog"], [role="alertdialog"]')) return;
            // AG Grid may recreate the row button while the panel is open.
            const replacement = rowId && label
                ? tableFrame.querySelector<HTMLElement>(`[row-id="${CSS.escape(rowId)}"] [aria-label="${CSS.escape(label)}"]`)
                : null;
            const fallback = tableFrame.querySelector<HTMLElement>('[aria-label="More table tools"]');
            const original = trigger?.getClientRects().length ? trigger : replacement;
            if (original?.getClientRects().length) {
                original.focus({ preventScroll: true });
                return;
            }
            fallback?.focus({ preventScroll: true });
            // The toolbar's ResizeObserver can restore the trigger after the panel unmounts.
            requestAnimationFrame(() => {
                if ((document.activeElement === fallback || document.activeElement === document.body) && trigger?.getClientRects().length) {
                    trigger.focus({ preventScroll: true });
                }
            });
        };
    }, [tableFrame]);

    // Use the shared TableSkeleton for the initial load so it's visually consistent with the
    // Guided Setup skeleton — creating a table transitions skeleton → table with nothing in between.
    const loadingView = (
        <>
            <TableSkeleton />
            <span className="sr-only">Please wait while we fetch your data.</span>
        </>
    );

    if (!tableId || typeof tableId !== 'string') {
        return loadingView;
    }

    // `loading` is used for table rows fetching (search/sort/filter/initial load).
    // Keep metadata fetch separate (`isMetadataLoading`) so we don't briefly render an empty grid.
    // Only before the first metadata load: a later reload on an empty table must not unmount the
    // open Actions panel (creating a webhook there reset it and hid the new webhook URL).
    if ((loading || isMetadataLoading) && data.length === 0 && tableData?.id !== tableId) {
        return loadingView;
    }

    const tableContent =
        <SearchHighlightContext.Provider value={appliedSearch}>
        <AgColumnsWithModal
            gridApiRef={gridApiRef}
            fitColumnsRef={fitColumnsRef}
            runColumnRef={runColumnRef}
            columns={tableData?.columns || []}
            tableId={tableId}
            data={data}
            tableRowCount={actualTotalRows}
            fillRowCount={unfilteredRowTotal(unfilteredTotal, tableData?.rowCount)}
            hasProcessorColumns={hasProcessorColumns}
            scrollToColumnId={scrollToColumnId}
            onScrollToColumn={scrollColumnIntoView}
            rowHeightPx={density}
            pollingColumnIds={pollingColumnIds}
            onCellUpdate={handleCellUpdate}
            onToggleManualOverride={canEditCells ? async (rowId, columnId, locked) => {
                if (typeof tableId !== 'string') return;
                try {
                    await updateCellValue(tableId, rowId, columnId, undefined, {
                        isManualOverride: locked,
                    });
                    setData((prev) =>
                        prev.map((r) => {
                            if (r.id !== rowId) return r;
                            const existing = r[columnId];
                            const nextCell =
                                existing && typeof existing === 'object'
                                    ? { ...existing, isManualOverride: locked }
                                    : { value: existing ?? null, status: 'completed', isManualOverride: locked };
                            return { ...r, [columnId]: nextCell };
                        })
                    );
                    toast.success(locked ? 'Cell locked (manual override)' : 'Cell unlocked');
                } catch (err) {
                    toast.error(err instanceof Error ? err.message : 'Failed to update cell lock');
                }
            } : undefined}
            onBulkCellUpdate={handleBulkCellUpdate}
            onTabularPaste={handleTabularPaste}
            onRowUpdate={handleRowUpdate}
            onColumnsChange={handleColumnsChange}
            onColumnsRefetch={loadTableMetadata}
            onPollTableRows={handlePollTableRows}
            onInvalidateRunCache={invalidateRunCache}
            selectionStateRef={selectionStateRef}
            fullRefreshVersion={fullRefreshVersion}
            onScroll={handleScroll}
            onOpenAddEnrichment={openEnrichmentInActionsPanel}
            onOpenEditColumn={openEditColumnInActionsPanel}
            onTraceInWorkflow={workflowEnabled ? workflow.openWorkflow : undefined}
            workflowSettingsRef={workflowSettingsRef}
            onOpenEditWebhook={openEditWebhookInActionsPanel}
            onOpenEditHttpColumn={openEditHttpColumnInActionsPanel}
            onOpenAiColumn={openAiColumnInActionsPanel}
            onOpenHttpColumnCreate={openHttpColumnCreateInActionsPanel}
            onOpenCreateFormula={openCreateFormulaInActionsPanel}
            selectedRowCount={selectedRowCount}
            isRunning={isRunning}
            isPolling={isRunning}
            creditCostEstimate={tableData?.creditCostEstimate}
            onRunSelectedRows={handleRunSelectedRows}
            onRunRows={handleRunRows}
            onCancelJobs={handleCancelJobs}
            canEditCells={canEditCells}
            onSort={handleSort}
            sortBy={sortBy}
            sortOrder={sortOrder}
            selectedColumnIds={selectedColumnIds}
            onColumnSelect={handleColumnSelect}
            onColumnContextMenu={handleColumnContextMenu}
            onClearSelectedColumns={handleClearSelectedColumns}
            isAddRowLoading={isAddRowLoading}
            onAddRowClick={onAddRowClick}
            onImportCsv={openCsvImport}
            onLoadMoreLeads={leadSearchColumn && canEditCells ? handleLoadMoreLeads : undefined}
            isLoadingMoreLeads={isLoadingMoreLeads || (Boolean(leadSearchColumn) && isRunning)}
            isLoadMoreLeadsAtMax={isLoadMoreLeadsAtMax}
            emptyState={
                canEditCells && searchValue === '' && filterConditions.length === 0 ? (
                    <TableEmptyState
                        onImportCsv={openCsvImport}
                        onAddBlankRows={() => onAddRowClick(10)}
                        onFindPeople={handleOpenDataSource}
                    />
                ) : undefined
            }
            isLoadingMore={isLoadingMore}
            onOpenRunPopover={openRunPopover}
            onOpenRow={openRowSheet}
        />
        </SearchHighlightContext.Provider>;

    const enrichmentSlot = v3 ? enrichmentPanel : null;
    const rowSlot = v3 ? rowSheet : null;
    const scheduleEditor = isEditScheduleModalOpen ? (
        <EditSchedulerModal
            embedded
            open={isEditScheduleModalOpen}
            onOpenChange={setIsEditScheduleModalOpen}
            scheduler={scheduleToEdit ? (() => {
                const userTimezone = scheduleToEdit.userTimezone || scheduleToEdit.timezone || DEFAULT_TIMEZONE;
                const isOnceMode = scheduleToEdit.mode === 'once' || scheduleToEdit.mode === 'manual';

                let startDate = '';
                let startTime = '';
                let startTimeEveryDay = '';
                let endTimeEveryDay = '';

                if (isOnceMode && scheduleToEdit.scheduledAt && scheduleToEdit.scheduledAt.includes('T')) {
                    const { dateStr, timeStr } = convertUTCToWallClock(scheduleToEdit.scheduledAt, userTimezone);
                    startDate = dateStr;
                    startTime = timeStr;
                }

                // For interval mode, extract time window times from startDate/endDate (which now contain the time)
                if (!isOnceMode) {
                    if (scheduleToEdit.startDate && scheduleToEdit.startDate.includes('T')) {
                        const { dateStr, timeStr } = convertUTCToWallClock(scheduleToEdit.startDate, userTimezone);
                        startDate = dateStr;
                        startTimeEveryDay = timeStr;
                    } else {
                        startDate = scheduleToEdit.startDate || '';
                    }

                    if (scheduleToEdit.endDate && scheduleToEdit.endDate.includes('T')) {
                        const { timeStr } = convertUTCToWallClock(scheduleToEdit.endDate, userTimezone);
                        endTimeEveryDay = timeStr;
                    }
                }

                return {
                    id: scheduleToEdit.id,
                    name: scheduleToEdit.name,
                    tableAssociated: scheduleToEdit.tableInstance
                        ? { name: scheduleToEdit.tableInstance.name }
                        : { name: tableData?.name || '' },
                    timezone: userTimezone,
                    mode: isOnceMode ? 'once' as const : 'interval' as const,
                    startDate: startDate,
                    endDate: scheduleToEdit.endDate,
                    startTime: isOnceMode ? startTime : undefined,
                    endTime: undefined,
                    startTimeEveryDay: !isOnceMode ? startTimeEveryDay : undefined,
                    endTimeEveryDay: !isOnceMode ? endTimeEveryDay : undefined,
                    cronExpression: scheduleToEdit.cronExpression,
                    filter: scheduleToEdit.filter,
                };
            })() : null}
            onSave={handleSaveEditedSchedule}
            tableName={tableData?.name}
            tableId={typeof tableId === 'string' ? tableId : undefined}
        />
    ) : isSchedulerModalOpen ? (
        <EditSchedulerModal
            embedded
            open={isSchedulerModalOpen}
            onOpenChange={setIsSchedulerModalOpen}
            tableId={tableId as string}
            tableName={tableData?.name}
            scheduler={null}
            onSave={async (data) => {
                try {
                    const isOnceMode = data.mode === 'once';
                    const timezone = data.timezone || 'America/New_York';

                    // Build scheduledAt from date and time for 'once' mode
                    // Convert the selected timezone time to UTC for the backend
                    let scheduledAt: string | undefined;
                    if (isOnceMode && data.startDate && data.startTime) {
                        scheduledAt = convertWallClockToUTCReliable(data.startDate, data.startTime, timezone);
                    }

                    // For 'interval' mode, use cronExpression from modal
                    const cronExpression = !isOnceMode ? data.cronExpression : undefined;

                    // Transform filter to match API type (ensure value is always present)
                    const apiFilter = data.filter;

                    // One-time runs use scheduledAt; start/end dates bound recurring runs only.
                    const { startDate, endDate } = scheduleDateRange(isOnceMode ? {} : data, timezone);

                    const createResponse = await createSchedule({
                        name: data.name,
                        tableInstanceId: tableId as string,
                        mode: data.mode || 'once',
                        scheduledAt,
                        cronExpression,
                        ...(startDate && { startDate }),
                        ...(endDate && { endDate }),
                        // Send user's selected timezone in userTimezone field - cron expression is already in UTC
                        userTimezone: data.userTimezone,
                        ...(apiFilter && { filter: apiFilter }),
                    });

                    // TODO: Add PostHog event tracking: 'schedule_created' with mode
                    setHasExistingSchedule(true);
                    // Set the current schedule so View Schedule works immediately
                    setCurrentSchedule(createResponse.data);

                    // Show concise success message with navigation guidance
                    toast.success('Schedule created successfully! View it in the Schedulers page.');
                } catch (error) {
                    // TODO: Add Sentry.captureException for schedule creation failures
                    // Re-throw so the modal can display the error and stay open
                    throw error;
                }
            }}
        />
    ) : isScheduleSidebarOpen && currentSchedule ? (
        <SchedulerDetailsSidebar
            embedded
            scheduler={{
                id: currentSchedule.id,
                name: currentSchedule.name,
                tableInstanceName: currentSchedule.tableInstance?.name || tableData?.name || '',
                status: validateSchedulerStatus(currentSchedule.status),
                mode: currentSchedule.mode === 'interval' ? 'interval' : 'once',
                filter: (currentSchedule.filter?.advancedFilter?.conditions?.length ?? 0) > 0 ? 'Advanced filter applied' : undefined,
                startDate: currentSchedule.mode === 'once' && currentSchedule.scheduledAt
                    ? new Date(currentSchedule.scheduledAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                    : currentSchedule.startDate
                        ? new Date(currentSchedule.startDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                        : undefined,
                endDate: currentSchedule.endDate
                    ? new Date(currentSchedule.endDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                    : undefined,
                timezone: currentSchedule.userTimezone || DEFAULT_TIMEZONE,
                nextExecution: currentSchedule.nextExecutionAt
                    ? new Date(currentSchedule.nextExecutionAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                    : undefined,
                nextExecutionAt: currentSchedule.nextExecutionAt,
                scheduledAt: currentSchedule.scheduledAt,
                startDateTime: currentSchedule.startDate,
                endDateTime: currentSchedule.endDate,
                errorMsg: currentSchedule.errorMsg,
                totalRun: currentSchedule.executionCount,
            }}
            isOpen={isScheduleSidebarOpen}
            onClose={() => setIsScheduleSidebarOpen(false)}
            onEdit={handleEditSchedule}
        />
    ) : null;
    const panelTitle = scheduleEditor ? 'Schedule' : rowSlot ? 'Row details' : enrichmentSlot
        ? (enrichmentSlot.columnId ? 'Edit column' : 'Add column')
        : isFilterPopoverOpen ? 'Filters' : isColumnsOpen ? 'Columns' : isActionsOpen ? 'Actions' : null;
    const closeTablePanel = () => {
        if (scheduleEditor) closeScheduleEditor();
        else if (rowSlot) setRowSheet(null);
        else if (enrichmentSlot) panelClose.current?.click();
        else closeActionsSlot();
    };
    const viewSelection = tableRunSelection(filterForSelection, appliedSearch);
    const selection = getSelection();
    const manualRowIds = selection?.mode === 'ids' ? selection.rowIds : [];
    const allSelection = selection?.mode === 'all' ? selection : null;

    return (
        <RunProgressContext.Provider value={runProgress}>
        <ProspectDetailTableContext.Provider value={prospectDetailTableContextValue}>
            {tableIdString !== '' && <RowHistoryDialog key={tableIdString} tableId={tableIdString} />}
            <div className='flex h-full min-h-0 flex-col overflow-hidden'>
            {workflowEnabled && (
                <div role="tablist" aria-label="Workbook view" className="flex h-9 shrink-0 items-center gap-4 border-b px-4">
                    <button
                        ref={workflow.workflowTabRef}
                        id={`${viewId}-workflow-tab`}
                        role="tab"
                        type="button"
                        aria-selected={workflow.active}
                        aria-controls={`${viewId}-workflow`}
                        tabIndex={workflow.active ? 0 : -1}
                        onPointerDown={workflow.preserveInlineEdit}
                        onClick={() => { if (!workflow.active) workflow.openWorkflow(); }}
                        onKeyDown={(event) => {
                            if (event.key === 'Escape' && workflow.active) workflow.closeWorkflow();
                            if (event.key === 'ArrowRight' || event.key === 'ArrowLeft' || event.key === 'End') {
                                event.preventDefault();
                                tableTabRef.current?.focus();
                            }
                        }}
                        className="h-full border-b-2 border-transparent px-1 text-sm font-medium text-muted-foreground outline-ring hover:text-foreground focus-visible:outline-2 aria-selected:border-primary aria-selected:text-foreground"
                    >
                        Workflow
                    </button>
                    <button
                        ref={tableTabRef}
                        id={`${viewId}-table-tab`}
                        role="tab"
                        type="button"
                        aria-selected={!workflow.active}
                        aria-controls={`${viewId}-table`}
                        tabIndex={workflow.active ? -1 : 0}
                        onClick={() => { if (workflow.active) workflow.closeWorkflow(false); }}
                        onKeyDown={(event) => {
                            if (event.key === 'ArrowLeft' || event.key === 'ArrowRight' || event.key === 'Home') {
                                event.preventDefault();
                                workflow.workflowTabRef.current?.focus();
                            }
                        }}
                        className="h-full border-b-2 border-transparent px-1 text-sm font-medium text-muted-foreground outline-ring hover:text-foreground focus-visible:outline-2 aria-selected:border-primary aria-selected:text-foreground"
                    >
                        Table
                    </button>
                </div>
            )}
            <div className='relative isolate min-h-0 flex-1 overflow-hidden'>
            <div {...workflow.gridProps} ref={setWorkbookFrame}
                id={workflowEnabled ? `${viewId}-table` : undefined}
                role={workflowEnabled ? 'tabpanel' : undefined}
                aria-labelledby={workflowEnabled ? `${viewId}-table-tab` : undefined}
                className='relative z-0 flex h-full min-h-0 overflow-hidden'>
                <div
                    className='flex min-w-0 flex-1 flex-col overflow-hidden'
                    onFocusCapture={(event) => {
                        const menuTriggerId = event.target.closest('[role="menu"]')?.getAttribute('aria-labelledby');
                        panelTrigger.current = (menuTriggerId && document.getElementById(menuTriggerId)) || event.target;
                    }}
                >
                    <SearchFilterToolbar
                        onRunTable={handleRunTable}
                        onRunSelectedRows={handleRunSelectedRows}
                        selectedRowCount={headerSelectedRowCount}
                        isRunning={isRunning}
                        hasProcessorColumns={hasProcessorColumns}
                        hasBrokenMappings={hasBrokenMappings}
                        creditCostEstimate={tableData?.creditCostEstimate}
                        totalRowCount={actualTotalRows}
                        hasExistingSchedule={hasExistingSchedule}
                        onViewSchedule={handleViewSchedule}
                        onSetupScheduler={handleSetupScheduler}
                        isActionsOpen={isActionsOpen}
                        onActionsOpenChange={onActionsOpenChange}
                        onDeleteSelectedRows={handleDeleteSelectedRows}
                        selectAllActive={selectAllActive}
                        appliedSearch={appliedSearch}
                        hasExclusions={selectAllActive && selectionStateRef.current.deselectedRowIds.size > 0}
                        onEditWebhook={handleOpenWebhooks}
                        onAddColumn={() => openEnrichmentInActionsPanel()}
                        onExportCsv={handleExportCsv}
                        onExportAsTemplate={handleSaveAsTemplate}
                        onHubSpotSync={() => setIsHubSpotSyncOpen(true)}
                        v3Run={{
                            columns: runColumns,
                            laterColumns: tableData?.columns,
                            selectedRowIds: allSelection ? [] : manualRowIds,
                            selectedRowCount,
                            selection: selection ? allSelection : viewSelection,
                            firstRowIds: data.slice(0, 10).map((row) => row.id),
                            rowCount: allSelection
                                ? selectedRowCount
                                : manualRowIds.length > 0
                                    ? manualRowIds.length
                                    : actualTotalRows,
                            open: runPopoverOpen,
                            columnId: runPopoverColumnId,
                            initialScope: runPopoverScope,
                            onOpenChange: onRunPopoverOpenChange,
                            confirmRun,
                            onRan,
                        }}
                    />
                    {v3 ? <RunBar tableId={tableId} /> : null}

                    <div className='relative min-h-0 flex-1 overflow-hidden'>
                        {tableId && (!v3 || mergedRunColumns.length === 0) ? <ReconnectingIndicator state={liveUpdatesState} /> : null}
                        {tableContent}
                        {columnContextMenu && selectedColumnIds.size > 0 && (
                            <ColumnContextMenu
                                x={columnContextMenu.x}
                                y={columnContextMenu.y}
                                getFocusTarget={() => {
                                    const opener = columnContextMenu.opener;
                                    if (opener?.isConnected && opener !== document.body) return opener;
                                    // Selection can recreate AG Grid's header before the menu closes.
                                    return tableFrame?.querySelector<HTMLElement>(
                                        `.ag-header-cell[col-id="${CSS.escape(columnContextMenu.columnId)}"]`,
                                    );
                                }}
                                selectedCount={selectedColumnIds.size}
                                runnableCount={runnableSelectedColumnIds.length}
                                onRunClick={() => {
                                    setColumnContextMenu(null);
                                    void runSelectedColumns(true);
                                }}
                                onRerunClick={() => {
                                    setColumnContextMenu(null);
                                    void runSelectedColumns(false);
                                }}
                                onDeleteClick={handleRequestDeleteSelectedColumns}
                                onHideClick={handleHideSelectedColumns}
                                onClose={() => setColumnContextMenu(null)}
                                isHiding={isHidingColumns}
                            />
                        )}
                    </div>
                </div>

                <div
                    ref={setFormulaReferenceDock}
                    hidden={workflow.active}
                    className="min-h-0 w-[320px] shrink-0 bg-muted/30 p-3 empty:hidden"
                />
                <FormulaReferenceDockContext.Provider value={workflow.active ? null : formulaReferenceDock}>
                {panelTitle && <ResponsiveSidePanel
                    frame={tableFrame}
                    title={panelTitle}
                    suspended={workflow.active}
                    onClose={closeTablePanel}
                    captureFocusReturn={capturePanelFocusReturn}
                    canDismiss={(target) => !(target instanceof HTMLElement) || !target.hasAttribute('data-pending-row-edit')}
                >
                    {scheduleEditor ?? (rowSlot ? (
                        <RowSheetSource.Provider value={{ columns: tableData?.columns ?? [], rows: data }}>
                            <RowDetail
                                tableId={tableId}
                                rowId={rowSlot.rowId}
                                rowIds={rowSlot.rowIds}
                                keyboardShortcutsSuspended={workflow.active}
                                onClose={() => setRowSheet(null)}
                            />
                        </RowSheetSource.Provider>
                    ) : enrichmentSlot ? (
                        <EnrichmentPanel
                            key={enrichmentSlot.columnId ?? 'add'}
                            tableId={tableId as string}
                            columnId={enrichmentSlot.columnId}
                            draft={enrichmentSlot.draft}
                            columns={tableData?.columns || []}
                            rows={data}
                            rowCount={actualTotalRows}
                            viewSelection={viewSelection}
                            dataSemanticType={enrichmentSlot.dataSemanticType}
                            columnOrder={enrichmentSlot.columnOrder}
                            onSaved={loadTableMetadata}
                            onRan={onRan}
                            onPollTableRows={handlePollTableRows}
                            onDelete={(id, columnId) => {
                                void deleteColumnApi(id, columnId)
                                    .then(() => loadTableMetadata())
                                    .catch(() => {
                                        toast.error('Failed to delete column. It may have dependencies.');
                                    });
                            }}
                            onClose={() => {
                                enrichmentPanelRef.current = null;
                                enrichmentDirtyRef.current = false;
                                setEnrichmentPanel(null);
                            }}
                            onDirtyChange={(dirty) => {
                                enrichmentDirtyRef.current = dirty;
                            }}
                            closeButtonRef={panelClose}
                            canClose={() => confirmDiscard(enrichmentDirtyRef.current)}
                            onColumnAdded={scrollColumnIntoView}
                            onEnrichmentAdded={() => markGs('enrich')}
                        />
                    ) : isFilterPopoverOpen ? (
                        <FiltersPanel onSaveAsView={openSaveDialog} onClose={() => handleFilterPopoverOpenChange(false)} />
                    ) : isColumnsOpen ? (
                        <ColumnsPanel
                            key={tableIdString}
                            selection={canEditCells ? {
                                ids: selectedColumnIds,
                                onChange: setSelectedColumnIds,
                                onDelete: handleRequestDeleteSelectedColumns,
                            } : undefined}
                            columns={tableData?.columns || []}
                            onToggle={handleToggleSingleColumn}
                            onShowAll={handleShowHiddenColumns}
                            onHideAll={handleHideAllVisibleColumns}
                            onReorder={handleReorderColumns}
                            onClose={() => setIsColumnsOpen(false)}
                            density={density}
                            onDensityChange={v3 ? handleDensityChange : undefined}
                            onFitColumns={v3 ? () => fitColumnsRef.current?.() : undefined}
                        />
                    ) : isActionsOpen ? (
                        <ActionsPanel
                            tableId={tableId as string}
                            existingColumns={tableData?.columns || []}
                            previewRow={actionPreviewRow}
                            onFileUpload={uploadImportFile}
                            onImportComplete={handleImportComplete}
                            onClose={handleActionsPanelClose}
                            onExportCsv={handleExportCsv}
                            onActionColumnSaved={loadTableMetadata}
                            onEnrichmentAdded={() => markGs('enrich')}
                            onPollTableRows={handlePollTableRows}
                            editColumnRequest={editColumnRequest}
                            editWebhookConfigId={editWebhookConfigId}
                            editHttpColumnRequest={editHttpColumnRequest}
                            aiColumnRequest={aiColumnRequest}
                            httpColumnCreateRequest={httpColumnCreateRequest}
                            createFormulaRequest={createFormulaRequest}
                            enrichmentRequestId={enrichmentRequestId}
                            enrichmentRequestDataSemanticType={enrichmentDataSemanticType}
                            enrichmentRequestColumnOrder={enrichmentColumnOrder}
                            sourcesRequestId={sourcesRequestId}
                            sourceRequestPackageId={initialDataSourcePackageId ?? undefined}
                            sourceRequestActionId={initialDataSourceActionId ?? undefined}
                            sourceRequestSubView={initialSourceSubView ?? undefined}
                            onSourceSubViewHandled={() => setInitialSourceSubView(null)}
                            onOpenEditColumn={openEditColumnInActionsPanel}
                            onOpenEditWebhook={openEditWebhookInActionsPanel}
                        />
                    ) : null)}
                </ResponsiveSidePanel>}
                </FormulaReferenceDockContext.Provider>

                <CSVImportFlow
                    open={isImportModalOpen}
                    onOpenChange={setIsImportModalOpen}
                    onCloseAutoFocus={(event) => {
                        if (importTrigger.current?.isConnected) {
                            event.preventDefault();
                            importTrigger.current.focus({ preventScroll: true });
                        }
                        importTrigger.current = null;
                    }}
                    onFileUpload={uploadImportFile}
                    onImportComplete={handleImportComplete}
                    existingColumns={tableData?.columns || []}
                    workspaceId={activeWorkspace?.id || ""}
                    tableId={tableId as string}
                />

                <WebhookTypeSelectionDialog
                    open={isWebhookTypeSelectionOpen}
                    onOpenChange={setIsWebhookTypeSelectionOpen}
                    tableName={tableData?.name}
                    tableColumns={tableData?.columns}
                    onSelectIncoming={() => setIsIncomingWebhookModalOpen(true)}
                    onSelectOutgoing={() => setIsOutgoingWebhookModalOpen(true)}
                />
                <IncomingWebhookModal
                    open={isIncomingWebhookModalOpen}
                    onOpenChange={setIsIncomingWebhookModalOpen}
                    tableName={tableData?.name}
                    onWebhookCreated={handleWebhookCreated}
                />
                <OutgoingWebhookModal
                    open={isOutgoingWebhookModalOpen}
                    onOpenChange={setIsOutgoingWebhookModalOpen}
                    tableName={tableData?.name}
                    tableId={tableId as string}
                    workspaceId={activeWorkspace?.id}
                    onWebhookCreated={handleWebhookCreated}
                />

                <Dialog open={retryQuote !== null} onOpenChange={(open) => {
                    if (!open && !retryPending) setRetryQuote(null);
                }}>
                    <DialogContent escapeClose={!retryPending}>
                        <DialogHeader>
                            <DialogTitle>Retry failed rows in {retryQuote ? columnNames[retryQuote.columnId] ?? 'this column' : 'this column'}?</DialogTitle>
                            <DialogDescription>
                                {retryQuote && `Retry all ${plural(retryQuote.estimate.willRun, 'failed row')} in this column across the table.`}
                            </DialogDescription>
                        </DialogHeader>
                        {retryQuote && chargeLines(retryQuote.estimate, left, billing).map((line) => <p key={line} className="text-sm">{line}</p>)}
                        <DialogFooter>
                            <Button variant="outline" disabled={retryPending} onClick={() => setRetryQuote(null)}>Cancel</Button>
                            <Button disabled={retryPending} onClick={() => void confirmRetry()}>{retryPending ? 'Starting…' : 'Retry failed rows'}</Button>
                        </DialogFooter>
                    </DialogContent>
                </Dialog>

                <ConfirmDeleteRowsDialog
                    open={isDeleteRowsModalOpen}
                    onOpenChange={setIsDeleteRowsModalOpen}
                    selectedRowCount={selectedRowCount}
                    allMatching={selectAllActive}
                    tableName={tableData?.name}
                    isDeletingRows={isDeletingRows}
                    onConfirm={handleConfirmDeleteRows}
                />

                {billing ? (
                <LowCreditsDialog
                    open={isLowCreditsDialogOpen}
                    onOpenChange={(open) => {
                        setIsLowCreditsDialogOpen(open);
                        if (!open) {
                            pendingRunRef.current = null;
                            setLowCreditsDialogInfo(null);
                        }
                    }}
                    lowCreditsDialogInfo={lowCreditsDialogInfo}
                    onConfirmPartialRun={handleConfirmPartialRun}
                />
                ) : null}

                <ScheduleConflictModal
                    open={conflictState.hasConflict}
                    onOpenChange={handleCloseConflictModal}
                    scenario={conflictState.scenario || 'once-partial-run'}
                    scheduleDetails={conflictState.scheduleDetails || {
                        scheduledAt: undefined,
                        nextExecutionAt: undefined,
                        cronExpression: undefined,
                        interval: undefined,
                    }}
                    onRunNow={handleRunNowFromConflict}
                    onRunNowAndCancelSchedule={handleRunNowAndCancelSchedule}
                    onCancelRun={handleCancelRunFromConflict}
                />

                <ConfirmDeleteColumnsDialog
                    open={isDeleteColumnsModalOpen}
                    onOpenChange={setIsDeleteColumnsModalOpen}
                    selectedCount={selectedColumnIds.size}
                    includesWaterfall={tableData?.columns.some(c => selectedColumnIds.has(c.id) && Boolean(c.waterfallGroupId || c.waterfallGroup?.id))}
                    isDeletingColumns={isDeletingColumns}
                    onConfirm={handleConfirmDeleteSelectedColumns}
                />

                <SaveTableAsTemplateDialog
                    isOpen={isSaveAsTemplateDialogOpen}
                    onClose={() => setIsSaveAsTemplateDialogOpen(false)}
                    tableData={tableData}
                    onSave={handleSaveTemplate}
                />

                <HubSpotSyncDrawer
                    open={isHubSpotSyncOpen}
                    onOpenChange={setIsHubSpotSyncOpen}
                    workspaceId={activeWorkspaceId ?? undefined}
                    tableId={tableIdString}
                    tableName={tableData?.name}
                    workbookName={activeWorkbookName ?? undefined}
                    columns={tableData?.columns ?? []}
                />
            </div>
            {workflowEnabled && (
                <div ref={workflow.mapRef} hidden={!workflow.active} tabIndex={-1}
                    id={`${viewId}-workflow`} role="tabpanel" aria-labelledby={`${viewId}-workflow-tab`}
                    onKeyDown={(event) => {
                        if (event.key === 'Escape' && event.target === event.currentTarget) workflow.closeWorkflow();
                    }}
                    className="absolute inset-0 z-30 bg-background focus:outline-none">
                    {workflow.mapProps && <WorkflowMap {...workflow.mapProps} />}
                </div>
            )}
            </div>
            </div>
        </ProspectDetailTableContext.Provider>
        </RunProgressContext.Provider>
    );
};

export default memo(ProspectDetailTable);
