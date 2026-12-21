import { act, renderHook } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import type { TableColumn, TableRowData } from '@/services/types';

const openConnectRichApi = vi.hoisted(() => vi.fn());
const toast = vi.hoisted(() => ({
  success: vi.fn(),
  warning: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));

const caps = vi.hoisted(() => ({ richApiRequired: true }));
vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => false,
  useCapabilities: () => caps,
}));
vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi }),
}));
vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast,
}));

import { useColumnRunner } from './useColumnRunner';

function col(partial: Partial<TableColumn>): TableColumn {
  return {
    id: 'col-1',
    type: 'processor',
    columnType: 'processor',
    name: 'Email',
    displayName: 'Email',
    description: null,
    createdAt: '',
    updatedAt: '',
    ...partial,
  } as TableColumn;
}

const rows: TableRowData[] = [
  { id: 'r1' } as TableRowData,
  { id: 'r2' } as TableRowData,
];

beforeEach(() => {
  caps.richApiRequired = true;
  vi.clearAllMocks();
});

it('passes onlyEmpty: true by default, passes jobIds to jobColumn polling for all column types, and invalidates Run cache', async () => {
  const runTable = vi.fn().mockResolvedValue({ data: [{ jobId: 'job-1', rowCount: 2 }] });
  const onPollTableRows = vi.fn();
  const onInvalidateRunCache = vi.fn();

  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-proc', columnType: 'processor' }), col({ id: 'col-der', columnType: 'derived' })],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
      onPollTableRows,
      onInvalidateRunCache,
    })
  );

  await act(async () => {
    await result.current.runColumn('all', 'col-proc');
  });

  expect(runTable).toHaveBeenCalledWith(
    't1',
    expect.objectContaining({
      targetType: 'column',
      columnIds: ['col-proc'],
      onlyEmpty: true,
      rowIds: ['r1', 'r2'],
    })
  );
  expect(onInvalidateRunCache).toHaveBeenCalledTimes(1);
  expect(onPollTableRows).toHaveBeenCalledWith(2000, 'jobColumn', ['col-proc'], ['job-1']);

  await act(async () => {
    await result.current.runColumn('all', 'col-der', { onlyEmpty: false });
  });

  expect(runTable).toHaveBeenLastCalledWith(
    't1',
    expect.objectContaining({
      targetType: 'column',
      columnIds: ['col-der'],
      onlyEmpty: false,
      rowIds: ['r1', 'r2'],
    })
  );
  expect(onInvalidateRunCache).toHaveBeenCalledTimes(2);
  expect(onPollTableRows).toHaveBeenLastCalledWith(2000, 'jobColumn', ['col-der'], ['job-1']);
});

it('omits onlyEmpty when running a waterfall parent column with onlyEmpty: true', async () => {
  const runTable = vi.fn().mockResolvedValue({ data: [{ jobId: 'job-wf', rowCount: 2 }] });
  const onPollTableRows = vi.fn();

  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-wf', columnType: 'processor', waterfallGroupId: 'wg-1' })],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
      onPollTableRows,
    })
  );

  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
  await act(async () => {
    await result.current.runColumn('all', 'col-wf', { onlyEmpty: true });
  });
  expect(confirm).toHaveBeenCalledTimes(1);
  confirm.mockReturnValue(false);
  await act(async () => {
    await result.current.runColumn('all', 'col-wf', { onlyEmpty: true });
  });
  expect(runTable).toHaveBeenCalledTimes(1);
  confirm.mockRestore();

  const payload = runTable.mock.calls[0]?.[1] as Record<string, unknown>;
  expect(payload.onlyEmpty).toBeUndefined();
  expect(onPollTableRows).toHaveBeenCalledWith(2000, 'jobColumn', ['col-wf'], ['job-wf']);
});

it('opens Connect RichAPI modal in-place when runTable fails with RICHAPI_NOT_CONNECTED', async () => {
  const runTable = vi.fn().mockRejectedValue({
    status: 409,
    data: { code: 'RICHAPI_NOT_CONNECTED' },
  });

  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-proc', columnType: 'processor' })],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );

  await act(async () => {
    await result.current.runColumn('all', 'col-proc');
  });

  expect(toast.error).toHaveBeenCalledWith('Connect a RichAPI key to run enrichments. Nothing ran.');
  // The dialog opens by itself: a toast alone was easy to miss and left the cell on Run.
  expect(openConnectRichApi).toHaveBeenCalledOnce();
});

it('opens Connect RichAPI when a row run is refused for a missing key', async () => {
  openConnectRichApi.mockClear();
  const runTable = vi.fn().mockRejectedValue({ status: 409, data: { code: 'RICHAPI_NOT_CONNECTED' } });
  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-proc', columnType: 'processor' })],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );
  await act(async () => {
    await result.current.runRow('r1');
  });
  expect(openConnectRichApi).toHaveBeenCalledOnce();
});

