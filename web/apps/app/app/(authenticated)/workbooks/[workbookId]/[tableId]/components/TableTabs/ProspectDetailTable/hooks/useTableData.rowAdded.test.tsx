import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import type { ApiFilter, RowUpdatedEvent, TableRowData, TableView } from '@/services/types';

import type { GridApi } from 'ag-grid-community';
import { useTableRowOperations } from './useTableRowOperations';
import { useTableFilters } from './useTableFilters';
import { useTableViews } from './useTableViews';

type SSEOptions = {
  onRowUpdated?: (event: RowUpdatedEvent) => void;
};
let sse: SSEOptions = {};

vi.mock('../../hooks/useSSE', () => ({
  useSSE: (_url: string, options: SSEOptions) => {
    sse = options;
    return { disconnect: vi.fn(), connectionState: 'connected' };
  },
}));
vi.mock('@sentry/nextjs', () => ({ captureException: vi.fn(), captureMessage: vi.fn() }));
vi.mock('@repo/design-system/lib/utils', () => ({
  handleError: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

import { useTableData } from './useTableData';

beforeEach(() => {
  sse = {};
  vi.clearAllMocks();
});

function setup() {
  const getWorkspaceTable = vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } });
  const getTableRows = vi.fn().mockResolvedValue({ data: [], pagination: { total: 0, totalPages: 0 } });

  const onBulkRowsAdded = vi.fn();
  const args = {
    tableId: 't1',
    isAuthReady: true,
    pageSize: 50,
    scrollGuardResetDelayMs: 0,
    searchValue: '',
    getFilterForApi: () => null,
    getWorkspaceTable,
    onBulkRowsAdded,
    getTableRows,
    updateCellValue: vi.fn(),
    bulkUpdateCells: vi.fn(),
    getActiveJobIds: vi.fn().mockResolvedValue([]),
    gridApiRef: { current: null } as any,
  };

  const hook = renderHook(useTableData, { initialProps: args });
  return { ...hook, args, getWorkspaceTable, getTableRows };
}

it('reloads table metadata and refreshes rows when row_added arrives without embedded rows (CSV import SSE)', async () => {
  const { args: { onBulkRowsAdded }, getWorkspaceTable, getTableRows } = setup();

  await waitFor(() => {
    expect(getWorkspaceTable).toHaveBeenCalledTimes(1);
    expect(getTableRows).toHaveBeenCalledTimes(1);
  });

  getWorkspaceTable.mockClear();
  getTableRows.mockClear();

  act(() => {
    sse.onRowUpdated?.({
      eventType: 'row_added',
      tableId: 'stale',
      rowIds: ['r0'],
      timestamp: '2026-12-08T10:00:00Z',
    });
  });
  expect(onBulkRowsAdded).not.toHaveBeenCalled();
  getWorkspaceTable.mockClear();
  getTableRows.mockClear();

  act(() => {
    sse.onRowUpdated?.({
      eventType: 'row_added',
      tableId: 't1',
      rowIds: ['r1', 'r2'],
      timestamp: '2026-12-08T10:00:00Z',
    });
  });

  await waitFor(() => {
    expect(getWorkspaceTable).toHaveBeenCalledTimes(1);
    expect(getTableRows).toHaveBeenCalledTimes(1);
  });
  expect(onBulkRowsAdded).toHaveBeenCalledExactlyOnceWith('t1');
});

