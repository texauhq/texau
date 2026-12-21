import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import * as Sentry from '@sentry/nextjs';
import { handleError } from '@repo/design-system/lib/utils';
import type { ExecutionStatusEvent, JobProgressEvent } from '@/services/types';

type SSEOptions = {
  onExecutionStatus?: (event: ExecutionStatusEvent) => void;
  onJobProgress?: (event: JobProgressEvent) => void;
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

/** The jobs the server still reports as queued or running; tests change it as jobs end. */
let activeJobIds: string[] = [];

function setup(onInvalidateRunCache = vi.fn(), onRunFinished = vi.fn()) {
  const getActiveJobIds = vi.fn(async () => activeJobIds);
  const getTableRows = vi.fn().mockResolvedValue({ data: [], pagination: { total: 0, totalPages: 0 } });
  const args = {
    tableId: 't1',
    isAuthReady: true,
    pageSize: 50,
    scrollGuardResetDelayMs: 0,
    searchValue: '',
    getFilterForApi: () => null,
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
    getTableRows,
    updateCellValue: vi.fn(),
    bulkUpdateCells: vi.fn(),
    getActiveJobIds,
    onInvalidateRunCache,
    onRunFinished,
    summarizeRuns: true,
    gridApiRef: { current: null } as any,
  };
  const hook = renderHook(() => useTableData(args));
  return { hook, getActiveJobIds, getTableRows, onInvalidateRunCache };
}

function ended(jobId: string): ExecutionStatusEvent {
  return { jobId, status: 'completed' } as ExecutionStatusEvent;
}

beforeEach(() => {
  sse = {};
  activeJobIds = [];
  vi.clearAllMocks();
});

it('keeps a column with two batches running until both jobs end', () => {
  activeJobIds = ['j1', 'j2'];
  const { hook } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['j1', 'j2']));
  expect(hook.result.current.pollingColumnIds).toEqual(['c1']);

  act(() => sse.onExecutionStatus?.(ended('j1')));
  expect(hook.result.current.pollingColumnIds).toEqual(['c1']);
  expect(hook.result.current.isRunning).toBe(true);

  act(() => sse.onExecutionStatus?.(ended('j2')));
  expect(hook.result.current.pollingColumnIds).toEqual([]);
  expect(hook.result.current.isRunning).toBe(false);
});

it('keeps the column running when one batch reports its column finished', () => {
  activeJobIds = ['j1', 'j2'];
  const { hook } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['j1', 'j2']));
  act(() =>
    sse.onJobProgress?.({ jobId: 'j1', columnId: 'c1', reason: 'finished', done: 100, total: 100 } as JobProgressEvent)
  );
  expect(hook.result.current.pollingColumnIds).toEqual(['c1']);
  expect(hook.result.current.isRunning).toBe(true);
});

it('clears a multi-batch column run from the job poll when the SSE events are missed', async () => {
  activeJobIds = ['j1', 'j2'];
  const { hook, getActiveJobIds } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['j1', 'j2']));
  await waitFor(() => expect(getActiveJobIds).toHaveBeenCalled());
  expect(hook.result.current.isRunning).toBe(true);

  activeJobIds = [];
  await waitFor(() => expect(hook.result.current.isRunning).toBe(false), { timeout: 6000 });
  expect(hook.result.current.pollingColumnIds).toEqual([]);
}, 10000);

it('clears a Run all from the job poll when the SSE events are missed', async () => {
  activeJobIds = [];
  const { hook, getActiveJobIds } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'table', [], ['j1', 'j2', 'j3'], 250));
  await waitFor(() => expect(getActiveJobIds).toHaveBeenCalled());
  await waitFor(() => expect(hook.result.current.isRunning).toBe(false));
});

it('reports a failing job poll to Sentry once per failure streak, not on every retry', async () => {
  const { hook, getActiveJobIds } = setup();
  getActiveJobIds.mockRejectedValue(new Error('network down'));
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['j1']));
  await waitFor(() => expect(getActiveJobIds).toHaveBeenCalledTimes(2), { timeout: 6000 });
  expect(Sentry.captureException).toHaveBeenCalledTimes(1);

  getActiveJobIds.mockResolvedValueOnce(['j1']).mockRejectedValue(new Error('network down'));
  await waitFor(() => expect(getActiveJobIds).toHaveBeenCalledTimes(4), { timeout: 10000 });
  expect(Sentry.captureException).toHaveBeenCalledTimes(2);
}, 20000);

