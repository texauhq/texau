import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { FilterCondition } from '@/components/FilterBuilder';
import { toast } from '@repo/design-system/lib/utils';
import { useTableFilters } from './useTableFilters';

vi.mock('@sentry/nextjs', () => ({ captureException: vi.fn(), captureMessage: vi.fn() }));
vi.mock('@repo/design-system/lib/utils', () => ({
  handleError: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn() },
}));

const cond = (id: string, value = 'x'): FilterCondition =>
  ({ id, columnId: 'c1', operator: 'contains', value } as unknown as FilterCondition);
const incomplete = (id: string): FilterCondition =>
  ({ id, columnId: 'c1', operator: 'contains', value: '' } as unknown as FilterCondition);

const setup = (getTableRows: any) => {
  const setData = vi.fn();
  const hook = renderHook(() =>
    useTableFilters({
      tableId: 't1',
      getTableRows,
      pageSize: 50,
      getAppliedSearch: () => '',
      getAppliedSort,
      transformFilterToApiFormat: (c: FilterCondition[], op: 'and' | 'or') => ({ c, op }),
      setData,
      setTotalPages: vi.fn(),
      setCurrentPage: vi.fn(),
      setLoading: vi.fn(),
      totalRows: 100,
    })
  );
  return { ...hook, setData };
};
const unsorted = {};
const getAppliedSort = () => unsorted;
const ok = (rows: any[] = [], total = 1) => ({ data: rows, pagination: { totalPages: 1, total } });

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

it('applies 400 ms after the last change', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterChange([cond('a', '1')], 'and'));
  await act(async () => { vi.advanceTimersByTime(100); });
  act(() => result.current.handleFilterChange([cond('a', '2')], 'and'));
  await act(async () => { vi.advanceTimersByTime(399); });
  expect(get).toHaveBeenCalledTimes(0);
  await act(async () => { vi.advanceTimersByTime(1); });
  expect(get).toHaveBeenCalledTimes(1);
  expect(get.mock.calls[0][6].c).toEqual([cond('a', '2')]);
});

