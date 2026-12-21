import { act, renderHook } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { MAX_VIEWS, useTableViews } from './useTableViews';

vi.mock('@repo/design-system/lib/utils', () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

const view = {
  id: 'v1',
  name: 'Acme',
  advancedFilter: {
    operator: 'or',
    conditions: [
      { columnId: 'c1', operator: 'contains', value: 'a' },
      { columnId: 'c2', operator: 'is_not_empty', value: '' },
    ],
  },
} as any;

it('applyView fills the strip (pending rules, operator) and the filtered count', async () => {
  const setPendingFilterConditions = vi.fn();
  const setPendingFilterOperator = vi.fn();
  const setFilteredTotal = vi.fn();
  const onFilterApplied = vi.fn();
  const { result } = renderHook(() =>
    useTableViews({
      tableId: 't1',
      initialViews: [],
      pageSize: 50,
      getAppliedSearch: () => '',
      onFilterApplied,
      getTableRows: vi.fn().mockResolvedValue({ data: [], pagination: { total: 4, totalPages: 1 } }),
      createTableView: vi.fn(),
      updateTableView: vi.fn(),
      deleteTableView: vi.fn(),
      filterConditions: [],
      filterOperator: 'and',
      setFilterConditions: vi.fn(),
      setFilterOperator: vi.fn(),
      setPendingFilterConditions,
      setPendingFilterOperator,
      setFilteredTotal,
      sortBy: undefined,
      sortOrder: undefined,
      setSort: vi.fn(),
      setData: vi.fn(),
      setTotalPages: vi.fn(),
      setTotalRows: vi.fn(),
      setCurrentPage: vi.fn(),
      setLoading: vi.fn(),
    } as any),
  );
  await act(async () => { await result.current.applyView(view); });
  const rules = setPendingFilterConditions.mock.calls[0][0];
  expect(rules.map((r: any) => r.columnId)).toEqual(['c1', 'c2']);
  expect(setPendingFilterOperator).toHaveBeenCalledWith('and');
  expect(rules.every((r: any) => r.orGroup)).toBe(true);

  const advancedFilter = {
    ...view.advancedFilter,
    groups: [{ operator: 'and', conditions: [{ columnId: 'n', operator: 'gt', value: 5 }] }],
  };
  await act(async () => { await result.current.applyView({ ...view, advancedFilter }); });
  expect(onFilterApplied).toHaveBeenLastCalledWith({ advancedFilter });
  expect(setFilteredTotal).toHaveBeenCalledWith(4);
});

it('applyView drops a stale response when a newer filter request was started', async () => {
  const setData = vi.fn();
  const { result } = renderHook(() =>
    useTableViews({
      tableId: 't1', initialViews: [], pageSize: 50, getAppliedSearch: () => '',
      getTableRows: vi.fn().mockResolvedValue({ data: [], pagination: { total: 4, totalPages: 1 } }),
      createTableView: vi.fn(), updateTableView: vi.fn(), deleteTableView: vi.fn(),
      filterConditions: [], filterOperator: 'and',
      setFilterConditions: vi.fn(), setFilterOperator: vi.fn(),
      setPendingFilterConditions: vi.fn(), setPendingFilterOperator: vi.fn(), setFilteredTotal: vi.fn(),
      cancelPendingFilter: () => 1, isStaleRequest: () => true,
      sortBy: undefined, sortOrder: undefined, setSort: vi.fn(),
      setData, setTotalPages: vi.fn(), setTotalRows: vi.fn(), setCurrentPage: vi.fn(), setLoading: vi.fn(),
    } as any),
  );
  await act(async () => { await result.current.applyView(view); });
  expect(setData).not.toHaveBeenCalled();
});


it('supports up to 20 saved views', () => {
  expect(MAX_VIEWS).toBe(20);

  const nineteenViews = Array.from({ length: 19 }, (_, i) => ({
    id: `view_${i}`,
    name: `View ${i + 1}`,
    tableInstanceId: 'tbl_1',
    createdByUserId: 'user_1',
    advancedFilter: { operator: 'and' as const, conditions: [] },
    createdAt: '',
    updatedAt: '',
  }));

  const baseArgs = {
    tableId: 'tbl_1',
    pageSize: 50,
    getAppliedSearch: () => '',
    getTableRows: vi.fn(),
    createTableView: vi.fn(),
    updateTableView: vi.fn(),
    deleteTableView: vi.fn(),
    filterConditions: [],
    filterOperator: 'and' as const,
    setFilterConditions: vi.fn(),
    setFilterOperator: vi.fn(),
    setPendingFilterConditions: vi.fn(),
    setPendingFilterOperator: vi.fn(),
    setFilteredTotal: vi.fn(),
    sortBy: undefined,
    sortOrder: undefined,
    setSort: vi.fn(),
    setData: vi.fn(),
    setTotalRows: vi.fn(),
    setTotalPages: vi.fn(),
    setCurrentPage: vi.fn(),
    setLoading: vi.fn(),
  };

  const { result: underLimit } = renderHook(() =>
    useTableViews({ ...baseArgs, initialViews: nineteenViews })
  );
  expect(underLimit.current.canSaveNewView).toBe(true);

  const twentyViews = [
    ...nineteenViews,
    {
      id: 'view_19',
      name: 'View 20',
      tableInstanceId: 'tbl_1',
      createdByUserId: 'user_1',
      advancedFilter: { operator: 'and' as const, conditions: [] },
      createdAt: '',
      updatedAt: '',
    },
  ];
  const { result: atLimit } = renderHook(() =>
    useTableViews({ ...baseArgs, initialViews: twentyViews })
  );
  expect(atLimit.current.canSaveNewView).toBe(false);
});