it('invalidates Run cache on execution_status and when job_progress reaches done >= total', () => {
  const { hook, onInvalidateRunCache } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['j1']));

  act(() =>
    sse.onJobProgress?.({ jobId: 'j1', columnId: 'c1', done: 5, total: 5, kind: 'lookup', found: 5, noMatch: 0, failed: 0, notRun: 0, spent: 0 } as JobProgressEvent)
  );
  expect(onInvalidateRunCache).toHaveBeenCalledTimes(1);

  act(() => sse.onExecutionStatus?.(ended('j1')));
  expect(onInvalidateRunCache).toHaveBeenCalledTimes(2);
  expect(hook.result.current.isRunning).toBe(false);
});

it('treats 404 Job not found on cancelJobs as already finished without an error toast', async () => {
  activeJobIds = ['j-stale'];
  const { hook, getTableRows, onInvalidateRunCache } = setup();
  await waitFor(() => expect(getTableRows).toHaveBeenCalledTimes(1));
  getTableRows.mockClear();

  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['j-stale']));
  expect(hook.result.current.isRunning).toBe(true);
  expect(hook.result.current.pollingColumnIds).toEqual(['c1']);

  const cancelJobs = vi.fn().mockRejectedValue({ status: 404, message: 'Job not found' });
  await act(async () => {
    await hook.result.current.handleCancelJobs(cancelJobs, 'j-stale');
  });

  expect(handleError).not.toHaveBeenCalled();
  expect(hook.result.current.isRunning).toBe(false);
  expect(hook.result.current.pollingColumnIds).toEqual([]);
  expect(hook.result.current.settledJobIds).toContain('j-stale');
  expect(onInvalidateRunCache).toHaveBeenCalled();
  await waitFor(() => expect(getTableRows).toHaveBeenCalledTimes(1));
});

it('registers restored active jobs for REST fallback polling and clears them when finished', async () => {
  activeJobIds = ['j-restored'];
  const { hook, getActiveJobIds, getTableRows, onInvalidateRunCache } = setup();
  await waitFor(() => expect(getTableRows).toHaveBeenCalledTimes(1));
  getTableRows.mockClear();

  act(() => hook.result.current.registerActiveJobs([{ jobId: 'j-restored', columnIds: ['c1'] }]));
  expect(hook.result.current.isRunning).toBe(true);
  expect(hook.result.current.pollingColumnIds).toEqual(['c1']);

  await waitFor(() => expect(getActiveJobIds).toHaveBeenCalled());
  activeJobIds = [];

  await waitFor(() => expect(hook.result.current.isRunning).toBe(false), { timeout: 6000 });
  expect(hook.result.current.pollingColumnIds).toEqual([]);
  expect(onInvalidateRunCache).toHaveBeenCalled();
  expect(getTableRows).toHaveBeenCalled();
}, 10000);

it('does not rewind confirmed progress or restore Stop after out-of-order events', () => {
  const { hook } = setup();
  const event: JobProgressEvent = {
    jobId: 'j1', columnId: 'c1', kind: 'lookup',
    done: 3, total: 4, found: 2, noMatch: 0, failed: 1, notRun: 0, spent: 0,
  };
  act(() => sse.onJobProgress?.(event));
  act(() => sse.onJobProgress?.({ ...event, done: 1 }));
  expect(hook.result.current.runColumns[0]?.done).toBe(3);
  act(() => sse.onJobProgress?.({ ...event, done: 4, reason: 'finished' }));
  act(() => sse.onJobProgress?.(event));
  expect(hook.result.current.runColumns).toEqual([]);
  expect(hook.result.current.isRunning).toBe(false);
});

