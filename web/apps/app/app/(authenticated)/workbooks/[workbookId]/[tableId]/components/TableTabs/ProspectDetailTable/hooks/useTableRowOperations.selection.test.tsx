import { act, renderHook } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import type { GridApi, IRowNode } from 'ag-grid-community';
import { toast } from '@repo/design-system/lib/utils';
import type { TableRowData } from '@/services/types';
import { useTableRowOperations, tableRunSelection } from './useTableRowOperations';

vi.mock('@sentry/nextjs', () => ({ captureException: vi.fn(), captureMessage: vi.fn() }));
vi.mock('@repo/design-system/lib/utils', () => ({
  handleError: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() },
}));

const api = { refreshCells: vi.fn(), refreshHeader: vi.fn() } as unknown as GridApi;
const node = {} as IRowNode;

const filter = {
  advancedFilter: {
    operator: 'and' as const,
    conditions: [{ columnId: 'col-name', operator: 'contains' as const, value: 'acme' }],
    groups: [],
  },
};

const loadedRows = (): TableRowData[] =>
  Array.from({ length: 100 }, (_, index) => ({ id: `row-${index}` }));

const setup = () => {
  const deleteRows = vi.fn().mockResolvedValue({ data: { deletedCount: 0 } });
  const getTableRows = vi.fn().mockResolvedValue({ data: [], pagination: { total: 0 } });
  const refreshFromPageOne = vi.fn(async () => {
    await getTableRows('table-1', 1);
  });
  const hook = renderHook(({ searchValue, tableId, totalRows, data }) =>
    useTableRowOperations({
      data,
      totalRows,
      tableId,
      isAuthReady: true,
      workspaceId: 'ws-1',
      deleteRows,
      filter,
      searchValue,
      refreshFromPageOne,
    }), { initialProps: { searchValue: 'acme', tableId: 'table-1', totalRows: 200_000, data: loadedRows() } },
  );
  return { ...hook, deleteRows, getTableRows, refreshFromPageOne };
};

const click = (
  result: ReturnType<typeof setup>['result'],
  rowId: string
) => {
  act(() => {
    result.current.selectionStateRef.current.onRowClick(rowId, node, api);
  });
};

const selectAll = (result: ReturnType<typeof setup>['result']) => {
  act(() => {
    result.current.selectionStateRef.current.onToggleSelectAll(api);
  });
};

const allSelection = {
  mode: 'all' as const,
  filter,
  search: 'acme',
  excludedRowIds: ['row-0', 'row-1'],
};

beforeEach(() => {
  vi.clearAllMocks();
});

it('select-all with two deselected rows returns mode all plus the filter, search, and exclusions', () => {
  const { result } = setup();
  selectAll(result);
  click(result, 'row-0');
  click(result, 'row-1');

  expect(result.current.getSelection()).toEqual(allSelection);
  expect(result.current.selectedRowCount).toBe(199_998);
});

it('clears select-all and its exclusions when the result scope changes', () => {
  const { result, rerender } = setup();
  selectAll(result);
  click(result, 'row-0');
  rerender({ searchValue: 'different', tableId: 'table-1', totalRows: 2, data: loadedRows().slice(10, 12) });
  expect(result.current.selectedRowCount).toBe(0);
  expect(result.current.getSelection()).toBeNull();
  expect(toast.info).toHaveBeenCalledOnce();

  selectAll(result);
  expect(result.current.getSelection()).toMatchObject({ search: 'different', excludedRowIds: [] });
});

it('keeps manually selected row IDs when the result scope changes', () => {
  const { result, rerender } = setup();
  click(result, 'row-0');
  rerender({ searchValue: 'different', tableId: 'table-1', totalRows: 2, data: loadedRows().slice(10, 12) });
  expect(result.current.getSelection()).toEqual({ mode: 'ids', rowIds: ['row-0'] });
  expect(result.current.selectedRowCount).toBe(1);
});

it('keeps explicit IDs when the number selected equals the new filtered total', () => {
  const { result, rerender } = setup();
  click(result, 'row-0');
  rerender({ searchValue: 'different', tableId: 'table-1', totalRows: 2, data: loadedRows().slice(10, 12) });
  click(result, 'row-10');
  expect(result.current.getSelection()).toEqual({ mode: 'ids', rowIds: ['row-0', 'row-10'] });
});