it('skips incomplete rules', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterChange([cond('a'), incomplete('b')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  expect(get.mock.calls[0][6].c).toHaveLength(1);
  get.mockClear();
  const second = setup(get);
  act(() => second.result.current.handleFilterChange([incomplete('b')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  expect(get).toHaveBeenCalledTimes(0);
});

it('fetches unfiltered rows when all rules are removed after a filter was active', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterChange([cond('a')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  act(() => result.current.handleFilterChange([], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  expect(get).toHaveBeenCalledTimes(2);
  expect(get.mock.calls[1][6]).toBeUndefined();
});

it('ignores a stale response', async () => {
  let resolveFirst: (v: any) => void = () => {};
  const get = vi
    .fn()
    .mockImplementationOnce(() => new Promise(r => { resolveFirst = r; }))
    .mockResolvedValueOnce(ok(['second']));
  const { result, setData } = setup(get);
  act(() => result.current.handleFilterChange([cond('a', '1')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  act(() => result.current.handleFilterChange([cond('a', '2')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  await act(async () => { resolveFirst(ok(['first'])); });
  expect(setData).toHaveBeenCalledTimes(1);
  expect(setData).toHaveBeenCalledWith(['second']);
});

it('applyConditions applies at once', async () => {
  const get = vi.fn().mockResolvedValue(ok([], 7));
  const { result } = setup(get);
  const list = [cond('a')];
  await act(async () => { await result.current.applyConditions(list, 'or'); });
  expect(get).toHaveBeenCalledTimes(1);
  expect(result.current.filterConditions).toEqual(list);
  expect(result.current.filteredTotal).toBe(7);
});

it('no success toast', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterChange([cond('a')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  await act(async () => { await result.current.handleApplyFilter(); });
  expect(toast.success).not.toHaveBeenCalled();
});

it('unfilteredTotal follows totalRows while no filter is active', () => {
  const { result } = setup(vi.fn());
  expect(result.current.unfilteredTotal).toBe(100);
});

const deferred = () => {
  let resolve: (v: any) => void = () => {};
  const promise = new Promise(r => { resolve = r; });
  return { promise, resolve };
};

it('clear during an in-flight apply: clear wins and isApplyingFilter ends false', async () => {
  const first = deferred();
  const get = vi.fn().mockImplementationOnce(() => first.promise).mockResolvedValueOnce(ok(['cleared']));
  const { result, setData } = setup(get);
  act(() => result.current.handleFilterChange([cond('a')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  await act(async () => { await result.current.handleClearFilter(); });
  await act(async () => { first.resolve(ok(['stale'])); });
  expect(setData).toHaveBeenCalledTimes(1);
  expect(setData).toHaveBeenCalledWith(['cleared']);
  expect(result.current.isApplyingFilter).toBe(false);
});

it('removing the rule while a request is in flight drops the stale response', async () => {
  const first = deferred();
  const get = vi.fn().mockImplementationOnce(() => first.promise);
  const { result, setData } = setup(get);
  act(() => result.current.handleFilterChange([cond('a')], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  act(() => result.current.handleFilterChange([], 'and'));
  await act(async () => { vi.advanceTimersByTime(400); });
  await act(async () => { first.resolve(ok(['stale'])); });
  expect(setData).not.toHaveBeenCalled();
  expect(result.current.filterConditions).toEqual([]);
  expect(result.current.isApplyingFilter).toBe(false);
});

it('a pending debounce does not fire after clear, cancel or unmount', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const a = setup(get);
  act(() => a.result.current.handleFilterChange([cond('a')], 'and'));
  await act(async () => { await a.result.current.handleClearFilter(); });
  get.mockClear();
  act(() => a.result.current.handleFilterChange([cond('a')], 'and'));
  act(() => a.result.current.cancelPendingFilter());
  const b = setup(get);
  act(() => b.result.current.handleFilterChange([cond('a')], 'and'));
  b.unmount();
  await act(async () => { vi.advanceTimersByTime(1000); });
  expect(get).toHaveBeenCalledTimes(0);
});

it('applyConditions cancels a pending timer', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterChange([cond('a', 'typed')], 'and'));
  await act(async () => { await result.current.applyConditions([cond('b')], 'and'); });
  await act(async () => { vi.advanceTimersByTime(1000); });
  expect(get).toHaveBeenCalledTimes(1);
  expect(result.current.filterConditions).toEqual([cond('b')]);
});

it('a filter run reports its total to setTotalRows, so All rows resets the Run count', async () => {
  const get = vi.fn().mockResolvedValue(ok([], 13));
  const setTotalRows = vi.fn();
  const hook = renderHook(() =>
    useTableFilters({
      tableId: 't1', getTableRows: get, pageSize: 50, getAppliedSearch: () => '', getAppliedSort,
      transformFilterToApiFormat: (c: FilterCondition[], op: 'and' | 'or') => ({ c, op }),
      setData: vi.fn(), setTotalPages: vi.fn(), setCurrentPage: vi.fn(), setLoading: vi.fn(), setTotalRows, totalRows: 4,
    } as any),
  );
  await act(async () => { await hook.result.current.applyConditions([], 'and'); });
  expect(setTotalRows).toHaveBeenCalledWith(13);
});

it('closing the panel inside the delay flushes the edit and keeps it as pending', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterPopoverOpenChange(true));
  act(() => result.current.handleFilterChange([cond('a', 'ab')], 'and'));
  await act(async () => { result.current.handleFilterPopoverOpenChange(false); });
  expect(get).toHaveBeenCalledTimes(1);
  expect(get.mock.calls[0][6].c).toEqual([cond('a', 'ab')]);
  expect(result.current.pendingFilterConditions).toEqual([cond('a', 'ab')]);
  await act(async () => { vi.advanceTimersByTime(400); });
  expect(get).toHaveBeenCalledTimes(1);
});

it('closing with nothing pending resets pending to the applied rules, even from a stable callback', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  const close = result.current.handleFilterPopoverOpenChange;
  await act(async () => { await result.current.applyConditions([cond('a')], 'and'); });
  act(() => result.current.handleFilterPopoverOpenChange(true));
  act(() => close(false));
  expect(result.current.pendingFilterConditions).toEqual([cond('a')]);
});

it('closing the panel inside the delay with only incomplete rules and no active filter sends nothing', async () => {
  const get = vi.fn().mockResolvedValue(ok());
  const { result } = setup(get);
  act(() => result.current.handleFilterPopoverOpenChange(true));
  act(() => result.current.handleFilterChange([incomplete('b')], 'and'));
  await act(async () => { result.current.handleFilterPopoverOpenChange(false); });
  await act(async () => { vi.advanceTimersByTime(400); });
  expect(get).toHaveBeenCalledTimes(0);
});
