import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import type { RowUpdatedEvent, TableRowData } from '@/services/types';

type SSEOptions = {
  onConnected?: () => void;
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
  toast: { success: vi.fn(), error: vi.fn() },
}));

import { useTableData } from './useTableData';

const actor = { type: 'user' as const, id: 'u2', label: 'Sam' };

function row(id: string, value: unknown): TableRowData {
  return { id, name: { value, status: 'completed' } } as unknown as TableRowData;
}

function cellEvent(rowVersion: number, value: unknown, rowId = 'r1', columnId = 'name'): RowUpdatedEvent {
  return {
    eventType: 'cell_updated',
    tableId: 't1',
    rowIds: [rowId],
    timestamp: '2026-12-01T10:00:00Z',
    cells: [{ rowId, columnId, rowVersion, value, actor }],
  };
}

function setup(
  opts: {
    getRows?: () => TableRowData[];
    editing?: { rowId: string; columnId: string } | null;
    updateCellValue?: any;
    bulkUpdateCells?: any;
    rows?: TableRowData[];
    onCellsStarted?: (ids: string[]) => void;
    onRowsDeleted?: (tableId: string, ids: string[]) => void;
  } = {}
) {
  const getTableRows = vi.fn().mockImplementation(async () => ({
    data: opts.getRows ? opts.getRows() : (opts.rows ?? [row('r1', 'server')]),
    pagination: { total: 1, totalPages: 1 },
  }));
  const updateCellValue = opts.updateCellValue ?? vi.fn();
  let editing = opts.editing ?? null;
  const listeners = new Set<(e: any) => void>();
  const gridApiRef = {
    current: {
      getEditingCells: () => (editing ? [{ rowIndex: 0, column: { getColId: () => editing!.columnId }, rowPinned: null }] : []),
      getDisplayedRowAtIndex: () => (editing ? { data: { id: editing.rowId } } : undefined),
      addEventListener: (_type: string, fn: (e: any) => void) => listeners.add(fn),
      removeEventListener: (_type: string, fn: (e: any) => void) => listeners.delete(fn),
    },
  };
  /** Simulates AG Grid closing the editor; valueChanged is true for a commit, false for Escape. */
  const stopEditing = (valueChanged: boolean) => {
    const { rowId, columnId } = editing!;
    const e = { node: { data: { id: rowId } }, column: { getColId: () => columnId }, valueChanged };
    editing = null;
    for (const fn of [...listeners]) fn(e);
  };
  // Stable references: the hook has effects keyed on these, so fresh mocks per render would loop.
  const args = {
    tableId: 't1',
    isAuthReady: true,
    pageSize: 50,
    scrollGuardResetDelayMs: 0,
    searchValue: '',
    getFilterForApi: () => null,
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
    getTableRows,
    updateCellValue,
    bulkUpdateCells: opts.bulkUpdateCells ?? vi.fn(),
    getActiveJobIds: vi.fn().mockResolvedValue([]),
    gridApiRef: gridApiRef as any,
    onCellsStarted: opts.onCellsStarted,
    onRowsDeleted: opts.onRowsDeleted,
  };
  const hook = renderHook(() => useTableData(args));
  return { hook, getTableRows, updateCellValue, stopEditing };
}

const valueOf = (hook: ReturnType<typeof setup>['hook'], rowId = 'r1') =>
  (hook.result.current.data.find((r) => r.id === rowId) as any)?.name?.value;

beforeEach(() => {
  sse = {};
  vi.clearAllMocks();
});

async function loaded(s: ReturnType<typeof setup>) {
  await act(async () => {
    await s.hook.result.current.refreshTableData();
  });
  s.getTableRows.mockClear();
}

it('patches one cell in place and does not refetch', async () => {
  const s = setup();
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(3, 'remote')));
  expect(valueOf(s.hook)).toBe('remote');
  expect((s.hook.result.current.data[0] as any).name.status).toBe('completed');
  await new Promise((r) => setTimeout(r, 700));
  expect(s.getTableRows).not.toHaveBeenCalled();
});

it('keeps the newer value when events arrive 6 then 5', async () => {
  const s = setup();
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(6, 'six')));
  act(() => sse.onRowUpdated?.(cellEvent(5, 'five')));
  expect(valueOf(s.hook)).toBe('six');
});

it('does not overwrite a cell that is being edited; the commit sends the user value', async () => {
  const updateCellValue = vi.fn().mockResolvedValue({ message: 'ok', data: { ...row('r1', 'mine'), rowVersion: 8 } });
  const s = setup({ editing: { rowId: 'r1', columnId: 'name' }, updateCellValue });
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(7, 'remote')));
  expect(valueOf(s.hook)).toBe('server');
  await act(async () => {
    await s.hook.result.current.handleCellUpdate('r1', 'name', 'mine');
  });
  expect(updateCellValue).toHaveBeenCalledWith('t1', 'r1', 'name', 'mine');
  expect(valueOf(s.hook)).toBe('mine');
  // the skipped version was still recorded, so a replay of it stays dropped
  act(() => sse.onRowUpdated?.(cellEvent(7, 'remote')));
  expect(valueOf(s.hook)).toBe('mine');
});

