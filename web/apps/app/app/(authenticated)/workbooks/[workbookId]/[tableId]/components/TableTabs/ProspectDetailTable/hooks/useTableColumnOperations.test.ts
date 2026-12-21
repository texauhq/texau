import { act, renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';

const toastError = vi.fn();
vi.mock('@repo/design-system/lib/utils', () => ({
  toast: { error: (m: string) => toastError(m), success: vi.fn(), info: vi.fn(), warning: vi.fn() },
}));
vi.mock('@sentry/nextjs', () => ({ captureException: vi.fn() }));

import { useTableColumnOperations } from './useTableColumnOperations';

function setup(columns: any[], updateColumn: any) {
  let table: any = { columns };
  const tableDataRef = { current: table };
  const setTableData = (u: any) => {
    table = typeof u === 'function' ? u(table) : u;
    tableDataRef.current = table;
  };
  const loadTableMetadata = vi.fn().mockResolvedValue(undefined);
  const { result } = renderHook(() =>
    useTableColumnOperations({
      isAuthReady: true, tableId: 't1', tableColumns: columns, tableDataRef: tableDataRef as any,
      setTableData: setTableData as any, updateColumnsVisibility: vi.fn(), updateColumn,
      deleteColumnApi: vi.fn(), deleteWaterfallGroup: vi.fn(), loadTableMetadata,
    }),
  );
  return { result, loadTableMetadata, get table() { return table; }, set: setTableData };
}

test('reorder rolls back order only, keeps concurrent changes, toasts and reloads', async () => {
  const columns: any[] = [{ id: 'a', columnOrder: 0 }, { id: 'b', columnOrder: 1 }, { id: 'c', columnOrder: 2 }];
  let reject!: (e: Error) => void;
  const updateColumn = vi.fn().mockImplementationOnce(() => new Promise((_, r) => { reject = r; })).mockResolvedValue({});
  const h = setup(columns, updateColumn);

  let p!: Promise<void>;
  await act(async () => { p = h.result.current.handleReorderColumns('a', 'c'); });
  expect(h.table.columns.map((c: any) => c.id)).toEqual(['b', 'c', 'a']);
  h.set((prev: any) => ({ ...prev, columns: prev.columns.map((c: any) => (c.id === 'b' ? { ...c, isVisible: false } : c)) }));

  await act(async () => { reject(new Error('boom')); await p; });

  expect(toastError).toHaveBeenCalledWith('Failed to reorder columns');
  expect(h.table.columns.map((c: any) => [c.id, c.columnOrder, c.isVisible])).toEqual([['a', 0, undefined], ['b', 1, false], ['c', 2, undefined]]);
  expect(h.loadTableMetadata).toHaveBeenCalled();
});

test('a second reorder while one is pending sends no requests', async () => {
  const columns: any[] = [{ id: 'a', columnOrder: 0 }, { id: 'b', columnOrder: 1 }, { id: 'c', columnOrder: 2 }];
  const resolvers: (() => void)[] = [];
  const updateColumn = vi.fn(() => new Promise<void>((r) => { resolvers.push(r); }));
  const h = setup(columns, updateColumn);
  let p!: Promise<void>;
  await act(async () => { p = h.result.current.handleReorderColumns('a', 'b'); });
  const calls = updateColumn.mock.calls.length;
  await act(async () => { await h.result.current.handleReorderColumns('b', 'c'); });
  expect(updateColumn.mock.calls.length).toBe(calls);
  await act(async () => { resolvers.forEach((r) => r()); await p; });
});

test('reorder applies the new order at once', async () => {
  const columns: any[] = [
    { id: 'a', columnOrder: 0 },
    { id: 'b', columnOrder: 1 },
  ];
  let table: any = { columns };
  const tableDataRef = { current: table };
  const setTableData = (u: any) => {
    table = typeof u === 'function' ? u(table) : u;
    tableDataRef.current = table;
  };
  const { result } = renderHook(() =>
    useTableColumnOperations({
      isAuthReady: true, tableId: 't1', tableColumns: columns, tableDataRef: tableDataRef as any,
      setTableData: setTableData as any, updateColumnsVisibility: vi.fn(), updateColumn: vi.fn().mockResolvedValue({}),
      deleteColumnApi: vi.fn(), deleteWaterfallGroup: vi.fn(), loadTableMetadata: vi.fn(),
    }),
  );
  await act(() => result.current.handleReorderColumns('a', 'b'));
  expect(table.columns.map((c: any) => [c.id, c.columnOrder])).toEqual([['b', 0], ['a', 1]]);
});

test('reorder that breaks a run-condition dependency is blocked with a toast', async () => {
  toastError.mockClear();
  const dep = { conditions: [{ columnId: 'a', operator: 'is_empty' }] };
  const columns: any[] = [
    { id: 'a', columnOrder: 0, displayName: 'Email' },
    { id: 'b', columnOrder: 1, processorConfig: { run_settings: { run_conditions: JSON.stringify(dep) } } },
    { id: 'c', columnOrder: 2 },
  ];
  const updateColumn = vi.fn().mockResolvedValue({});
  const h = setup(columns, updateColumn);
  await act(async () => { await h.result.current.handleReorderColumns('b', 'a'); });
  expect(updateColumn).not.toHaveBeenCalled();
  expect(toastError).toHaveBeenCalledWith(expect.stringContaining('Email'));
  expect(h.table.columns.map((c: any) => c.id)).toEqual(['a', 'b', 'c']);
  await act(async () => { await h.result.current.handleReorderColumns('a', 'c'); });
  expect(updateColumn).not.toHaveBeenCalled();
  await act(async () => { await h.result.current.handleReorderColumns('c', 'a'); });
  expect(updateColumn).toHaveBeenCalled();
});
