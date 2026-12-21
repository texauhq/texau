import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  BulkUpdateCellsRequest,
  BulkUpdateCellsResponse,
  CreateRowResponse,
  TableColumn,
  TableRowData,
} from '@/services/types';

vi.mock('../../hooks/useSSE', () => ({
  useSSE: () => ({ disconnect: vi.fn(), connectionState: 'connected' }),
}));
vi.mock('@sentry/nextjs', () => ({ captureException: vi.fn(), captureMessage: vi.fn() }));
vi.mock('@repo/design-system/lib/utils', () => ({
  handleError: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

import { useTableData } from './useTableData';

function col(overrides: Partial<TableColumn> & { id: string }): TableColumn {
  return {
    type: 'text',
    name: overrides.id,
    displayName: overrides.id,
    description: null,
    columnType: 'static',
    dataType: 'text',
    columnOrder: 0,
    isVisible: true,
    createdAt: '',
    updatedAt: '',
    ...overrides,
  };
}

type CreateRowFn = (tableId: string, count: number) => Promise<CreateRowResponse>;
type BulkUpdateCellsFn = (
  tableId: string,
  payload: BulkUpdateCellsRequest
) => Promise<BulkUpdateCellsResponse>;

function setup(opts: {
  columns: TableColumn[];
  rows: TableRowData[];
  createRow?: ReturnType<typeof vi.fn<CreateRowFn>>;
  bulkUpdateCells?: ReturnType<typeof vi.fn<BulkUpdateCellsFn>>;
  canEditCells?: boolean;
  gridApi?: any;
  searchValue?: string;
}) {
  const getWorkspaceTable = vi.fn().mockResolvedValue({
    data: { id: 't1', columns: opts.columns },
  });
  const getTableRows = vi.fn().mockResolvedValue({
    data: opts.rows,
    pagination: { total: opts.rows.length, totalPages: 1 },
  });
  const createRow =
    opts.createRow ??
    vi.fn<CreateRowFn>().mockImplementation(async (_tableId: string, count: number) => ({
      message: 'ok',
      data: Array.from({ length: count }, (_, i) => ({ id: `new-r-${i + 1}` }) as unknown as string),
    }));
  const bulkUpdateCells =
    opts.bulkUpdateCells ??
    vi.fn<BulkUpdateCellsFn>().mockImplementation(async (_tableId: string, payload: BulkUpdateCellsRequest) => {
      const byRow = new Map<string, Record<string, unknown>>();
      for (const edit of payload.edits) {
        const row = byRow.get(edit.rowId) ?? { id: edit.rowId };
        row[edit.columnId] = { value: edit.value, status: 'completed' };
        byRow.set(edit.rowId, row);
      }
      return {
        message: 'ok',
        updatedRows: [...byRow.values()] as unknown as TableRowData[],
        errors: [],
      };
    });

  const args = {
    tableId: 't1',
    isAuthReady: true,
    pageSize: 50,
    scrollGuardResetDelayMs: 0,
    searchValue: opts.searchValue ?? '',
    getFilterForApi: () => null,
    getWorkspaceTable,
    getTableRows,
    updateCellValue: vi.fn(),
    bulkUpdateCells,
    createRow,
    canEditCells: opts.canEditCells ?? true,
    getActiveJobIds: vi.fn().mockResolvedValue([]),
    gridApiRef: { current: opts.gridApi ?? null } as any,
  };

  const hook = renderHook(() => useTableData(args));
  return { hook, createRow, bulkUpdateCells, getTableRows, getWorkspaceTable };
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe('useTableData handleTabularPaste', () => {
  it('auto-expands rows from 1 to 10 and writes all pasted cells with source="paste"', async () => {
    const columns = [
      col({ id: 'c1', columnOrder: 1 }),
      col({ id: 'c2', columnOrder: 2 }),
    ];
    const initialRows = [{ id: 'r1', c1: { value: 'old' } } as unknown as TableRowData];
    const s = setup({ columns, rows: initialRows });

    await waitFor(() => {
      expect(s.hook.result.current.data).toHaveLength(1);
    });

    const matrix = Array.from({ length: 10 }, (_, i) => [`name-${i + 1}`, `co-${i + 1}`]);

    await act(async () => {
      await s.hook.result.current.handleTabularPaste(0, 'c1', matrix);
    });

    expect(s.createRow).toHaveBeenCalledTimes(1);
    expect(s.createRow).toHaveBeenCalledWith('t1', 9);

    expect(s.bulkUpdateCells).toHaveBeenCalledTimes(1);
    const payload = s.bulkUpdateCells.mock.calls[0][1] as BulkUpdateCellsRequest;
    expect(payload.source).toBe('paste');
    expect(payload.edits).toHaveLength(20);
    expect(payload.edits[0]).toEqual({ rowId: 'r1', columnId: 'c1', value: 'name-1' });
    expect(payload.edits[18]).toEqual({ rowId: 'new-r-9', columnId: 'c1', value: 'name-10' });
    expect(payload.edits[19]).toEqual({ rowId: 'new-r-9', columnId: 'c2', value: 'co-10' });

    expect(s.hook.result.current.data).toHaveLength(10);
    expect(s.hook.result.current.totalRows).toBe(10);
    expect((s.hook.result.current.data[9] as any).c2.value).toBe('co-10');
  });

  it('chunks row creation at <= 1000 and bulkUpdateCells at <= 5000', async () => {
    const columns = [
      col({ id: 'c1', columnOrder: 1 }),
      col({ id: 'c2', columnOrder: 2 }),
      col({ id: 'c3', columnOrder: 3 }),
    ];
    const initialRows = [{ id: 'r1' } as unknown as TableRowData];
    let seq = 0;
    const createRow = vi.fn<CreateRowFn>().mockImplementation(async (_tableId: string, count: number) => ({
      message: 'ok',
      data: Array.from({ length: count }, () => `gen-${++seq}`),
    }));

    const s = setup({ columns, rows: initialRows, createRow });

    await waitFor(() => {
      expect(s.hook.result.current.data).toHaveLength(1);
    });

    // 2500 rows x 3 cols = 7500 edits; neededRows = 2499
    const matrix = Array.from({ length: 2500 }, (_, i) => [`a${i}`, `b${i}`, `c${i}`]);

    await act(async () => {
      await s.hook.result.current.handleTabularPaste(0, 'c1', matrix);
    });

    expect(createRow.mock.calls.map((c) => c[1])).toEqual([1000, 1000, 499]);
    expect(s.bulkUpdateCells).toHaveBeenCalledTimes(2);
    expect(s.bulkUpdateCells.mock.calls[0][1].edits).toHaveLength(5000);
    expect(s.bulkUpdateCells.mock.calls[1][1].edits).toHaveLength(2500);
    expect(s.hook.result.current.data).toHaveLength(2500);
  });

  it('skips hidden, system, and non-static columns and blocks paste on non-editable columns', async () => {
    const columns = [
      col({ id: 'c1', columnOrder: 1, columnType: 'static' }),
      col({ id: 'c-hidden', columnOrder: 2, columnType: 'static', isVisible: false }),
      col({ id: 'c-proc', columnOrder: 3, columnType: 'processor' }),
      col({ id: 'c-der', columnOrder: 4, columnType: 'derived' }),
      col({ id: 'c2', columnOrder: 5, columnType: 'static' }),
    ];
    const initialRows = [{ id: 'r1' } as unknown as TableRowData];
    const s = setup({ columns, rows: initialRows });

    await waitFor(() => {
      expect(s.hook.result.current.data).toHaveLength(1);
    });

    await act(async () => {
      await s.hook.result.current.handleTabularPaste(0, 'c1', [['v1', 'v2', 'extra-ignored']]);
    });

    expect(s.bulkUpdateCells).toHaveBeenCalledTimes(1);
    expect(s.bulkUpdateCells.mock.calls[0][1].edits).toEqual([
      { rowId: 'r1', columnId: 'c1', value: 'v1' },
      { rowId: 'r1', columnId: 'c2', value: 'v2' },
    ]);

    s.bulkUpdateCells.mockClear();
    s.createRow.mockClear();

    // Pasting starting on system or processor columns does nothing and creates no rows
    await act(async () => {
      await s.hook.result.current.handleTabularPaste(0, 'rowNumber', [['x'], ['y']]);
      await s.hook.result.current.handleTabularPaste(0, 'c-proc', [['x'], ['y']]);
    });

    expect(s.createRow).not.toHaveBeenCalled();
    expect(s.bulkUpdateCells).not.toHaveBeenCalled();
  });

  it('does not edit or create rows when canEditCells is false', async () => {
    const columns = [col({ id: 'c1', columnOrder: 1, columnType: 'static' })];
    const initialRows = [{ id: 'r1' } as unknown as TableRowData];
    const s = setup({ columns, rows: initialRows, canEditCells: false });

    await waitFor(() => {
      expect(s.hook.result.current.data).toHaveLength(1);
    });

    await act(async () => {
      await s.hook.result.current.handleTabularPaste(0, 'c1', [['v1'], ['v2']]);
    });

    expect(s.createRow).not.toHaveBeenCalled();
    expect(s.bulkUpdateCells).not.toHaveBeenCalled();
  });

  it('resolves displayed row IDs via gridApi.getDisplayedRowAtIndex under client-side sorting and expands using getDisplayedRowCount', async () => {
    const columns = [
      col({ id: 'c1', columnOrder: 1 }),
      col({ id: 'c2', columnOrder: 2 }),
    ];
    // Underlying data array order: [r1, r2, r3]
    const initialRows = [
      { id: 'r1', c1: { value: 'Charlie' } },
      { id: 'r2', c1: { value: 'Alice' } },
      { id: 'r3', c1: { value: 'Bob' } },
    ] as unknown as TableRowData[];

    // Client-side sorted display order: [r2 (Alice), r3 (Bob), r1 (Charlie)]
    const sortedRows = [initialRows[1], initialRows[2], initialRows[0]];
    const gridApi = {
      isAnyFilterPresent: () => false,
      getDisplayedRowCount: () => sortedRows.length,
      getDisplayedRowAtIndex: vi.fn((idx: number) =>
        idx >= 0 && idx < sortedRows.length ? { data: sortedRows[idx] } : undefined
      ),
      getAllDisplayedColumns: () => [{ getColId: () => 'c1' }, { getColId: () => 'c2' }],
    };

    const s = setup({ columns, rows: initialRows, gridApi });

    await waitFor(() => {
      expect(s.hook.result.current.data).toHaveLength(3);
    });

    // Paste 3 rows starting at displayed index 1 (r3, r1, then 1 newly expanded row)
    await act(async () => {
      await s.hook.result.current.handleTabularPaste(1, 'c1', [
        ['v-row1', 'b1'],
        ['v-row2', 'b2'],
        ['v-new', 'b3'],
      ]);
    });

    expect(gridApi.getDisplayedRowAtIndex).toHaveBeenCalledWith(1);
    expect(gridApi.getDisplayedRowAtIndex).toHaveBeenCalledWith(2);
    expect(s.createRow).toHaveBeenCalledTimes(1);
    expect(s.createRow).toHaveBeenCalledWith('t1', 1);

    expect(s.bulkUpdateCells).toHaveBeenCalledTimes(1);
    expect(s.bulkUpdateCells.mock.calls[0][1].edits).toEqual([
      { rowId: 'r3', columnId: 'c1', value: 'v-row1' },
      { rowId: 'r3', columnId: 'c2', value: 'b1' },
      { rowId: 'r1', columnId: 'c1', value: 'v-row2' },
      { rowId: 'r1', columnId: 'c2', value: 'b2' },
      { rowId: 'new-r-1', columnId: 'c1', value: 'v-new' },
      { rowId: 'new-r-1', columnId: 'c2', value: 'b3' },
    ]);
  });

  it('writes only to filtered displayed rows and skips row creation when a grid filter is active', async () => {
    const columns = [col({ id: 'c1', columnOrder: 1 })];
    const initialRows = [
      { id: 'r1', c1: { value: 'Alpha' } },
      { id: 'r2', c1: { value: 'Target' } },
      { id: 'r3', c1: { value: 'Gamma' } },
    ] as unknown as TableRowData[];

    // quickFilterText narrows displayed rows to [r2]
    const filteredRows = [initialRows[1]];
    const gridApi = {
      isAnyFilterPresent: () => true,
      isQuickFilterPresent: () => true,
      getDisplayedRowCount: () => filteredRows.length,
      getDisplayedRowAtIndex: vi.fn((idx: number) =>
        idx >= 0 && idx < filteredRows.length ? { data: filteredRows[idx] } : undefined
      ),
      getAllDisplayedColumns: () => [{ getColId: () => 'c1' }],
    };

    const s = setup({ columns, rows: initialRows, gridApi });

    await waitFor(() => {
      expect(s.hook.result.current.data).toHaveLength(3);
    });

    await act(async () => {
      await s.hook.result.current.handleTabularPaste(0, 'c1', [['updated-target'], ['ignored-overflow']]);
    });

    expect(s.createRow).not.toHaveBeenCalled();
    expect(s.bulkUpdateCells).toHaveBeenCalledTimes(1);
    expect(s.bulkUpdateCells.mock.calls[0][1].edits).toEqual([
      { rowId: 'r2', columnId: 'c1', value: 'updated-target' },
    ]);
  });
});