// QA-005: the other page's winning event lands while our PATCH is in flight; the response (an older
// snapshot of the row) must not put our losing value back.
it('keeps a newer remote value that arrived while our own write was in flight', async () => {
  let resolve!: (v: unknown) => void;
  const updateCellValue = vi.fn().mockReturnValue(new Promise((r) => (resolve = r)));
  const s = setup({ updateCellValue });
  await loaded(s);
  let write!: Promise<void>;
  act(() => {
    write = s.hook.result.current.handleCellUpdate('r1', 'name', 'by B');
  });
  act(() => sse.onRowUpdated?.(cellEvent(6, 'by A')));
  expect(valueOf(s.hook)).toBe('by A');
  await act(async () => {
    resolve({ message: 'ok', data: { ...row('r1', 'by B'), rowVersion: 5 } });
    await write;
  });
  expect(valueOf(s.hook)).toBe('by A');
});

// Review round: the PATCH response is a whole-row snapshot, so a newer event for a SIBLING column
// (UI-conc-02 ordering) must survive it too.
const two = (name: unknown, other: unknown) =>
  ({ id: 'r1', name: { value: name, status: 'completed' }, other: { value: other, status: 'completed' } }) as unknown as TableRowData;
const otherValueOf = (hook: ReturnType<typeof setup>['hook']) => (hook.result.current.data[0] as any).other?.value;

it('keeps a newer event for another column that arrived while our write was in flight', async () => {
  let resolve!: (v: unknown) => void;
  const updateCellValue = vi.fn().mockReturnValue(new Promise((r) => (resolve = r)));
  const s = setup({ updateCellValue, rows: [two('old', 'x')] });
  await loaded(s);
  let write!: Promise<void>;
  act(() => {
    write = s.hook.result.current.handleCellUpdate('r1', 'other', 'mine');
  });
  act(() => sse.onRowUpdated?.(cellEvent(6, 'by A')));
  await act(async () => {
    resolve({ message: 'ok', data: { ...two('old', 'mine'), rowVersion: 5 } });
    await write;
  });
  expect(valueOf(s.hook)).toBe('by A');
  expect(otherValueOf(s.hook)).toBe('mine');
});

it('keeps a newer event for another column when a bulk write answers with an older row', async () => {
  let resolve!: (v: unknown) => void;
  const bulkUpdateCells = vi.fn().mockReturnValue(new Promise((r) => (resolve = r)));
  const s = setup({ bulkUpdateCells, rows: [two('old', 'x')] });
  await loaded(s);
  let write!: Promise<void>;
  act(() => {
    write = s.hook.result.current.handleBulkCellUpdate([{ rowId: 'r1', columnId: 'other', value: 'pasted' }]);
  });
  act(() => sse.onRowUpdated?.(cellEvent(6, 'by A')));
  await act(async () => {
    resolve({ message: 'ok', updatedRows: [two('old', 'pasted')], rowVersions: { r1: 5 }, errors: [] });
    await write;
  });
  expect(valueOf(s.hook)).toBe('by A');
  expect(otherValueOf(s.hook)).toBe('pasted');
});

it('keeps the parked remote value when the response is older than it', async () => {
  const updateCellValue = vi.fn().mockResolvedValue({ message: 'ok', data: { ...row('r1', 'mine'), rowVersion: 5 } });
  const s = setup({ editing: { rowId: 'r1', columnId: 'name' }, updateCellValue });
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(7, 'remote')));
  await act(async () => {
    await s.hook.result.current.handleCellUpdate('r1', 'name', 'mine');
  });
  act(() => s.stopEditing(false));
  expect(valueOf(s.hook)).toBe('remote');
});

// Review round 2: the backend omits cells that did not exist at its re-read, so the response can lack
// a sibling column the grid already holds at a newer version.
it('keeps a newer sibling cell that the write response does not carry', async () => {
  let resolve!: (v: unknown) => void;
  const updateCellValue = vi.fn().mockReturnValue(new Promise((r) => (resolve = r)));
  const s = setup({ updateCellValue, rows: [row('r1', 'old')] });
  await loaded(s);
  let write!: Promise<void>;
  act(() => {
    write = s.hook.result.current.handleCellUpdate('r1', 'name', 'mine');
  });
  act(() => sse.onRowUpdated?.(cellEvent(6, 'by B', 'r1', 'other')));
  await act(async () => {
    resolve({ message: 'ok', data: { ...row('r1', 'mine'), rowVersion: 5 } });
    await write;
  });
  expect(valueOf(s.hook)).toBe('mine');
  expect(otherValueOf(s.hook)).toBe('by B');
});

