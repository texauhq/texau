import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { useCsvImportProgress } from './useCsvImportProgress';

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function setup() {
  const onImported = vi.fn();
  const refresh = vi.fn().mockResolvedValue(undefined);
  const hook = renderHook(({ tableId }) =>
    useCsvImportProgress({ workspaceId: 'ws', workbookId: 'wb', tableId, onImported, refresh }),
    { initialProps: { tableId: 't1' } }
  );
  return { ...hook, onImported, refresh };
}

test('remembers a scoped bulk event that arrives before queue confirmation', async () => {
  const { result, onImported } = setup();
  let confirm!: () => void;
  const accepted = new Promise<void>((resolve) => { confirm = resolve; });
  const queued = result.current.enqueue('t1', () => accepted);
  result.current.observeBulkRows('elsewhere');
  result.current.observeBulkRows('t1');
  expect(onImported).not.toHaveBeenCalled();
  confirm();
  await queued;
  result.current.observeBulkRows('t1');
  expect(onImported).toHaveBeenCalledTimes(1);
});

test('rejected enqueue discards an early event and a retry observes its own event', async () => {
  const { result, onImported, refresh } = setup();
  const failure = new Error('Rejected');
  await expect(result.current.enqueue('t1', async () => {
    result.current.observeBulkRows('t1');
    throw failure;
  })).rejects.toBe(failure);
  expect(onImported).not.toHaveBeenCalled();
  expect(refresh).not.toHaveBeenCalled();

  await result.current.enqueue('t1', async () => undefined);
  result.current.observeBulkRows('t1');
  expect(onImported).toHaveBeenCalledTimes(1);
});

test('polls to refresh data only, and stops on expiry or table switch', async () => {
  const { result, refresh, onImported, rerender } = setup();
  await result.current.enqueue('t1', async () => undefined);
  await result.current.enqueue('t1', async () => undefined);
  expect(refresh).toHaveBeenCalledTimes(2);
  await act(() => vi.advanceTimersByTimeAsync(2000));
  expect(refresh).toHaveBeenCalledTimes(3);
  expect(onImported).not.toHaveBeenCalled();

  rerender({ tableId: 't2' });
  await act(() => vi.advanceTimersByTimeAsync(2000));
  result.current.observeBulkRows('t1');
  expect(refresh).toHaveBeenCalledTimes(3);
  expect(onImported).not.toHaveBeenCalled();

  await result.current.enqueue('t2', async () => undefined);
  await act(() => vi.advanceTimersByTimeAsync(31_000));
  result.current.observeBulkRows('t2');
  expect(onImported).not.toHaveBeenCalled();
});

test('unmount discards a pending acknowledgment and late event', async () => {
  const { result, onImported, refresh, unmount } = setup();
  let confirm!: () => void;
  const accepted = new Promise<void>((resolve) => { confirm = resolve; });
  const queued = result.current.enqueue('t1', () => accepted);
  unmount();
  confirm();
  await queued;
  result.current.observeBulkRows('t1');
  expect(onImported).not.toHaveBeenCalled();
  expect(refresh).not.toHaveBeenCalled();
});