async function runPayload(column: TableColumn, options?: { onlyEmpty?: boolean }) {
  const runTable = vi.fn().mockResolvedValue({ data: [{ jobId: 'job-1', rowCount: 2 }] });
  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [column],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );
  await act(async () => {
    await result.current.runColumn('all', column.id, options);
  });
  return runTable.mock.calls[0]?.[1] as Record<string, unknown>;
}

it('runColumn sends recomputeFormulas for derived columns', async () => {
  const payload = await runPayload(col({ id: 'col-der', columnType: 'derived' }));
  expect(payload.recomputeFormulas).toBe(true);
  expect(payload.forceRerun).toBeUndefined();
  expect(payload.onlyEmpty).toBe(false);
});

it('runColumn does not force a default run of a derived waterfall parent', async () => {
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
  const payload = await runPayload(col({ id: 'col-wf', columnType: 'derived', waterfallGroupId: 'wg-1' }));
  expect(payload).not.toHaveProperty('recomputeFormulas');
  expect(confirm).toHaveBeenCalled();
  confirm.mockRestore();
});

it('runColumn forces an explicit rerun of a derived waterfall parent', async () => {
  const payload = await runPayload(
    col({ id: 'col-wf', columnType: 'derived', waterfallGroupId: 'wg-1' }),
    { onlyEmpty: false }
  );
  expect(payload.recomputeFormulas).toBe(true);
  expect(payload.forceRerun).toBeUndefined();
});

it('runColumn never asks for credit confirmation on a free auto-trigger formula', async () => {
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
  const formula = col({
    id: 'col-der',
    columnType: 'derived',
    columnOrder: 1,
    derivedConfig: { run_settings: { auto_trigger: true } },
  });
  const paid = col({ id: 'col-paid', columnType: 'processor', columnOrder: 2 });
  const runTable = vi.fn().mockResolvedValue({ data: [] });
  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [formula, paid],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );
  await act(async () => {
    await result.current.runColumn('all', 'col-der');
  });
  expect(confirm).not.toHaveBeenCalled();
  const payload = runTable.mock.calls[0]?.[1] as Record<string, unknown>;
  expect(payload.onlyEmpty).toBe(false);
  expect(payload.recomputeFormulas).toBe(true);
  expect(payload.forceRerun).toBeUndefined();
  confirm.mockRestore();
});

it('runColumn uses a zero estimate for a free formula', async () => {
  const runTable = vi.fn().mockResolvedValue({ data: [] });
  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-der', columnType: 'derived' })],
      data: rows,
      tableRowCount: 2,
      creditCostEstimate: 50,
      credits: { availableCredits: 0 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );
  await act(async () => {
    await result.current.runColumn('all', 'col-der');
  });
  expect(toast.warning).not.toHaveBeenCalled();
  expect(runTable).toHaveBeenCalled();
});

it('runCell forces the rerun', async () => {
  const runTable = vi.fn().mockResolvedValue({ data: [] });
  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-proc' })],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );
  await act(async () => {
    await result.current.runCell('r1', 'col-proc');
  });
  expect(runTable.mock.calls[0]?.[1]).toMatchObject({ targetType: 'cell', recomputeFormulas: true });
  expect(runTable.mock.calls[0]?.[1]).not.toHaveProperty('forceRerun');
});

it('runColumn sends recomputeFormulas and onlyEmpty false on rerun', async () => {
  const payload = await runPayload(col({ id: 'col-proc' }), { onlyEmpty: false });
  expect(payload.recomputeFormulas).toBe(true);
  expect(payload.forceRerun).toBeUndefined();
  expect(payload.onlyEmpty).toBe(false);
});

it('runColumn does not force a default processor run', async () => {
  const payload = await runPayload(col({ id: 'col-proc' }));
  expect(payload).not.toHaveProperty('recomputeFormulas');
});

it.each(['column', 'row', 'cell'])('hosted: a %s run refused for a missing key says so without asking for one', async (kind) => {
  caps.richApiRequired = false;
  const runTable = vi.fn().mockRejectedValue({ status: 409, data: { code: 'RICHAPI_NOT_CONNECTED' } });
  const { result } = renderHook(() =>
    useColumnRunner({
      tableId: 't1',
      apiColumns: [col({ id: 'col-proc', columnType: 'processor' })],
      data: rows,
      tableRowCount: 2,
      credits: { availableCredits: 100 },
      user: { id: 'u1' },
      activeWorkspace: { id: 'w1', orgId: 'o1' },
      isAuthReady: true,
      runTable,
    })
  );
  await act(async () => {
    if (kind === 'column') await result.current.runColumn('all', 'col-proc');
    else if (kind === 'row') await result.current.runRow('r1');
    else await result.current.runCell('r1', 'col-proc');
  });
  expect(openConnectRichApi).not.toHaveBeenCalled();
  expect(toast.error).toHaveBeenCalledExactlyOnceWith('The run did not start.');
});