it('ignores the echo of its own write', async () => {
  const updateCellValue = vi.fn().mockResolvedValue({ message: 'ok', data: { ...row('r1', 'mine'), rowVersion: 9 } });
  const s = setup({ updateCellValue });
  await loaded(s);
  await act(async () => {
    await s.hook.result.current.handleCellUpdate('r1', 'name', 'mine');
  });
  act(() => sse.onRowUpdated?.(cellEvent(9, 'mine-echo')));
  expect(valueOf(s.hook)).toBe('mine');
});

it('keeps working against an older backend: cell_updated without cells, PATCH without rowVersion', async () => {
  const updateCellValue = vi.fn().mockResolvedValue({ message: 'ok', data: row('r1', 'mine') });
  const s = setup({ updateCellValue });
  await loaded(s);
  await act(async () => {
    await s.hook.result.current.handleCellUpdate('r1', 'name', 'mine');
  });
  expect(valueOf(s.hook)).toBe('mine');
  act(() =>
    sse.onRowUpdated?.({
      eventType: 'cell_updated',
      tableId: 't1',
      rowIds: ['r1'],
      timestamp: 'x',
      rows: { r1: { name: { value: 'legacy', status: 'completed' } } },
    } as unknown as RowUpdatedEvent)
  );
  expect(valueOf(s.hook)).toBe('legacy');
});

it('drops stale cells for a row that is not loaded', async () => {
  const s = setup();
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(2, 'x', 'r-unknown')));
  expect(s.hook.result.current.data).toHaveLength(1);
});

it('still refetches after reconnect', async () => {
  const s = setup();
  await loaded(s);
  act(() => sse.onConnected?.()); // first connect
  expect(s.getTableRows).not.toHaveBeenCalled();
  act(() => sse.onConnected?.()); // reconnect
  await waitFor(() => expect(s.getTableRows).toHaveBeenCalledTimes(1));
});

it('a refetch resets seen versions so a later lower version from a fresh state applies', async () => {
  const s = setup();
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(6, 'six')));
  await act(async () => {
    await s.hook.result.current.refreshTableData();
  });
  expect(valueOf(s.hook)).toBe('server');
  act(() => sse.onRowUpdated?.(cellEvent(6, 'six-again')));
  expect(valueOf(s.hook)).toBe('six-again');
});

it('records rowVersions from a bulk response and drops the echo, except for failed edits', async () => {
  const bulkUpdateCells = vi.fn().mockResolvedValue({
    message: 'ok',
    updatedRows: [row('r1', 'pasted')],
    rowVersions: { r1: 12 },
    errors: [{ rowId: 'r1', columnId: 'bad', code: 'invalid', message: 'no' }],
  });
  const s = setup({ bulkUpdateCells });
  await loaded(s);
  await act(async () => {
    await s.hook.result.current.handleBulkCellUpdate([
      { rowId: 'r1', columnId: 'name', value: 'pasted' },
      { rowId: 'r1', columnId: 'bad', value: 'x' },
    ]);
  });
  act(() => sse.onRowUpdated?.(cellEvent(12, 'echo')));
  expect(valueOf(s.hook)).toBe('pasted');
  act(() => sse.onRowUpdated?.(cellEvent(12, 'older-write', 'r1', 'bad')));
  expect((s.hook.result.current.data[0] as any).bad?.value).toBe('older-write');
});

// C1: the workflow producer sends `rows` (full cell objects) and `cells` (versions) in one event.
function workflowEvent(rowVersion: number, cell: Record<string, unknown>, columnId = 'name'): RowUpdatedEvent {
  return {
    eventType: 'cell_updated',
    tableId: 't1',
    rowIds: ['r1'],
    timestamp: '2026-12-01T10:00:00Z',
    rows: { r1: { [columnId]: { userErrorMessage: null, validationError: null, waterfallSuccessfulProviderId: null, rowVersion, ...cell } } },
    cells: [{ rowId: 'r1', columnId, rowVersion, value: cell.value, actor: { type: 'workflow', id: 'job-1' } }],
  } as unknown as RowUpdatedEvent;
}