it.each(['manual', 'all'])('clears %s selection on a table switch', (mode) => {
  const { result, rerender } = setup();
  if (mode === 'all') selectAll(result);
  else click(result, 'row-0');
  rerender({ searchValue: 'acme', tableId: 'table-2', totalRows: 3, data: loadedRows().slice(20, 23) });
  expect(result.current.getSelection()).toBeNull();
  expect(result.current.selectedRowCount).toBe(0);
});

it.each(['manual', 'all'])('removes only confirmed deleted IDs from %s selection', (mode) => {
  const { result } = setup();
  if (mode === 'all') selectAll(result);
  click(result, 'row-0');
  click(result, 'not-loaded');
  act(() => result.current.forgetDeletedRows('other-table', ['not-loaded']));
  act(() => result.current.forgetDeletedRows('table-1', ['row-0', 'unrelated']));

  if (mode === 'all') {
    expect(result.current.getSelection()).toMatchObject({ mode: 'all', excludedRowIds: ['not-loaded'] });
    expect(result.current.selectedRowCount).toBe(199_999);
  } else {
    expect(result.current.getSelection()).toEqual({ mode: 'ids', rowIds: ['not-loaded'] });
    expect(result.current.selectedRowCount).toBe(1);
  }
});

it('confirm delete sends that selection once and does not load rows before the delete', async () => {
  const { result, deleteRows, getTableRows } = setup();
  selectAll(result);
  click(result, 'row-0');
  click(result, 'row-1');

  await act(async () => {
    await result.current.handleConfirmDeleteRows();
  });

  expect(deleteRows).toHaveBeenCalledTimes(1);
  expect(deleteRows).toHaveBeenCalledWith('table-1', { selection: allSelection });
  expect(getTableRows.mock.invocationCallOrder[0]).toBeGreaterThan(
    deleteRows.mock.invocationCallOrder[0]
  );
  expect(getTableRows).toHaveBeenCalledTimes(1);
  expect(getTableRows).toHaveBeenCalledWith('table-1', 1);
});

it('manual selection of three rows returns mode ids, including a row that is not loaded', () => {
  const { result } = setup();
  click(result, 'row-0');
  click(result, 'row-1');
  click(result, 'not-loaded');

  expect(result.current.getSelection()).toEqual({
    mode: 'ids',
    rowIds: ['row-0', 'row-1', 'not-loaded'],
  });
});

it('run with select-all sends selection and not the 100 loaded row ids', () => {
  const { result } = setup();
  selectAll(result);
  click(result, 'row-0');
  click(result, 'row-1');

  const fields = result.current.runRequestFields();

  expect(fields).toEqual({ selection: allSelection });
  expect(fields).not.toHaveProperty('rowIds');
  expect(JSON.stringify(fields)).not.toContain('row-50');
});

it('blocks the action and toasts when more than 5000 rows are deselected', async () => {
  const { result, deleteRows } = setup();
  selectAll(result);
  act(() => {
    for (let index = 0; index < 5001; index += 1) {
      result.current.selectionStateRef.current.onRowClick(`extra-${index}`, node, api);
    }
  });

  await act(async () => {
    await result.current.handleConfirmDeleteRows();
  });

  expect(deleteRows).not.toHaveBeenCalled();
  expect(toast.error).toHaveBeenCalled();
  expect(result.current.runRequestFields()).toBeNull();
});

it('refreshes all three left-hand pinned gutter columns on row click and select-all', () => {
  const { result } = setup();

  click(result, 'row-0');
  expect(api.refreshCells).toHaveBeenLastCalledWith({
    rowNodes: [node],
    columns: ['rowNumber', 'rowSelect', 'rowActions'],
    force: true,
  });

  selectAll(result);
  expect(api.refreshCells).toHaveBeenLastCalledWith({
    columns: ['rowNumber', 'rowSelect', 'rowActions'],
    force: true,
  });
});

it('scopes a table run to the current view without selecting rows for deletion', () => {
  const { result } = setup();
  expect(result.current.getSelection()).toBeNull();
  expect(tableRunSelection(filter, 'acme')).toEqual({ ...allSelection, excludedRowIds: [] });
  expect(tableRunSelection(undefined, '')).toBeNull();
});