it('keeps refreshing the displayed search while typing or after a rejected search', async () => {
  const page = { data: [], pagination: { total: 0, totalPages: 0 } };
  const getTableRows = vi.fn().mockResolvedValue(page);
  const props = {
    tableId: 't1',
    isAuthReady: true,
    pageSize: 50,
    scrollGuardResetDelayMs: 0,
    searchValue: '',
    getFilterForApi: () => undefined,
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
    getTableRows,
    updateCellValue: vi.fn(),
    bulkUpdateCells: vi.fn(),
    getActiveJobIds: vi.fn().mockResolvedValue([]),
    gridApiRef: { current: null },
  };
  const { result, rerender } = renderHook(useTableData, { initialProps: props });
  await waitFor(() => expect(result.current.loading).toBe(false));
  await act(async () => { await result.current.onSearch('acme'); });
  rerender({ ...props, searchValue: 'pending' });
  getTableRows.mockRejectedValueOnce(new Error('offline'));
  await act(async () => { await result.current.onSearch('pending'); });
  await act(async () => { await result.current.refreshTableData(); });
  expect(getTableRows.mock.lastCall?.[3]).toBe('acme');
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

it.each([
  { first: 'search', source: 'filter', failCombined: false },
  { first: 'filter', source: 'filter', failCombined: false },
  { first: 'search', source: 'filter', failCombined: true },
  { first: 'filter', source: 'filter', failCombined: true },
  { first: 'search', source: 'view', failCombined: false },
  { first: 'filter', source: 'view', failCombined: false },
])('reconciles delayed search and $source when $first returns first and combined request fails: $failCombined', async ({ first, source, failCombined }) => {
  const page = (id: string, total: number) => ({ data: [{ id }], pagination: { total, totalPages: 1 } });
  const criteria: ApiFilter = {
    advancedFilter: { operator: 'and', conditions: [{ columnId: 'company', operator: 'contains', value: 'Acme' }] },
  };
  const view: TableView = {
    id: 'view1', name: 'Acme', createdByUserId: 'user1',
    createdAt: '', updatedAt: '', advancedFilter: criteria.advancedFilter,
    sortBy: 'company', sortOrder: 'desc',
  };
  const filterRules = [{ id: 'rule1', columnId: 'company', operator: 'contains' as const, value: 'Acme' }];
  const filterRows = deferred<ReturnType<typeof page>>();
  const searchRows = deferred<ReturnType<typeof page>>();
  const combinedRows = deferred<ReturnType<typeof page>>();
  const applied = { filter: undefined as ApiFilter | undefined };
  const getTableRows = vi.fn((_table: string, _page: number, _limit: number, search?: string, _sort?: string, _order?: string, filter?: ApiFilter) => {
    if (search && filter) return combinedRows.promise;
    if (search) return searchRows.promise;
    if (filter) return filterRows.promise;
    return Promise.resolve(page('initial', 10));
  });
  const base = {
    tableId: 't1', isAuthReady: true, pageSize: 50, scrollGuardResetDelayMs: 0,
    getFilterForApi: () => applied.filter,
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
    getTableRows, updateCellValue: vi.fn(), bulkUpdateCells: vi.fn(),
    getActiveJobIds: vi.fn().mockResolvedValue([]), gridApiRef: { current: null },
  };
  const deleteRows = vi.fn();
  const onFilterApplied = (filter?: ApiFilter) => { applied.filter = filter; };
  const { result } = renderHook(() => {
    const data = useTableData(base);
    const filters = useTableFilters({
      tableId: base.tableId, getTableRows, pageSize: 50, getAppliedSearch: data.getAppliedSearch,
      onFilterApplied, getAppliedSort: data.getAppliedSort,
      transformFilterToApiFormat: () => criteria,
      setData: data.setData, setLoading: data.setLoading,
      setCurrentPage: data.setCurrentPage, setTotalPages: data.setTotalPages,
      totalRows: data.totalRows, setTotalRows: data.setTotalRows,
    });
    const views = useTableViews({
      tableId: base.tableId, initialViews: [], pageSize: 50, getAppliedSearch: data.getAppliedSearch,
      onFilterApplied, getTableRows,
      createTableView: vi.fn(), updateTableView: vi.fn(), deleteTableView: vi.fn(),
      ...filters,
      sortBy: data.sortBy, sortOrder: data.sortOrder, setSort: data.setSort,
      setData: data.setData, setLoading: data.setLoading,
      setCurrentPage: data.setCurrentPage, setTotalPages: data.setTotalPages, setTotalRows: data.setTotalRows,
    });
    const selection = useTableRowOperations({
      data: data.data, totalRows: data.totalRows, tableId: base.tableId,
      isAuthReady: true, workspaceId: 'w1', deleteRows, filter: applied.filter,
      searchValue: data.appliedSearch, refreshFromPageOne: data.refreshTableData,
    });
    return { data, filters, views, selection };
  });
  await waitFor(() => expect(result.current.data.totalRows).toBe(10));
  act(() => {
    if (source === 'view') void result.current.views.applyView(view);
    else void result.current.filters.applyConditions(filterRules, 'and');
    void result.current.data.onSearch('acme');
  });

  const searchFirst = first === 'search';
  const firstRows = page(first, searchFirst ? 7 : 5);
  await act(async () => { (searchFirst ? searchRows : filterRows).resolve(firstRows); });
  expect(result.current.data.data).toEqual(firstRows.data);
  act(() => result.current.selection.selectionStateRef.current.onToggleSelectAll({
    refreshCells: vi.fn(),
    refreshHeader: vi.fn(),
  } as unknown as GridApi<TableRowData>));
  const firstScope = result.current.selection.getSelection();
  expect(firstScope).toEqual({ mode: 'all', excludedRowIds: [], ...(searchFirst ? { search: 'acme' } : { filter: criteria }) });

  await act(async () => { (searchFirst ? filterRows : searchRows).resolve(page('stale', 99)); });
  const [sortBy, sortOrder] = source === 'view' ? [view.sortBy, view.sortOrder] : [undefined, undefined];
  expect(getTableRows).toHaveBeenLastCalledWith('t1', 1, 50, 'acme', sortBy, sortOrder, criteria);
  expect(result.current.data.data).toEqual(firstRows.data);
  await act(async () => {
    if (failCombined) combinedRows.reject(new Error('offline'));
    else combinedRows.resolve(page('combined', 2));
  });

  if (failCombined) {
    expect(result.current.data.data).toEqual(firstRows.data);
    expect(result.current.selection.selectedRowCount).toBe(firstRows.pagination.total);
    expect(result.current.selection.getSelection()).toEqual(firstScope);
  } else {
    expect(result.current.data.data).toEqual([{ id: 'combined' }]);
    expect(result.current.data.totalRows).toBe(2);
    expect(result.current.data.appliedSearch).toBe('acme');
    expect(applied.filter).toEqual(criteria);
    if (source === 'view') expect(result.current.views.activeViewId).toBe(view.id);
    expect(result.current.selection.getSelection()).toBeNull();
  }
});

it('replays a delayed filter with the sort that committed while it was pending', async () => {
  const criteria: ApiFilter = {
    advancedFilter: { operator: 'and', conditions: [{ columnId: 'company', operator: 'contains', value: 'Acme' }] },
  };
  const page = (id: string) => ({ data: [{ id }], pagination: { total: 1, totalPages: 1 } });
  const oldFilter = deferred<ReturnType<typeof page>>();
  const getTableRows = vi.fn((_table: string, _page: number, _limit: number, _search?: string, _sort?: string, order?: string, filter?: ApiFilter) => {
    if (filter && !order) return oldFilter.promise;
    return Promise.resolve(page(filter ? 'sorted-filtered' : order ? 'sorted' : 'initial'));
  });
  const base = {
    tableId: 't1', isAuthReady: true, pageSize: 50, scrollGuardResetDelayMs: 0,
    getFilterForApi: () => undefined,
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
    getTableRows, updateCellValue: vi.fn(), bulkUpdateCells: vi.fn(),
    getActiveJobIds: vi.fn().mockResolvedValue([]), gridApiRef: { current: null },
  };
  const { result } = renderHook(() => {
    const data = useTableData(base);
    const filters = useTableFilters({
      tableId: base.tableId, getTableRows, pageSize: 50, getAppliedSearch: data.getAppliedSearch,
      getAppliedSort: data.getAppliedSort, transformFilterToApiFormat: () => criteria,
      setData: data.setData, setLoading: data.setLoading,
      setCurrentPage: data.setCurrentPage, setTotalPages: data.setTotalPages,
      totalRows: data.totalRows, setTotalRows: data.setTotalRows,
    });
    return { data, filters };
  });
  await waitFor(() => expect(result.current.data.data).toEqual([{ id: 'initial' }]));
  act(() => { void result.current.filters.applyConditions([{ id: 'rule1', columnId: 'company', operator: 'contains', value: 'Acme' }], 'and'); });
  await act(async () => { await result.current.data.handleSort('company', 'desc'); });
  await act(async () => { oldFilter.resolve(page('old-filter')); });
  expect(result.current.data.sortOrder).toBe('desc');
  expect(result.current.data.data).toEqual([{ id: 'sorted-filtered' }]);
});

it('keeps the newest sort when an older sort, refresh and appended page return late', async () => {
  const page = (id: string) => ({ data: [{ id }], pagination: { total: 2, totalPages: 2 } });
  const pendingPage = deferred<ReturnType<typeof page>>();
  const pendingRefresh = deferred<ReturnType<typeof page>>();
  const pendingSort = deferred<ReturnType<typeof page>>();
  let initial = true;
  const getTableRows = vi.fn((_table: string, nextPage: number, _limit: number, _search?: string, _sort?: string, order?: string) => {
    if (nextPage === 2) return pendingPage.promise;
    if (order === 'asc') return pendingSort.promise;
    if (order === 'desc') return Promise.resolve(page('new-sort'));
    if (!initial) return pendingRefresh.promise;
    initial = false;
    return Promise.resolve(page('initial'));
  });
  const args = {
    tableId: 't1', isAuthReady: true, pageSize: 50, scrollGuardResetDelayMs: 0,
    getFilterForApi: () => undefined,
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
    getTableRows, updateCellValue: vi.fn(), bulkUpdateCells: vi.fn(),
    getActiveJobIds: vi.fn().mockResolvedValue([]), gridApiRef: { current: null },
  };
  const { result } = renderHook(() => useTableData(args));
  await waitFor(() => expect(result.current.data).toEqual([{ id: 'initial' }]));
  act(() => {
    void result.current.refreshTableData();
    void result.current.handleScroll(200, 300, 100);
    void result.current.handleSort('company', 'asc');
  });
  await act(async () => { await result.current.handleSort('company', 'desc'); });
  expect(result.current.data).toEqual([{ id: 'new-sort' }]);
  await act(async () => { pendingRefresh.resolve(page('old-refresh')); });
  expect(result.current.data).toEqual([{ id: 'new-sort' }]);
  await act(async () => { pendingPage.resolve(page('new-sort')); });
  expect(result.current.data).toEqual([{ id: 'new-sort' }]);
  await act(async () => { pendingSort.resolve(page('old-sort')); });
  expect(result.current.sortOrder).toBe('desc');
  expect(result.current.currentPage).toBe(1);
  expect(result.current.data).toEqual([{ id: 'new-sort' }]);
});


it('[QA11] reads totals from the server after repeated inserts and updates outside the page', async () => {
  const { result, getTableRows } = setup();
  const rows = Array.from({ length: 1_000 }, (_, i) => ({ id: `row-${i}` }));
  getTableRows.mockResolvedValue({ data: rows.slice(0, 50), pagination: { total: 1_000, totalPages: 20 } });
  await act(() => result.current.refreshTableData());
  getTableRows.mockClear();

  act(() => {
    for (let start = 0; start < rows.length; start += 100) {
      const batch = rows.slice(start, start + 100);
      const event: RowUpdatedEvent = {
        eventType: 'row_added',
        tableId: 't1',
        rowIds: batch.map(({ id }) => id),
        rows: Object.fromEntries(batch.map(({ id }) => [id, {}])),
        timestamp: '2026-12-08T10:00:00Z',
      };
      sse.onRowUpdated?.(event);
      sse.onRowUpdated?.(event);
      sse.onRowUpdated?.({ ...event, eventType: 'row_updated' });
    }
  });

  expect(result.current.totalRows).toBe(1_000);
  expect(result.current.data.map(({ id }) => id)).toEqual(rows.slice(0, 50).map(({ id }) => id));
  await waitFor(() => expect(getTableRows).toHaveBeenCalledTimes(1));
  expect(result.current.totalRows).toBe(1_000);
});


it('[QA11] ignores a row refresh from the previous table', async () => {
  const { args, result, rerender, getTableRows } = setup();
  await waitFor(() => expect(result.current.loading).toBe(false));
  let finishOldRefresh!: (value: { data: { id: string }[]; pagination: { total: number; totalPages: number } }) => void;
  getTableRows.mockImplementationOnce(() => new Promise((resolve) => {
    finishOldRefresh = resolve;
  }));
  const oldRefresh = result.current.refreshTableData();
  getTableRows.mockResolvedValue({ data: [{ id: 'new-row' }], pagination: { total: 1, totalPages: 1 } });
  rerender({ ...args, tableId: 't2' });
  await waitFor(() => expect(result.current.totalRows).toBe(1));
  await act(async () => {
    finishOldRefresh({ data: [{ id: 'old-row' }], pagination: { total: 10, totalPages: 1 } });
    await oldRefresh;
  });
  expect(result.current.totalRows).toBe(1);
  expect(result.current.data.map(({ id }) => id)).toEqual(['new-row']);
});
