import type React from "react";
import { errorMessage } from '@/lib/errorMessage';
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import * as Sentry from "@sentry/nextjs";
import type { GridApi } from "ag-grid-community";
import { handleError, toast } from "@repo/design-system/lib/utils";
import type {
    BulkCellEdit,
    BulkUpdateCellsRequest,
    BulkUpdateCellsResponse,
    CreateRowResponse,
    ExecutionStatusEvent,
    JobProgressEvent,
    CellChange,
    RowUpdatedEvent,
    TableColumn,
    TableRowData,
    WorkspaceTable
} from "@/services/types";
import { type CellKey, keepCells, recordLocalWrite, seedRowVersions, shouldApply, supersededColumns } from "@/lib/cellVersions";
import { applyJobProgress, columnRunName, restoredProgress, type ActiveJobColumnProgress, type LiveRunColumn, type RunFinished } from "@/lib/runSummary";
import { useSSE } from "../../hooks/useSSE";

const BULK_OPTIMISTIC_TTL_MS = 5000;
const BULK_SSE_REFRESH_SUPPRESS_MS = 1200;
import { parseGridNumber } from "../../gridNumber";

const MAX_CREATE_ROWS_CHUNK = 1000;
const MAX_BULK_UPDATE_CHUNK = 5000;
const SYSTEM_COLUMN_IDS = new Set(["rowNumber", "rowSelect", "rowActions", "actions", "+"]);

/**
 * Resolves visible editable static columns starting at `startColId`, skipping
 * pinned system columns and any non-static/non-editable columns.
 */
export function resolveEditableStaticColumns(
    columns: TableColumn[],
    startColId: string,
    canEditCells: boolean,
    gridApi?: GridApi<TableRowData> | null
): TableColumn[] {
    if (!canEditCells || !startColId || SYSTEM_COLUMN_IDS.has(startColId)) {
        return [];
    }

    const colById = new Map(columns.map((col) => [col.id, col]));
    let orderedVisible: TableColumn[];

    const displayedCols = gridApi?.getAllDisplayedColumns?.();
    if (displayedCols && displayedCols.length > 0) {
        orderedVisible = [];
        for (const gridCol of displayedCols) {
            const colId = gridCol.getColId();
            if (SYSTEM_COLUMN_IDS.has(colId)) continue;
            const meta = colById.get(colId);
            if (meta && meta.isVisible !== false) {
                orderedVisible.push(meta);
            }
        }
    } else {
        orderedVisible = [...columns]
            .filter((col) => col.isVisible !== false && !SYSTEM_COLUMN_IDS.has(col.id))
            .sort((a, b) => (a.columnOrder || 0) - (b.columnOrder || 0));
    }

    const startIndex = orderedVisible.findIndex((col) => col.id === startColId);
    if (startIndex === -1) return [];

    const startCol = orderedVisible[startIndex];
    if ((startCol.columnType || startCol.type) !== "static") {
        return [];
    }

    return orderedVisible.slice(startIndex).filter((col) => {
        const colType = col.columnType || col.type;
        return colType === "static";
    });
}
// Fallback reconciliation for jobs registered via handlePollTableRows: the SSE
// execution_status event is the primary completion signal, but a job can finish
// (and its one-shot event fire) before the table has mounted/subscribed — e.g. the
// Guided Setup flow starts a run, then navigates to this table afterward. Without a
// REST fallback, a missed event leaves the column stuck showing "running" forever.
const JOB_STATUS_POLL_INTERVAL_MS = 4000;
// SSE-driven refetch coalescing. A running job streams row_added/row_updated events
// continuously; a fixed short window refetched the whole table several times a second.
// Trailing-debounce instead: settle SSE_REFRESH_DEBOUNCE_MS after the burst stops, but
// never wait longer than SSE_REFRESH_MAX_WAIT_MS so a non-stop stream still updates.
const SSE_REFRESH_DEBOUNCE_MS = 500;
const SSE_REFRESH_MAX_WAIT_MS = 2000;

/** One versioned cell write, with the full cell object when the event carried one (workflow runs). */
type PendingCellChange = { change: CellChange; cell?: Record<string, unknown> };
type EditingStoppedEvent = {
    node?: { data?: { id?: string } } | null;
    column?: { getColId(): string } | null;
    valueChanged?: boolean;
};

function isJobNotFoundError(err: unknown): boolean {
    if (!err || typeof err !== 'object') return false;
    const record = err as {
        status?: unknown;
        message?: unknown;
        response?: { status?: unknown; data?: { message?: unknown } };
        data?: { message?: unknown };
    };
    const status =
        typeof record.status === 'number'
            ? record.status
            : typeof record.response?.status === 'number'
                ? record.response.status
                : null;
    if (status === 404) return true;
    const msg =
        typeof record.message === 'string'
            ? record.message
            : typeof record.response?.data?.message === 'string'
                ? record.response.data.message
                : typeof record.data?.message === 'string'
                    ? record.data.message
                    : '';
    return msg.toLowerCase().includes('job not found');
}