it('[QA12] keeps totals across batches and ignores duplicate and late progress', () => {
  activeJobIds = ['first', 'second'];
  const onRunFinished = vi.fn();
  const { hook } = setup(vi.fn(), onRunFinished);
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], activeJobIds));
  const progress = (jobId: string, done: number, total: number, reason?: JobProgressEvent['reason']) => ({
    jobId, columnId: 'c1', kind: 'lookup' as const, done, total, found: done,
    noMatch: 0, failed: 0, notRun: 0, spent: done, reason,
  });
  const send = (event: JobProgressEvent) => act(() => sse.onJobProgress?.(event));
  send(progress('first', 10, 100));
  send(progress('second', 20, 200));
  const secondFinished = progress('second', 200, 200, 'finished');
  send(secondFinished);
  send(secondFinished);
  send(progress('second', 1, 200));
  expect(hook.result.current.runColumns).toEqual([
    expect.objectContaining({ columnId: 'c1', jobId: 'first', done: 210, total: 300 }),
  ]);
  expect(onRunFinished).not.toHaveBeenCalled();

  const firstFinished = progress('first', 100, 100, 'finished');
  send(firstFinished);
  send(firstFinished);
  send(progress('second', 1, 200));
  expect(hook.result.current.isRunning).toBe(false);
  expect(hook.result.current.pollingColumnIds).toEqual([]);
  expect(hook.result.current.runColumns).toEqual([]);
  expect(onRunFinished.mock.calls).toEqual([[expect.objectContaining({ found: 300, spent: 300 })]]);

  activeJobIds = ['next'];
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], activeJobIds));
  send(progress('next', 4, 10));
  expect(hook.result.current.runColumns).toEqual([
    expect.objectContaining({ jobId: 'next', done: 4, total: 10 }),
  ]);
});


it('[QA12] a run response arriving after its completion does not put Stop back', () => {
  const { hook } = setup();
  act(() => sse.onExecutionStatus?.(ended('finished-before-response')));
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], ['finished-before-response']));
  expect(hook.result.current.isRunning).toBe(false);
  expect(hook.result.current.pollingColumnIds).toEqual([]);
});

it('[QA78] keeps the full run total while later batches have yet to report', () => {
  activeJobIds = Array.from({ length: 9 }, (_, i) => 'batch-' + i);
  const { hook } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], activeJobIds, 900));
  const send = (index: number, done: number) => act(() => sse.onJobProgress?.({
    jobId: activeJobIds[index]!, columnId: 'c1', kind: 'lookup',
    done, total: 100, found: done, noMatch: 0, failed: 0, notRun: 0, spent: 0,
    reason: done === 100 ? 'finished' : undefined,
  }));
  send(0, 83);
  expect(hook.result.current.runColumns[0]).toMatchObject({ done: 83, total: 900 });
  send(0, 100);
  send(1, 21);
  expect(hook.result.current.runColumns[0]).toMatchObject({ done: 121, total: 900 });
  for (let i = 1; i < 9; i++) send(i, 100);
  expect(hook.result.current.runColumns).toEqual([]);
  activeJobIds = ['next'];
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1'], activeJobIds, 5));
  act(() => sse.onJobProgress?.({
    jobId: 'next', columnId: 'c1', kind: 'lookup', done: 1, total: 5,
    found: 1, noMatch: 0, failed: 0, notRun: 0, spent: 0,
  }));
  expect(hook.result.current.runColumns[0]).toMatchObject({ done: 1, total: 5 });
});

it('[QA78] uses the restored column total instead of the estimate for all columns', () => {
  activeJobIds = ['first', 'second'];
  const { hook } = setup();
  act(() => hook.result.current.handlePollTableRows(2000, 'jobColumn', ['c1', 'c2'], activeJobIds, 300));
  act(() => hook.result.current.registerActiveJobs(activeJobIds.map(jobId => ({
    jobId, columnIds: ['c1', 'c2'], columns: { c1: { total: 100, done: 0 }, c2: { total: 50, done: 0 } },
  }))));
  act(() => sse.onJobProgress?.({
    jobId: 'first', columnId: 'c1', kind: 'lookup', done: 40, total: 100,
    found: 40, noMatch: 0, failed: 0, notRun: 0, spent: 0,
  }));
  expect(hook.result.current.runColumns[0]).toMatchObject({ done: 40, total: 200 });
});