it('applies status, error text and the started signal from a workflow cell_updated', async () => {
  const onCellsStarted = vi.fn();
  const s = setup({ onCellsStarted });
  await loaded(s);
  const cell = () => (s.hook.result.current.data[0] as any).name;

  act(() => sse.onRowUpdated?.(workflowEvent(2, { value: null, status: 'processing' })));
  expect(cell().status).toBe('processing');
  expect(onCellsStarted).toHaveBeenCalledWith(['name']);

  act(() => sse.onRowUpdated?.(workflowEvent(3, { value: 'Ada', status: 'completed' })));
  expect(cell()).toMatchObject({ value: 'Ada', status: 'completed' });

  act(() => sse.onRowUpdated?.(workflowEvent(4, { value: null, status: 'failed', userErrorMessage: 'Provider down' })));
  expect(cell()).toMatchObject({ value: null, status: 'failed', userErrorMessage: 'Provider down' });
});

it('still rejects a stale workflow cell, status included', async () => {
  const s = setup();
  await loaded(s);
  act(() => sse.onRowUpdated?.(workflowEvent(5, { value: 'new', status: 'completed' })));
  act(() => sse.onRowUpdated?.(workflowEvent(4, { value: null, status: 'processing' })));
  expect((s.hook.result.current.data[0] as any).name).toMatchObject({ value: 'new', status: 'completed' });
});

// I2
it('applies a newer remote value that arrived during editing when the editor is cancelled', async () => {
  const s = setup({ editing: { rowId: 'r1', columnId: 'name' } });
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(10, 'new')));
  expect(valueOf(s.hook)).toBe('server');
  act(() => s.stopEditing(false));
  expect(valueOf(s.hook)).toBe('new');
});

it('discards the pending remote value when the editor commits a local change', async () => {
  const updateCellValue = vi.fn().mockResolvedValue({ message: 'ok', data: { ...row('r1', 'mine'), rowVersion: 11 } });
  const s = setup({ editing: { rowId: 'r1', columnId: 'name' }, updateCellValue });
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(10, 'new')));
  act(() => s.stopEditing(true));
  expect(valueOf(s.hook)).toBe('server');
  await act(async () => {
    await s.hook.result.current.handleCellUpdate('r1', 'name', 'mine');
  });
  expect(valueOf(s.hook)).toBe('mine');
});

// I3
it('seeds seen versions from the loaded rows so a late older event cannot overwrite them', async () => {
  const s = setup({ rows: [{ ...row('r1', 'server'), rowVersion: 12 } as TableRowData] });
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(11, 'late-old')));
  expect(valueOf(s.hook)).toBe('server');
  act(() => sse.onRowUpdated?.(cellEvent(13, 'fresh')));
  expect(valueOf(s.hook)).toBe('fresh');
});

// Round 2, I2: a reload must not let an older pending remote value win on cancel.
it('drops a pending remote value that is older than the reloaded row when the editor is cancelled', async () => {
  let rows = [row('r1', 'server')];
  const s = setup({ editing: { rowId: 'r1', columnId: 'name' }, getRows: () => rows });
  await loaded(s);
  act(() => sse.onRowUpdated?.(cellEvent(10, 'old-pending')));
  rows = [{ ...row('r1', 'newer-from-server'), rowVersion: 12 } as TableRowData];
  await act(async () => {
    await s.hook.result.current.refreshTableData();
  });
  expect(valueOf(s.hook)).toBe('newer-from-server');
  act(() => s.stopEditing(false));
  expect(valueOf(s.hook)).toBe('newer-from-server');
});

// Round 2: backend user-edit events now carry `rows` too.
it('a user-actor cell_updated with rows clears a failed cell status and error in another browser', async () => {
  const failed = { id: 'r1', name: { value: null, status: 'failed', userErrorMessage: 'Provider down' } } as unknown as TableRowData;
  const s = setup({ rows: [failed] });
  await loaded(s);
  act(() =>
    sse.onRowUpdated?.({
      eventType: 'cell_updated',
      tableId: 't1',
      rowIds: ['r1'],
      timestamp: 'x',
      rows: { r1: { name: { value: 'typed', status: 'completed', userErrorMessage: null, validationError: null, waterfallSuccessfulProviderId: null } } },
      cells: [{ rowId: 'r1', columnId: 'name', rowVersion: 3, value: 'typed', actor }],
    } as unknown as RowUpdatedEvent)
  );
  expect((s.hook.result.current.data[0] as any).name).toMatchObject({ value: 'typed', status: 'completed', userErrorMessage: null });
});

it('reconciles a late deletion already reflected in the page total', async () => {
  const onRowsDeleted = vi.fn();
  const s = setup({ onRowsDeleted });
  await loaded(s);
  act(() => sse.onRowUpdated?.({ eventType: 'row_deleted', tableId: 't1', rowIds: ['gone'], timestamp: 'x' }));
  expect(onRowsDeleted).toHaveBeenCalledWith('t1', ['gone']);
  await waitFor(() => expect(s.getTableRows).toHaveBeenCalledTimes(1), { timeout: 2000 });
  expect(s.hook.result.current.totalRows).toBe(1);
});