export function useTableData(args: {
    tableId: string | null;
    isAuthReady: boolean;
    pageSize: number;
    scrollGuardResetDelayMs: number;
    getFilterForApi: () => any;
    getWorkspaceTable: (tableId: string) => Promise<{ data: WorkspaceTable }>;
    getTableRows: (
        tableId: string,
        page: number,
        pageSize: number,
        searchValue?: string,
        sortBy?: string,
        sortOrder?: 'asc' | 'desc',
        filter?: any
    ) => Promise<{ data: TableRowData[]; pagination: { total: number; totalPages: number } }>;
    updateCellValue: (tableId: string, rowId: string, columnId: string, value: any) => Promise<any>;
    bulkUpdateCells: (
        tableId: string,
        payload: BulkUpdateCellsRequest
    ) => Promise<BulkUpdateCellsResponse>;
    createRow?: (tableId: string, count: number) => Promise<CreateRowResponse>;
    canEditCells?: boolean;
    /** Ids of the table's jobs that are still queued or running (GET /tables/:id/jobs/active). */
    getActiveJobIds: (tableId: string) => Promise<string[]>;
    gridApiRef: React.MutableRefObject<GridApi<TableRowData> | null>;
    /** Terminal job_progress. The page toasts this only on the design flag. */
    onRunFinished?: (finished: RunFinished) => void;
    /** Columns an SSE row update shows as processing or queued. */
    onCellsStarted?: (columnIds: string[]) => void;
    onRowsDeleted?: (tableId: string, rowIds: string[]) => void;
    onBulkRowsAdded?: (tableId: string) => void;
    /** Invalidates RTK Query 'Run' cache tags when jobs finish or cancel. */
    onInvalidateRunCache?: () => void;
    /** True only on the design flag. A false value keeps the old completion toasts. */
    summarizeRuns?: boolean;
}) {
    const {
        tableId,
        isAuthReady,
        pageSize,
        scrollGuardResetDelayMs,
        getFilterForApi,
        getWorkspaceTable,
        getTableRows,
        updateCellValue,
        bulkUpdateCells,
        createRow,
        canEditCells = true,
        getActiveJobIds,
        gridApiRef,
        onRunFinished,
        onCellsStarted,
        onInvalidateRunCache,
        summarizeRuns,
    } = args;

    const [tableData, setTableData] = useState<WorkspaceTable | null>(null);
    const tableDataRef = useRef<WorkspaceTable | null>(null);
    const [isMetadataLoading, setIsMetadataLoading] = useState(false);

    const [appliedSearch, setAppliedSearch] = useState('');
    const appliedSearchRef = useRef('');
    const activeTableRef = useRef(tableId);
    activeTableRef.current = tableId;
    const getAppliedSearch = useCallback(() => appliedSearchRef.current, []);
    const isCurrentSearch = useCallback((value: string) => value === getAppliedSearch(), [getAppliedSearch]);
    const [data, setData] = useState<TableRowData[]>([]);
    const dataRef = useRef<TableRowData[]>([]);
    dataRef.current = data;
    const [currentPage, setCurrentPage] = useState(1);
    const [totalPages, setTotalPages] = useState(0);
    const [totalRows, setTotalRows] = useState(0);
    const totalRowsRef = useRef(0);
    const [loading, setLoading] = useState(false);
    const [isLoadingPage, setIsLoadingPage] = useState(false);
    const [isLoadingMore, setIsLoadingMore] = useState(false);

    const [{ sortBy, sortOrder }, setSortState] = useState<{
        sortBy?: string;
        sortOrder?: 'asc' | 'desc';
    }>({});
    const sortRef = useRef<{ sortBy?: string; sortOrder?: 'asc' | 'desc' }>({});
    const getAppliedSort = useCallback(() => sortRef.current, []);
    const latestSortRequestRef = useRef(0);
    const setSort = useCallback((sortBy?: string, sortOrder?: 'asc' | 'desc') => {
        const sort = { sortBy, sortOrder };
        sortRef.current = sort;
        setSortState(sort);
    }, []);

    const [isRunning, setIsRunning] = useState(false);
    const [runningRowCount, setRunningRowCount] = useState<number | null>(null);
    const [pollingColumnIds, setPollingColumnIds] = useState<string[]>([]);
    const [runColumns, setRunColumns] = useState<LiveRunColumn[]>([]);
    const [settledColumnIds, setSettledColumnIds] = useState<string[]>([]);
    const [settledJobIds, setSettledJobIds] = useState<string[]>([]);
    const runColumnsRef = useRef<LiveRunColumn[]>([]);
    const settledColumnIdsRef = useRef<string[]>([]);
    const settledJobIdsRef = useRef<string[]>([]);
    const onInvalidateRunCacheRef = useRef(onInvalidateRunCache);
    onInvalidateRunCacheRef.current = onInvalidateRunCache;
    const invalidateRunTags = useCallback(() => {
        onInvalidateRunCacheRef.current?.();
    }, []);
    const onRunFinishedRef = useRef(onRunFinished);
    const summarizeRunsRef = useRef(Boolean(summarizeRuns));
    const onCellsStartedRef = useRef(onCellsStarted);
    onCellsStartedRef.current = onCellsStarted;
    const onRowsDeletedRef = useRef(args.onRowsDeleted);
    onRowsDeletedRef.current = args.onRowsDeleted;
    const onBulkRowsAddedRef = useRef(args.onBulkRowsAdded);
    onBulkRowsAddedRef.current = args.onBulkRowsAdded;
    /** Job ids that already produced a summary. Those skip the old failed and cancelled toasts. */
    const summarizedJobsRef = useRef<Set<string>>(new Set());

    useEffect(() => {
        onRunFinishedRef.current = onRunFinished;
        summarizeRunsRef.current = Boolean(summarizeRuns);
    }, [onRunFinished, summarizeRuns]);

    const rememberSettled = useCallback((ids: string[]) => {
        if (ids.length === 0) return;
        const next = new Set(settledColumnIdsRef.current);
        for (const id of ids) next.add(id);
        const list = [...next];
        settledColumnIdsRef.current = list;
        setSettledColumnIds(list);
    }, []);

    const forgetSettled = useCallback((columnId: string) => {
        if (!settledColumnIdsRef.current.includes(columnId)) return;
        const list = settledColumnIdsRef.current.filter((id) => id !== columnId);
        settledColumnIdsRef.current = list;
        setSettledColumnIds(list);
    }, []);

    const rememberSettledJobs = useCallback((ids: string[]) => {
        if (ids.length === 0) return;
        const next = new Set(settledJobIdsRef.current);
        let changed = false;
        for (const id of ids) {
            if (!next.has(id)) {
                next.add(id);
                changed = true;
            }
        }
        if (!changed) return;
        const list = [...next];
        settledJobIdsRef.current = list;
        setSettledJobIds(list);
    }, []);

    const replaceRunColumns = useCallback((columns: LiveRunColumn[]) => {
        runColumnsRef.current = columns;
        setRunColumns(columns);
    }, []);

    /** Set of jobIds currently being tracked as in-flight runs */
    const pendingJobsRef = useRef<Set<string>>(new Set());
    /**
     * Maps columnId → the jobs computing it, so we know which column's loading state to clear
     * on execution_status. A column run over many rows is one job per batch; the column is done
     * when all of them are.
     */
    const pendingJobsByColumnRef = useRef<Map<string, Set<string>>>(new Map());
    const progressByColumnRef = useRef(new Map<string, { expected: number; batches: Map<string, JobProgressEvent> }>());
    const columnProgress = useCallback((columnId: string) => {
        let progress = progressByColumnRef.current.get(columnId);
        if (!progress) {
            progress = { expected: 0, batches: new Map() };
            progressByColumnRef.current.set(columnId, progress);
        }
        return progress;
    }, []);
    /** Tracks whether the SSE has connected at least once (to detect reconnects) */
    const sseConnectedOnceRef = useRef(false);
    /** Debounces server refreshes requested from SSE reconciliation paths. */
    const pendingSSERefreshRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    /** Timestamp of the first coalesced SSE refresh in the current burst (for the max-wait cap). */
    const sseRefreshBurstStartRef = useRef<number | null>(null);
    /** Ensures only the latest server-side search result updates the table while typing. */
    const latestSearchRequestRef = useRef(0);
    const latestRefreshRef = useRef(0);
    /** Tracks recent optimistic values from bulk paste to avoid stale refetch flicker. */
    const optimisticCellValuesRef = useRef<Map<string, { value: unknown; expiresAt: number }>>(new Map());
    /**
     * Highest row version seen per cell, from SSE events and our own PATCH responses.
     * Orders events only; nothing is rejected. Reset whenever the rows are loaded afresh.
     */
    const seenCellVersionsRef = useRef<Map<CellKey, number>>(new Map());
    // Remote cell changes that arrived while the user had that cell's editor open.
    const pendingRemoteRef = useRef<Map<CellKey, PendingCellChange>>(new Map());
    /** Used to suppress SSE-triggered refetch while bulk mutation is in-flight. */
    const bulkUpdateInFlightRef = useRef(false);
    /** Timestamp of latest bulk mutation lifecycle event (request start/end). */
    const lastBulkMutationAtRef = useRef(0);
    /** Delayed reconciliation refresh for bulk-fallback path. */
    const postBulkFallbackRefreshRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    /**
     * The SSE stream covers the whole table, so row events can change which rows
     * match the current search or filter. Read the matching total from the server.
     */
    const isFilteredRef = useRef<boolean>(false);

    useEffect(() => {
        const filter = getFilterForApi();
        isFilteredRef.current = appliedSearch !== '' || filter != null;
    }, [appliedSearch, getFilterForApi]);

    const getComparableCellValue = useCallback((cellValue: unknown): unknown => {
        if (cellValue && typeof cellValue === 'object' && 'value' in cellValue) {
            return (cellValue as { value?: unknown }).value;
        }
        return cellValue;
    }, []);

    const reconcileOptimisticFromRows = useCallback((rows: TableRowData[]) => {
        if (optimisticCellValuesRef.current.size === 0 || rows.length === 0) return;
        const rowsById = new Map(rows.map(row => [row.id, row]));
        const now = Date.now();
        for (const [key, optimistic] of optimisticCellValuesRef.current) {
            if (optimistic.expiresAt <= now) {
                optimisticCellValuesRef.current.delete(key);
                continue;
            }
            const [rowId, columnId] = key.split('::');
            const row = rowsById.get(rowId);
            if (!row) continue;
            const serverValue = getComparableCellValue(row[columnId]);
            if (Object.is(serverValue, optimistic.value)) {
                optimisticCellValuesRef.current.delete(key);
            }
        }
    }, [getComparableCellValue]);

    const applyOptimisticOverlay = useCallback((rows: TableRowData[]): TableRowData[] => {
        if (rows.length === 0 || optimisticCellValuesRef.current.size === 0) return rows;

        const now = Date.now();
        const rowPatches = new Map<string, Record<string, unknown>>();

        for (const [key, optimistic] of optimisticCellValuesRef.current) {
            if (optimistic.expiresAt <= now) {
                optimisticCellValuesRef.current.delete(key);
                continue;
            }
            const [rowId, columnId] = key.split('::');
            const existing = rowPatches.get(rowId) ?? {};
            existing[columnId] = optimistic.value;
            rowPatches.set(rowId, existing);
        }

        if (rowPatches.size === 0) return rows;

        return rows.map((row) => {
            const patch = rowPatches.get(row.id);
            if (!patch) return row;

            let changed = false;
            const nextRow = { ...row };

            for (const [columnId, optimisticValue] of Object.entries(patch)) {
                const currentComparable = getComparableCellValue(row[columnId]);
                if (Object.is(currentComparable, optimisticValue)) {
                    optimisticCellValuesRef.current.delete(`${row.id}::${columnId}`);
                    continue;
                }

                const existingCell = row[columnId];
                nextRow[columnId] =
                    existingCell !== null && typeof existingCell === 'object'
                        ? { ...(existingCell as Record<string, unknown>), value: optimisticValue }
                        : { value: optimisticValue };
                changed = true;
            }

            return changed ? nextRow : row;
        });
    }, [getComparableCellValue]);

    const rememberOptimisticBulkEdits = useCallback((edits: BulkCellEdit[]) => {
        const expiresAt = Date.now() + BULK_OPTIMISTIC_TTL_MS;
        for (const edit of edits) {
            optimisticCellValuesRef.current.set(`${edit.rowId}::${edit.columnId}`, {
                value: edit.value,
                expiresAt,
            });
        }
    }, []);

    const loadTableMetadata = useCallback(async () => {
        if (!isAuthReady || !tableId) return;
        setIsMetadataLoading(true);
        try {
            const response = await getWorkspaceTable(tableId);
            tableDataRef.current = response.data;
            setTableData(response.data);
        } catch (error) {
            Sentry.captureException(error);
        } finally {
            setIsMetadataLoading(false);
        }
    }, [tableId, isAuthReady, getWorkspaceTable]);

    useEffect(() => {
        loadTableMetadata();
    }, [loadTableMetadata]);

    useEffect(() => {
        seenCellVersionsRef.current = new Map();
        pendingRemoteRef.current.clear();
    }, [tableId]);

    /** A full load replaces the data, so the map restarts from the loaded rows' versions. */
    const resetSeenVersions = useCallback((rows: TableRowData[]) => {
        seenCellVersionsRef.current.clear();
        seedRowVersions(seenCellVersionsRef.current, rows);
        // A pending remote value is kept only while it is newer than the row just loaded.
        const loaded = new Map(rows.map((r) => [r.id, typeof r.rowVersion === "number" ? r.rowVersion : 0]));
        for (const [key, item] of pendingRemoteRef.current) {
            const loadedVersion = loaded.get(item.change.rowId);
            if (loadedVersion === undefined || item.change.rowVersion <= loadedVersion) {
                pendingRemoteRef.current.delete(key);
            }
        }
    }, []);

    useEffect(() => {
        tableDataRef.current = tableData;
    }, [tableData]);

    useEffect(() => {
        totalRowsRef.current = totalRows;
    }, [totalRows]);

    useEffect(() => {
        appliedSearchRef.current = '';
        setAppliedSearch('');
        return () => {
            latestSearchRequestRef.current++;
            latestSortRequestRef.current++;
        };
    }, [tableId]);

    const refreshTableData = useCallback(async () => {
        if (!isAuthReady || !tableId || activeTableRef.current !== tableId) return;
        const requestId = ++latestRefreshRef.current;
        const filter = getFilterForApi();
        try {
            const search = getAppliedSearch();
            const sort = getAppliedSort();
            const result = await getTableRows(tableId, 1, pageSize, search, sort.sortBy, sort.sortOrder, filter);
            if (requestId !== latestRefreshRef.current || activeTableRef.current !== tableId || !isCurrentSearch(search) || getAppliedSort() !== sort ||
                JSON.stringify(getFilterForApi()) !== JSON.stringify(filter)) return;
            reconcileOptimisticFromRows(result.data);
            resetSeenVersions(result.data);
            setData(applyOptimisticOverlay(result.data));
            setTotalPages(result.pagination.totalPages);
            totalRowsRef.current = result.pagination.total;
            setTotalRows(result.pagination.total);
            setCurrentPage(1);
        } catch (error) {
            Sentry.captureException(error);
        }
    }, [
        applyOptimisticOverlay,
        reconcileOptimisticFromRows,
        tableId,
        isAuthReady,
        getTableRows,
        pageSize,
        getAppliedSearch,
        getAppliedSort,
        getFilterForApi,
        isCurrentSearch,
    ]);

    useEffect(() => {
        if (!isAuthReady || !tableId) return;
        let current = true;
        setLoading(true);
        void refreshTableData().finally(() => { if (current) setLoading(false); });
        return () => { current = false; };
    }, [isAuthReady, tableId, refreshTableData]);

    const scheduleSSERefresh = useCallback(() => {
        const now = Date.now();
        // Captured in a local so all arithmetic below reads a definitely-non-null number instead
        // of relying on TS to narrow `ref.current` across the closure/statements in between.
        const burstStart = sseRefreshBurstStartRef.current ?? now;
        sseRefreshBurstStartRef.current = burstStart;
        const run = () => {
            if (pendingSSERefreshRef.current) clearTimeout(pendingSSERefreshRef.current);
            pendingSSERefreshRef.current = null;
            sseRefreshBurstStartRef.current = null;
            void refreshTableData();
        };
        // Cap: once a burst has run for the max wait, refresh now instead of pushing further.
        if (now - burstStart >= SSE_REFRESH_MAX_WAIT_MS) {
            run();
            return;
        }
        // Trailing debounce: reset the timer on each event so we fire once the burst settles,
        // but not past the max-wait cap.
        if (pendingSSERefreshRef.current) clearTimeout(pendingSSERefreshRef.current);
        const remainingUntilCap = SSE_REFRESH_MAX_WAIT_MS - (now - burstStart);
        pendingSSERefreshRef.current = setTimeout(run, Math.min(SSE_REFRESH_DEBOUNCE_MS, remainingUntilCap));
    }, [refreshTableData]);

    const mergeRowCells = useCallback(
        (
            prevData: TableRowData[],
            rowId: string,
            columnData: Record<string, unknown>
        ): TableRowData[] => {
            const index = prevData.findIndex(row => row.id === rowId);
            if (index === -1) return prevData;

            const updatedRow = { ...prevData[index] };
            for (const [columnId, cellData] of Object.entries(columnData)) {
                if (['id', 'tableId', 'createdAt', 'updatedAt'].includes(columnId)) continue;
                updatedRow[columnId] =
                    cellData !== null && typeof cellData === 'object'
                        ? { ...(cellData as Record<string, unknown>) }
                        : cellData;
            }
            const newData = [...prevData];
            newData[index] = updatedRow;
            return newData;
        },
        []
    );

    /**
     * True while the grid has an editor open on this cell. Read from AG Grid's own
     * state (getEditingCells) at event time, so there is no second flag to keep in sync.
     */
    const isCellBeingEdited = useCallback(
        (rowId: string, columnId: string): boolean => {
            const api = gridApiRef.current;
            if (!api) return false;
            return api.getEditingCells().some((cell) => {
                if (cell.column?.getColId() !== columnId) return false;
                const node = cell.rowPinned ? undefined : api.getDisplayedRowAtIndex(cell.rowIndex);
                return node?.data?.id === rowId;
            });
        },
        [gridApiRef]
    );

    /** Patches cells in `data`. `cell` is the full cell object from the event's `rows`, when it carries one. */
    const writeCells = useCallback((changes: PendingCellChange[]) => {
        if (changes.length === 0) return;
        setData((prev) => {
            const byRow = new Map<string, PendingCellChange[]>();
            for (const item of changes) {
                byRow.set(item.change.rowId, [...(byRow.get(item.change.rowId) ?? []), item]);
            }
            let changed = false;
            const next = prev.map((row) => {
                const items = byRow.get(row.id);
                if (!items) return row;
                changed = true;
                const nextRow = { ...row };
                for (const { change, cell } of items) {
                    const existing = nextRow[change.columnId];
                    nextRow[change.columnId] = {
                        ...(existing !== null && typeof existing === "object" ? (existing as Record<string, unknown>) : {}),
                        ...(cell ?? {}),
                        value: change.value,
                    };
                }
                return nextRow;
            });
            return changed ? next : prev;
        });
    }, []);

    /**
     * AG Grid closes an editor: a cancelled one takes the newer remote value that arrived meanwhile,
     * a committed one drops it (the local write is the later one).
     */
    const handleEditingStopped = (event: EditingStoppedEvent) => {
        const rowId = event.node?.data?.id;
        const columnId = event.column?.getColId();
        if (!rowId || !columnId) return;
        const key: CellKey = `${rowId}:${columnId}`;
        const pending = pendingRemoteRef.current.get(key);
        if (!pending) return;
        pendingRemoteRef.current.delete(key);
        if (!event.valueChanged) writeCells([pending]);
        if (pendingRemoteRef.current.size === 0) {
            gridApiRef.current?.removeEventListener("cellEditingStopped", editingStoppedListener);
        }
    };
    const handleEditingStoppedRef = useRef(handleEditingStopped);
    handleEditingStoppedRef.current = handleEditingStopped;
    // One stable function registered with AG Grid; it forwards to the latest handler.
    const editingStoppedListener = useRef((event: EditingStoppedEvent) => handleEditingStoppedRef.current(event)).current;

    /**
     * Applies versioned `cell_updated` cells: drops stale ones, patches the rest in place.
     * The event's `rows` (workflow runs) carries status and error text, so those are kept too.
     */
    const applyCellChanges = useCallback(
        (event: RowUpdatedEvent) => {
            const versioned = (event.cells ?? []).filter((c) => shouldApply(seenCellVersionsRef.current, c));
            if (versioned.length === 0) return;
            const items: PendingCellChange[] = versioned.map((change) => ({
                change,
                cell: event.rows?.[change.rowId]?.[change.columnId] as Record<string, unknown> | undefined,
            }));

            const started = new Set<string>();
            for (const { change, cell } of items) {
                if (cell?.status === "processing" || cell?.status === "queued") started.add(change.columnId);
            }
            if (started.size > 0) onCellsStartedRef.current?.([...started]);

            const apply: PendingCellChange[] = [];
            for (const item of items) {
                const { rowId, columnId } = item.change;
                if (isCellBeingEdited(rowId, columnId)) {
                    // An open editor keeps the user's text; the remote value waits for the editor to close.
                    pendingRemoteRef.current.set(`${rowId}:${columnId}`, item);
                    gridApiRef.current?.addEventListener("cellEditingStopped", editingStoppedListener);
                } else {
                    apply.push(item);
                }
            }
            writeCells(apply);

            const rowPayload = new Map<string, TableRowData>();
            for (const { change, cell } of apply) {
                if (!cell) continue;
                const row = rowPayload.get(change.rowId) ?? ({ id: change.rowId } as TableRowData);
                row[change.columnId] = cell;
                rowPayload.set(change.rowId, row);
            }
            if (rowPayload.size > 0) reconcileOptimisticFromRows([...rowPayload.values()]);
        },
        [gridApiRef, isCellBeingEdited, reconcileOptimisticFromRows, writeCells, editingStoppedListener]
    );

    const handleSSERowUpdated = useCallback(
        (event: RowUpdatedEvent) => {
            if (event.tableId !== tableId) return;
            if (event.eventType === 'cell_updated' && Array.isArray(event.cells) && event.cells.length > 0) {
                applyCellChanges(event);
                return;
            }

            if (event.eventType === 'row_deleted') {
                const deletedIds = new Set(event.rowIds);
                setData(prev => prev.filter(row => !deletedIds.has(row.id)));
                if (deletedIds.size > 0) onRowsDeletedRef.current?.(event.tableId, event.rowIds);
                // The event may arrive after the delete refetch or include rows outside this view.
                scheduleSSERefresh();
                return;
            }

            const started = new Set<string>();
            for (const columns of Object.values(event.rows ?? {})) {
                for (const [columnId, cell] of Object.entries(columns ?? {})) {
                    if (cell?.status === 'processing' || cell?.status === 'queued') started.add(columnId);
                }
            }
            if (started.size > 0) onCellsStartedRef.current?.([...started]);

            if (getFilterForApi() || appliedSearchRef.current) {
                if (event.eventType === 'row_added' && !event.rows && event.tableId === tableId) {
                    onBulkRowsAddedRef.current?.(event.tableId);
                    void loadTableMetadata();
                }
                scheduleSSERefresh();
                return;
            }

            if (event.eventType === 'row_updated') {
                const now = Date.now();
                const shouldSuppressRefresh =
                    bulkUpdateInFlightRef.current ||
                    now - lastBulkMutationAtRef.current < BULK_SSE_REFRESH_SUPPRESS_MS;
                if (shouldSuppressRefresh) return;

            }

            if (!event.rows) {
                // Bulk CSV imports publish row_added without embedded rows so clients refresh
                // both columns (metadata) and rows from the server.
                if (event.eventType === 'row_added') {
                    onBulkRowsAddedRef.current?.(event.tableId);
                    void loadTableMetadata();
                    scheduleSSERefresh();
                }
                return;
            }

            const rowPayload = Object.entries(event.rows).map(([rowId, columns]) => ({
                ...columns, id: rowId,
            } as TableRowData));
            if (rowPayload.length === 0) return;

            const loadedIds = new Set(dataRef.current.map(({ id }) => id));
            if (event.eventType === 'row_added' || rowPayload.some(({ id }) => !loadedIds.has(id))) {
                scheduleSSERefresh();
            }

            // A replayed insert or an update outside the loaded page cannot change the local total.
            setData(prev => rowPayload.reduce((rows, row) => mergeRowCells(rows, row.id, row), prev));
            reconcileOptimisticFromRows(rowPayload);
        },
        [applyCellChanges, getFilterForApi, loadTableMetadata, mergeRowCells, reconcileOptimisticFromRows, scheduleSSERefresh, tableId]
    );

    useEffect(() => {
        return () => {
            if (pendingSSERefreshRef.current) {
                clearTimeout(pendingSSERefreshRef.current);
                pendingSSERefreshRef.current = null;
            }
            if (postBulkFallbackRefreshRef.current) {
                clearTimeout(postBulkFallbackRefreshRef.current);
                postBulkFallbackRefreshRef.current = null;
            }
        };
    }, []);

    /** Shared by the SSE handler and the REST fallback poll: marks a jobId resolved and clears its columns. */
    const resolveJobCompletion = useCallback(
        (jobId: string, status: 'completed' | 'failed' | 'cancelled', errorMessage?: string) => {
            if (settledJobIdsRef.current.includes(jobId)) {
                summarizedJobsRef.current.delete(jobId);
                return;
            }
            let isDatasourceRun = false;
            const dropped: string[] = [];
            for (const [colId, jobs] of pendingJobsByColumnRef.current) {
                if (!jobs.delete(jobId) || jobs.size > 0) continue;
                const col = tableDataRef.current?.columns?.find(c => c.id === colId);
                if (col?.columnType === 'datasource') {
                    isDatasourceRun = true;
                }
                pendingJobsByColumnRef.current.delete(colId);
                progressByColumnRef.current.delete(colId);
                dropped.push(colId);
            }

            const runColsForJob = runColumnsRef.current
                .filter((column) => column.jobId === jobId)
                .map((column) => column.columnId);
            for (const colId of runColsForJob) {
                if (!dropped.includes(colId)) {
                    dropped.push(colId);
                    progressByColumnRef.current.delete(colId);
                }
            }

            pendingJobsRef.current.delete(jobId);
            rememberSettledJobs([jobId]);

            if (pendingJobsRef.current.size === 0) {
                const leftover = runColumnsRef.current.map((column) => column.columnId);
                rememberSettled([...dropped, ...leftover]);
                progressByColumnRef.current.clear();
                replaceRunColumns([]);
                setIsRunning(false);
                setRunningRowCount(null);
                setPollingColumnIds([]);
            } else {
                rememberSettled(dropped);
                const drop = new Set(dropped);
                replaceRunColumns(runColumnsRef.current.filter((column) => !drop.has(column.columnId)).map((column) => {
                    const jobs = pendingJobsByColumnRef.current.get(column.columnId);
                    return column.jobId === jobId || jobs?.size === 1
                        ? { ...column, jobId: jobs?.size === 1 ? jobs.values().next().value : undefined }
                        : column;
                }));
                if (drop.size > 0) setPollingColumnIds((prev) => prev.filter((id) => !drop.has(id)));
            }

            invalidateRunTags();

            if (isDatasourceRun && status === 'completed') {
                refreshTableData();
            }

            const summarized = summarizedJobsRef.current.delete(jobId);
            if (!summarized && status === 'failed') {
                toast.error(errorMessage ?? 'Run failed');
            } else if (!summarized && status === 'cancelled') {
                toast.info('Run was cancelled');
            }
        },
        [invalidateRunTags, refreshTableData, rememberSettled, rememberSettledJobs, replaceRunColumns]
    );

    const handleSSEExecutionStatus = useCallback(
        (event: ExecutionStatusEvent) => {
            resolveJobCompletion(event.jobId, event.status, event.errorMessage);
        },
        [resolveJobCompletion]
    );

    const handleSSEJobProgress = useCallback((event: JobProgressEvent) => {
        if (!event?.columnId || !event?.jobId || settledJobIdsRef.current.includes(event.jobId)) return;
        const { columnId, jobId } = event;
        const { expected, batches } = columnProgress(columnId);
        const previous = batches.get(jobId);
        if (previous?.reason || (!event.reason && previous && event.done < previous.done)) return;
        batches.set(jobId, event);

        const column = tableDataRef.current?.columns?.find((item) => item.id === columnId);
        const columnJobs = pendingJobsByColumnRef.current.get(columnId) ?? new Set<string>();
        if (event.reason) {
            columnJobs.delete(jobId);
            const stillMapped = [...pendingJobsByColumnRef.current.values()].some((jobs) => jobs.has(jobId));
            if (!stillMapped) {
                pendingJobsRef.current.delete(jobId);
                rememberSettledJobs([jobId]);
            }
        } else {
            columnJobs.add(jobId);
            pendingJobsByColumnRef.current.set(columnId, columnJobs);
            pendingJobsRef.current.add(jobId);
            forgetSettled(columnId);
            setIsRunning(true);
            setPollingColumnIds((prev) => (prev.includes(columnId) ? prev : [...prev, columnId]));
        }

        const terminal = Boolean(event.reason) && columnJobs.size === 0;
        const allBatches = [...batches.values()];
        const sum = (field: 'done' | 'total' | 'found' | 'noMatch' | 'failed' | 'notRun' | 'spent') =>
            allBatches.reduce((count, batch) => count + (batch[field] ?? 0), 0);
        // Progress events cover one batch. Keep the full total until every batch reports.
        const waiting = [...columnJobs].some(id => !batches.has(id));
        const total = waiting ? Math.max(expected, sum('total')) : sum('total');
        const stoppedBatch = allBatches.find((batch) => batch.reason && batch.reason !== 'finished');
        const applied = applyJobProgress(runColumnsRef.current, {
            ...event,
            reason: terminal ? (stoppedBatch?.reason ?? event.reason) : undefined,
            done: sum('done'), total, found: sum('found'), noMatch: sum('noMatch'),
            failed: sum('failed'), notRun: sum('notRun'), spent: sum('spent'),
        }, columnRunName(column));

        if (!applied.finished) {
            const activeJobId = columnJobs.size === 1 ? columnJobs.values().next().value : undefined;
            replaceRunColumns(applied.columns.map((item) => item.columnId === columnId ? { ...item, jobId: activeJobId } : item));
            if (event.reason || (event.total > 0 && event.done >= event.total)) invalidateRunTags();
            return;
        }

        progressByColumnRef.current.delete(columnId);
        pendingJobsByColumnRef.current.delete(columnId);
        replaceRunColumns(applied.columns);
        rememberSettled([columnId]);
        setPollingColumnIds((prev) => prev.filter((id) => id !== columnId));
        if (pendingJobsRef.current.size === 0) {
            setIsRunning(false);
            setRunningRowCount(null);
        }
        invalidateRunTags();
        // Only the action column gets a summary for a multi-output action.
        if (summarizeRunsRef.current && !column?.parentColumnId) {
            summarizedJobsRef.current.add(jobId);
            onRunFinishedRef.current?.(applied.finished);
        }
    }, [columnProgress, forgetSettled, invalidateRunTags, rememberSettled, rememberSettledJobs, replaceRunColumns]);

    /**
     * REST fallback for jobs registered via handlePollTableRows or SSE progress. The SSE
     * execution_status event is a one-shot signal that can fire (and be lost) before this table
     * has mounted and subscribed (Guided Setup starts a run and then navigates here), or while
     * the connection is down (laptop sleep). While any job is pending, ask the server which of
     * the table's jobs are still active, in one request, and resolve the ones that are not.
     */
    useEffect(() => {
        if (!isRunning && pollingColumnIds.length === 0) return;
        if (!tableId) return;

        let cancelled = false;
        // Report a failing poll once per failure streak, not on every 4s retry.
        let failing = false;

        const pollOnce = async () => {
            // Only jobs tracked before the request: a job added meanwhile may not be in the answer yet.
            const tracked = Array.from(pendingJobsRef.current);
            if (tracked.length === 0) return;
            try {
                const active = new Set(await getActiveJobIds(tableId));
                failing = false;
                if (cancelled) return;
                const finished = tracked.filter((jobId) => !active.has(jobId) && pendingJobsRef.current.has(jobId));
                if (finished.length > 0) {
                    finished.forEach((jobId) => resolveJobCompletion(jobId, 'completed'));
                    invalidateRunTags();
                    void refreshTableData();
                }
            } catch (error) {
                if (!failing) Sentry.captureException(error);
                failing = true;
            }
        };

        // Poll immediately: a job can already be finished (its one-shot SSE event
        // missed) by the time this table registers it, so don't wait a full interval.
        void pollOnce();
        const intervalId = setInterval(pollOnce, JOB_STATUS_POLL_INTERVAL_MS);
        return () => {
            cancelled = true;
            clearInterval(intervalId);
        };
    }, [tableId, getActiveJobIds, invalidateRunTags, refreshTableData, resolveJobCompletion, pollingColumnIds, isRunning]);

    const { disconnect: disconnectSSE, connectionState: liveUpdatesState } = useSSE(
        tableId ? `/tables/${tableId}/subscribe` : '',
        {
            onConnected: () => {
                if (sseConnectedOnceRef.current) {
                    // Events sent while the stream was down are gone, so load the rows again.
                    void refreshTableData();
                    invalidateRunTags();
                }
                sseConnectedOnceRef.current = true;
            },
            onClose: () => {
                console.info("[SSE] closed by server/stream ended", {
                    tableId,
                    at: new Date().toISOString(),
                });
            },
            onError: (e) => console.warn("[SSE] error", e),
            onOpen: () => console.info("[SSE] opened", new Date().toISOString()),
            onRowUpdated: handleSSERowUpdated,
            onExecutionStatus: handleSSEExecutionStatus,
            onJobProgress: handleSSEJobProgress,
            autoConnect: Boolean(tableId),
            maxReconnectAttempts: Infinity,
        }
    );

    const scrollRequestRef = useRef<boolean>(false);

    const handleScroll = useCallback(
        async (scrollTop: number, scrollHeight: number, clientHeight: number) => {
            if (!tableId) return;

            const scrollableHeight = scrollHeight - clientHeight;
            const scrollPercentage = scrollableHeight > 0 ? (scrollTop / scrollableHeight) * 100 : 0;
            const shouldLoadMore =
                scrollPercentage >= 70 && currentPage < totalPages && !isLoadingPage && !scrollRequestRef.current;

            if (!shouldLoadMore) return;

            scrollRequestRef.current = true;
            setIsLoadingPage(true);
            setIsLoadingMore(true);

            try {
                const nextPage = currentPage + 1;
                const search = getAppliedSearch();
                const filter = getFilterForApi();
                const sort = getAppliedSort();
                const result = await getTableRows(tableId, nextPage, pageSize, search, sort.sortBy, sort.sortOrder, filter);
                if (activeTableRef.current !== tableId || !isCurrentSearch(search) || getAppliedSort() !== sort ||
                    JSON.stringify(getFilterForApi()) !== JSON.stringify(filter)) return;

                seedRowVersions(seenCellVersionsRef.current, result.data);
                setData(prev => [...prev, ...result.data]);
                setCurrentPage(nextPage);
            } catch (error) {
                Sentry.captureException(error);
            } finally {
                setIsLoadingPage(false);
                setIsLoadingMore(false);
                setTimeout(() => {
                    scrollRequestRef.current = false;
                }, scrollGuardResetDelayMs);
            }
        },
        [
            tableId,
            currentPage,
            totalPages,
            isLoadingPage,
            getTableRows,
            pageSize,
            getAppliedSearch,
            getAppliedSort,
            isCurrentSearch,
            getFilterForApi,
            scrollGuardResetDelayMs,
        ]
    );

    const onSearch = useCallback(
        async (value: string) => {
            if (!tableId) return;
            const requestId = ++latestSearchRequestRef.current;
            setLoading(true);
            try {
                for (;;) {
                    const sort = sortRef.current;
                    const filter = getFilterForApi();
                    const filterKey = JSON.stringify(filter);
                    const result = await getTableRows(tableId, 1, pageSize, value, sort.sortBy, sort.sortOrder, filter);
                    if (activeTableRef.current !== tableId || requestId !== latestSearchRequestRef.current) return false;
                    // A view can change the filter and sort while this search is pending.
                    if (sortRef.current !== sort || JSON.stringify(getFilterForApi()) !== filterKey) continue;

                    appliedSearchRef.current = value;
                    setAppliedSearch(value);
                    reconcileOptimisticFromRows(result.data);
                    resetSeenVersions(result.data);
                    setData(applyOptimisticOverlay(result.data));
                    setTotalPages(result.pagination.totalPages);
                    setTotalRows(result.pagination.total);
                    setCurrentPage(1);
                    return true;
                }
            } catch (error) {
                if (activeTableRef.current === tableId && requestId === latestSearchRequestRef.current) {
                    toast.error('Search failed. Press Enter to retry.');
                }
                Sentry.captureException(error);
                return false;
            } finally {
                if (requestId === latestSearchRequestRef.current) {
                    setLoading(false);
                }
            }
        },
        [applyOptimisticOverlay, getFilterForApi, getTableRows, pageSize, reconcileOptimisticFromRows, tableId]
    );

    const handleSort = useCallback(
        async (columnId: string, order: 'asc' | 'desc') => {
            if (!tableId) return;

            const column = tableData?.columns?.find(col => col.id === columnId);
            const columnName = column?.displayName || column?.name || 'column';

            const requestId = ++latestSortRequestRef.current;
            const isCurrent = () => activeTableRef.current === tableId && requestId === latestSortRequestRef.current;
            setLoading(true);
            try {
                for (;;) {
                    const search = getAppliedSearch();
                    const filter = getFilterForApi();
                    const filterKey = JSON.stringify(filter);
                    const result = await getTableRows(tableId, 1, pageSize, search, columnId, order, filter);
                    if (!isCurrent()) return;
                    if (!isCurrentSearch(search) || JSON.stringify(getFilterForApi()) !== filterKey) continue;

                    setSort(columnId, order);
                    reconcileOptimisticFromRows(result.data);
                    resetSeenVersions(result.data);
                    setData(applyOptimisticOverlay(result.data));
                    setTotalPages(result.pagination.totalPages);
                    setTotalRows(result.pagination.total);
                    setCurrentPage(1);
                    toast.success(`Sorted by ${columnName} (${order === 'asc' ? 'A-Z' : 'Z-A'})`);
                    return;
                }
            } catch (error) {
                if (!isCurrent()) return;
                Sentry.captureException(error);
                toast.error('Failed to sort table. Please try again.');
            } finally {
                if (isCurrent()) setLoading(false);
            }
        },
        [
            tableId,
            tableData?.columns,
            applyOptimisticOverlay,
            getAppliedSearch,
            isCurrentSearch,
            getFilterForApi,
            getTableRows,
            pageSize,
            reconcileOptimisticFromRows,
            setSort,
        ]
    );

    const handleCellUpdate = useCallback(
        async (rowId: string, columnId: string, value: any) => {
            if (!tableId) return;
            try {
                const updatedRow = await updateCellValue(tableId, rowId, columnId, value);
                const writtenVersion = updatedRow.data?.rowVersion;
                // The response is a snapshot of the row at writtenVersion. Cells an event already moved past it
                // (this one, a sibling, or one the snapshot lacks) keep the grid's value (QA-005). Judged against
                // the versions as they were before our own write is recorded below.
                const seenBefore = new Map(seenCellVersionsRef.current);
                // A remote value parked while the editor was open stays parked when it is newer than our write.
                const editedIsNewer =
                    typeof writtenVersion === 'number' &&
                    supersededColumns(seenBefore, rowId, [columnId], writtenVersion).length > 0;
                if (!editedIsNewer) pendingRemoteRef.current.delete(`${rowId}:${columnId}`);
                if (typeof writtenVersion === 'number') {
                    recordLocalWrite(seenCellVersionsRef.current, rowId, columnId, writtenVersion);
                }
                if (updatedRow.data) {
                    setData(prevData => {
                        const index = prevData.findIndex(row => row.id === updatedRow.data.id);
                        if (index !== -1) {
                            const newer =
                                typeof writtenVersion === 'number'
                                    ? supersededColumns(seenBefore, rowId, Object.keys(prevData[index]), writtenVersion)
                                    : [];
                            const newData = [...prevData];
                            newData[index] = keepCells(prevData[index], updatedRow.data, newer);
                            return newData;
                        }
                        return prevData;
                    });
                } else {
                    toast.error(updatedRow.message ?? 'Failed to update cell. Please try again.');
                    Sentry.captureMessage(`Cell update failed: ${updatedRow.message}`, 'error');
                }
            } catch (error) {
                toast.error(errorMessage(error, 'Failed to update cell. Please try again.'));
                Sentry.captureException(error);
            }
        },
        [tableId, updateCellValue]
    );

    const handleBulkCellUpdate = useCallback(
        async (edits: BulkCellEdit[]) => {
            if (!tableId || edits.length === 0) return;

            rememberOptimisticBulkEdits(edits);
            bulkUpdateInFlightRef.current = true;
            lastBulkMutationAtRef.current = Date.now();

            try {
                let totalFailed = 0;
                let needsFallbackRefresh = false;

                for (let offset = 0; offset < edits.length; offset += MAX_BULK_UPDATE_CHUNK) {
                    const chunk = edits.slice(offset, offset + MAX_BULK_UPDATE_CHUNK);
                    const payload = {
                        clientRequestId: crypto.randomUUID(),
                        source: "paste" as const,
                        atomic: false,
                        edits: chunk,
                    };

                    const response = await bulkUpdateCells(tableId, payload);
                    const updatedRows = Array.isArray(response?.updatedRows) ? response.updatedRows : [];
                    const errors = Array.isArray(response?.errors) ? response.errors : [];
                    totalFailed += errors.length;

                    // Cells an event already moved past the bulk response's row version keep the grid's value.
                    const newerByRow = new Map<string, string[]>();
                    for (const row of updatedRows) {
                        const version = response?.rowVersions?.[row.id];
                        if (typeof version === 'number') {
                            newerByRow.set(row.id, supersededColumns(seenCellVersionsRef.current, row.id, Object.keys(row), version));
                        }
                    }

                    if (response?.rowVersions) {
                        const failed = new Set(errors.map((e) => `${e.rowId}:${e.columnId}`));
                        for (const edit of chunk) {
                            const version = response.rowVersions[edit.rowId];
                            if (typeof version !== 'number' || failed.has(`${edit.rowId}:${edit.columnId}`)) continue;
                            recordLocalWrite(seenCellVersionsRef.current, edit.rowId, edit.columnId, version);
                        }
                    }

                    if (Array.isArray(updatedRows) && updatedRows.length > 0) {
                        reconcileOptimisticFromRows(updatedRows);
                        setData(prevData => {
                            const indexById = new Map(prevData.map((row, index) => [row.id, index]));
                            const next = [...prevData];
                            for (const row of updatedRows) {
                                const idx = indexById.get(row.id);
                                if (idx === undefined) continue;
                                const prevRow = next[idx];
                                // Bulk API may return partial rows (only changed cells).
                                // Merge into existing row instead of replacing entire row.
                                next[idx] = {
                                    ...prevRow,
                                    ...keepCells(prevRow, row, newerByRow.get(row.id) ?? []),
                                };
                            }
                            dataRef.current = next;
                            return next;
                        });
                    } else {
                        needsFallbackRefresh = true;
                        // Fallback when backend does not return updatedRows: patch edited values locally.
                        setData(prevData => {
                            const byRow = new Map<string, Record<string, unknown>>();
                            for (const edit of chunk) {
                                const current = byRow.get(edit.rowId) ?? {};
                                current[edit.columnId] = edit.value;
                                byRow.set(edit.rowId, current);
                            }

                            const next = prevData.map((row) => {
                                const changes = byRow.get(row.id);
                                if (!changes) return row;
                                const nextRow = { ...row };
                                for (const [columnId, value] of Object.entries(changes)) {
                                    nextRow[columnId] = {
                                        ...(typeof nextRow[columnId] === "object" && nextRow[columnId] !== null
                                            ? nextRow[columnId]
                                            : {}),
                                        value,
                                    };
                                }
                                return nextRow;
                            });
                            dataRef.current = next;
                            return next;
                        });
                    }
                }

                if (needsFallbackRefresh) {
                    // Ensure eventual server truth is applied (backend normalization/rejections)
                    // once the SSE suppression window passes.
                    if (postBulkFallbackRefreshRef.current) {
                        clearTimeout(postBulkFallbackRefreshRef.current);
                    }
                    postBulkFallbackRefreshRef.current = setTimeout(() => {
                        postBulkFallbackRefreshRef.current = null;
                        void refreshTableData();
                    }, BULK_SSE_REFRESH_SUPPRESS_MS + 150);
                }

                if (totalFailed > 0) {
                    toast.error(
                        totalFailed === 1
                            ? "1 cell could not be updated."
                            : `${totalFailed} cells could not be updated.`
                    );
                }
            } catch (error) {
                toast.error("Failed to update pasted cells. Please try again.");
                Sentry.captureException(error);
            } finally {
                bulkUpdateInFlightRef.current = false;
                lastBulkMutationAtRef.current = Date.now();
            }
        },
        [bulkUpdateCells, reconcileOptimisticFromRows, refreshTableData, rememberOptimisticBulkEdits, tableId]
    );

    const handleTabularPaste = useCallback(
        async (startRowIndex: number, startColId: string, matrix: string[][]) => {
            if (!tableId || startRowIndex < 0 || matrix.length === 0) return;

            const api = gridApiRef?.current ?? null;
            const columns = tableDataRef.current?.columns ?? [];
            const targetColumns = resolveEditableStaticColumns(
                columns,
                startColId,
                canEditCells,
                api
            );
            if (targetColumns.length === 0) return;

            const currentRows = dataRef.current;
            const hasGridFilter = Boolean(
                api?.isAnyFilterPresent?.() ||
                api?.isQuickFilterPresent?.() ||
                api?.isColumnFilterPresent?.()
            );
            const isFilterActive = hasGridFilter || isFilteredRef.current;
            const existingRowCount =
                api && typeof api.getDisplayedRowCount === "function"
                    ? api.getDisplayedRowCount()
                    : currentRows.length;
            // New rows only when every real row is loaded and no filter hides any;
            // otherwise paste past the loaded rows would land at the server end.
            const canCreateRows = !isFilterActive && existingRowCount >= totalRowsRef.current;
            const overflowRows = Math.max(0, startRowIndex + matrix.length - existingRowCount);
            const neededRows = canCreateRows ? overflowRows : 0;
            if (!canCreateRows && overflowRows > 0) {
                toast.error(
                    `${Math.min(overflowRows, matrix.length)} row${overflowRows === 1 ? "" : "s"} not pasted: they are past the loaded or filtered rows.`
                );
            }
            const createdRows: TableRowData[] = [];

            if (neededRows > 0) {
                if (!createRow) {
                    toast.error("Failed to create rows for pasted data. Please try again.");
                    return;
                }

                bulkUpdateInFlightRef.current = true;
                lastBulkMutationAtRef.current = Date.now();
                try {
                    let remaining = neededRows;
                    while (remaining > 0) {
                        const chunkSize = Math.min(remaining, MAX_CREATE_ROWS_CHUNK);
                        const response = await createRow(tableId, chunkSize);
                        const items = Array.isArray(response?.data) ? response.data : [];
                        for (const item of items) {
                            if (typeof item === "string") {
                                createdRows.push({ id: item } as TableRowData);
                            } else if (
                                item &&
                                typeof item === "object" &&
                                typeof (item as { id?: unknown }).id === "string"
                            ) {
                                createdRows.push(item as unknown as TableRowData);
                            }
                        }
                        remaining -= chunkSize;
                    }
                } catch (error) {
                    if (createdRows.length > 0) {
                        setData((prev) => {
                            const next = [...prev, ...createdRows];
                            dataRef.current = next;
                            return next;
                        });
                        setTotalRows((prev) => prev + createdRows.length);
                    }
                    bulkUpdateInFlightRef.current = false;
                    lastBulkMutationAtRef.current = Date.now();
                    toast.error("Failed to create rows for pasted data. Please try again.");
                    Sentry.captureException(error);
                    return;
                }

                if (createdRows.length > 0) {
                    setData((prev) => {
                        const next = [...prev, ...createdRows];
                        dataRef.current = next;
                        return next;
                    });
                    setTotalRows((prev) => prev + createdRows.length);
                }
            }

            const useDisplayedLookup = Boolean(api && typeof api.getDisplayedRowAtIndex === "function");
            const edits: BulkCellEdit[] = [];
            let rejectedNumber = false;
            for (let r = 0; r < matrix.length; r++) {
                const targetIndex = startRowIndex + r;
                const targetRow =
                    targetIndex >= existingRowCount
                        ? createdRows[targetIndex - existingRowCount]
                        : useDisplayedLookup
                            ? api!.getDisplayedRowAtIndex(targetIndex)?.data
                            : currentRows[targetIndex];
                if (!targetRow?.id) continue;
                const rowValues = matrix[r];
                for (let c = 0; c < rowValues.length && c < targetColumns.length; c++) {
                    const column = targetColumns[c];
                    const value = column.dataType === "number" ? parseGridNumber(rowValues[c]) : rowValues[c];
                    if (value === undefined) {
                        rejectedNumber = true;
                        continue;
                    }
                    edits.push({ rowId: targetRow.id, columnId: column.id, value });
                }
            }

            if (rejectedNumber) {
                toast.error("Some numbers could not be pasted. Use a text column for long IDs.");
            }
            if (edits.length === 0) {
                bulkUpdateInFlightRef.current = false;
                lastBulkMutationAtRef.current = Date.now();
                return;
            }

            await handleBulkCellUpdate(edits);
        },
        [canEditCells, createRow, gridApiRef, handleBulkCellUpdate, tableId]
    );

    const handleRowUpdate = useCallback((updatedRow: TableRowData) => {
        setData(prevData => {
            const index = prevData.findIndex(row => row.id === updatedRow.id);
            if (index !== -1) {
                const newData = [...prevData];
                newData[index] = updatedRow;
                return newData;
            }
            return prevData;
        });
    }, []);

    const handleColumnsChange = useCallback(async (newColumns: TableColumn[]) => {
        setTableData(prev => {
            if (!prev) return null;
            return { ...prev, columns: newColumns };
        });
    }, []);

    const handlePollTableRows = useCallback(
        (_pollInterval: number, targetType: string, targetIds: string[], jobId?: string | string[], rowCount?: number) => {
            // The completion event can reach the browser before the run response.
            const returnedIds = Array.isArray(jobId) ? jobId : jobId ? [jobId] : [];
            const jobIds = returnedIds.filter((id) => !settledJobIdsRef.current.includes(id));
            if (returnedIds.length > 0 && jobIds.length === 0) return;

            setIsRunning(true);
            setRunningRowCount(rowCount ?? null);
            if (targetType === 'table') {
                settledColumnIdsRef.current = [];
                setSettledColumnIds([]);
            } else {
                targetIds.forEach(forgetSettled);
            }
            jobIds.forEach(id => pendingJobsRef.current.add(id));
            if (targetType === 'jobColumn' && jobIds.length > 0) {
                targetIds.forEach(colId => {
                    const jobs = pendingJobsByColumnRef.current.get(colId) ?? new Set<string>();
                    jobIds.forEach(id => jobs.add(id));
                    pendingJobsByColumnRef.current.set(colId, jobs);
                    // A multi-column estimate counts cells across all selected columns.
                    if (targetIds.length === 1 && rowCount) columnProgress(colId).expected = rowCount;
                });
            }

            if (targetType === 'jobColumn' && targetIds.length > 0) {
                setPollingColumnIds((prev) => {
                    const next = new Set(prev);
                    for (const id of targetIds) next.add(id);
                    return [...next];
                });
            }
        },
        [columnProgress, forgetSettled]
    );

    const registerActiveJobs = useCallback(
        (jobs: Array<{ jobId?: string; columnIds?: string[]; columns?: Record<string, ActiveJobColumnProgress> }>) => {
            if (!Array.isArray(jobs) || jobs.length === 0) return;
            const newlyPolledCols: string[] = [];
            let addedAny = false;
            for (const job of jobs) {
                const jid = job.jobId;
                if (!jid || settledJobIdsRef.current.includes(jid) || pendingJobsRef.current.has(jid)) {
                    continue;
                }
                const colIds = Array.isArray(job.columnIds) ? job.columnIds : [];
                if (colIds.length > 0 && colIds.every((id) => settledColumnIdsRef.current.includes(id))) {
                    continue;
                }
                pendingJobsRef.current.add(jid);
                addedAny = true;
                for (const colId of colIds) {
                    if (settledColumnIdsRef.current.includes(colId)) continue;
                    const jobsForCol = pendingJobsByColumnRef.current.get(colId) ?? new Set<string>();
                    jobsForCol.add(jid);
                    pendingJobsByColumnRef.current.set(colId, jobsForCol);
                    newlyPolledCols.push(colId);
                }
            }
            for (const colId of pendingJobsByColumnRef.current.keys()) {
                const restored = restoredProgress({ jobs }, colId);
                if (!restored) continue;
                const progress = columnProgress(colId);
                progress.expected = Math.max(progress.expected, restored.total);
            }
            if (!addedAny) return;
            setIsRunning(true);
            if (newlyPolledCols.length > 0) {
                setPollingColumnIds((prev) => {
                    const next = new Set(prev);
                    for (const id of newlyPolledCols) next.add(id);
                    return [...next];
                });
            }
        },
        [columnProgress]
    );

    const hasProcessorColumns = useMemo(() => {
        return (
            tableData?.columns?.some(col => {
                const columnType = col.columnType || col.type;
                return columnType === "processor" || columnType === "derived" || columnType === "out";
            }) || false
        );
    }, [tableData?.columns]);

    const clearRunningState = useCallback(() => {
        const settled = [
            ...runColumnsRef.current.map((column) => column.columnId),
            ...pendingJobsByColumnRef.current.keys(),
        ];
        rememberSettled(settled);
        rememberSettledJobs([...pendingJobsRef.current]);
        replaceRunColumns([]);
        pendingJobsRef.current.clear();
        pendingJobsByColumnRef.current.clear();
        progressByColumnRef.current.clear();
        setIsRunning(false);
        setRunningRowCount(null);
        setPollingColumnIds([]);
    }, [rememberSettled, rememberSettledJobs, replaceRunColumns]);

    const handleCancelJobs = useCallback(
        async (cancelJobs: (tableId: string, jobId?: string) => Promise<any>, jobId?: string) => {
            if (!isAuthReady || !tableId) return;
            try {
                if (jobId) {
                    // Stop one run: clear only that job's columns, the way a cancelled job event does.
                    await cancelJobs(tableId, jobId);
                    resolveJobCompletion(jobId, 'cancelled');
                    // The job's own cancelled event can still arrive. It then skips the second toast.
                    summarizedJobsRef.current.add(jobId);
                    return;
                }
                await cancelJobs(tableId);
                clearRunningState();
                invalidateRunTags();
                toast.success('All running jobs have been cancelled');
            } catch (err) {
                if (isJobNotFoundError(err)) {
                    if (jobId) {
                        summarizedJobsRef.current.add(jobId);
                        resolveJobCompletion(jobId, 'completed');
                    } else {
                        clearRunningState();
                        invalidateRunTags();
                    }
                    void refreshTableData();
                    return;
                }
                handleError(err);
            }
        },
        [isAuthReady, tableId, clearRunningState, invalidateRunTags, refreshTableData, resolveJobCompletion]
    );

    return {
        liveUpdatesState,
        tableData,
        setTableData,
        tableDataRef,
        isMetadataLoading,
        loadTableMetadata,

        data,
        setData,
        currentPage,
        setCurrentPage,
        totalPages,
        setTotalPages,
        totalRows,
        totalRowsRef,
        setTotalRows,
        loading,
        setLoading,
        isLoadingPage,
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
        runColumns,
        settledColumnIds,
        settledJobIds,
        registerActiveJobs,
        clearRunningState,
        handlePollTableRows,
        hasProcessorColumns,
        appliedSearch,
        getAppliedSearch,
        getAppliedSort,
        refreshTableData,
        disconnectSSE,
        handleCancelJobs,
    };
}

