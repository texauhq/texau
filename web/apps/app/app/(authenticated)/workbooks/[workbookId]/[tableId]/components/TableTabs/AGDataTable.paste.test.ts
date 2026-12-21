import { expect, test, describe, vi } from 'vitest';

vi.mock('@repo/design-system/components/ui/AGDataGrid/ag-grid-theme.css', () => ({}));
vi.mock('@repo/design-system/components/ui/AGDataGrid/modules', () => ({
  registerGridModules: vi.fn(),
}));
vi.mock('next/navigation', () => ({
  useParams: () => ({ workbookId: 'wb-1', tableId: 'tbl-1' }),
}));

import { resolveTabularPastePayload } from './AGDataTable';

function makeApi(opts: {
  focusedCell?: { rowIndex: number; rowPinned?: string | null; column: { getColId: () => string } } | null;
  editingCells?: unknown[];
  cellRanges?: Array<{
    startRow?: { rowIndex?: number; rowPinned?: string | null };
    startColumn?: { getColId: () => string };
  }>;
} = {}) {
  return {
    getEditingCells: () => (opts.editingCells ?? []) as any,
    getFocusedCell: () => (opts.focusedCell ?? null) as any,
    getCellRanges: () => (opts.cellRanges ?? []) as any,
  };
}

describe('resolveTabularPastePayload', () => {
  test('returns null when inside an active input/textarea/contenteditable or cell editor', () => {
    const input = document.createElement('input');
    const textarea = document.createElement('textarea');
    const ce = document.createElement('div');
    ce.setAttribute('contenteditable', 'true');
    const cell = document.createElement('div');

    const api = makeApi({
      focusedCell: { rowIndex: 0, rowPinned: null, column: { getColId: () => 'col-1' } },
    });

    expect(
      resolveTabularPastePayload({ api, gridEdition: 'community', target: input, clipboardText: 'a\tb\nc\td' })
    ).toBeNull();
    expect(
      resolveTabularPastePayload({ api, gridEdition: 'community', target: textarea, clipboardText: 'a\tb\nc\td' })
    ).toBeNull();
    expect(
      resolveTabularPastePayload({ api, gridEdition: 'community', target: ce, clipboardText: 'a\tb\nc\td' })
    ).toBeNull();

    const editingApi = makeApi({
      focusedCell: { rowIndex: 0, rowPinned: null, column: { getColId: () => 'col-1' } },
      editingCells: [{ rowIndex: 0 }],
    });
    expect(
      resolveTabularPastePayload({ api: editingApi, gridEdition: 'community', target: cell, clipboardText: 'a\tb\nc\td' })
    ).toBeNull();
  });

  test('delegates single-cell paste to AG Grid in enterprise edition, but intercepts in community edition', () => {
    const cell = document.createElement('div');
    const api = makeApi({
      focusedCell: { rowIndex: 2, rowPinned: null, column: { getColId: () => 'col-name' } },
    });

    expect(
      resolveTabularPastePayload({ api, gridEdition: 'enterprise', target: cell, clipboardText: 'hello' })
    ).toBeNull();

    expect(
      resolveTabularPastePayload({ api, gridEdition: 'community', target: cell, clipboardText: 'hello' })
    ).toEqual({
      startRowIndex: 2,
      startColId: 'col-name',
      matrix: [['hello']],
    });
  });

  test('intercepts multi-row and multi-column pastes in both enterprise and community editions', () => {
    const cell = document.createElement('div');
    const api = makeApi({
      focusedCell: { rowIndex: 1, rowPinned: null, column: { getColId: () => 'col-1' } },
    });

    expect(
      resolveTabularPastePayload({ api, gridEdition: 'enterprise', target: cell, clipboardText: 'a\tb\nc\td\n' })
    ).toEqual({
      startRowIndex: 1,
      startColId: 'col-1',
      matrix: [
        ['a', 'b'],
        ['c', 'd'],
      ],
    });

    expect(
      resolveTabularPastePayload({ api, gridEdition: 'community', target: cell, clipboardText: 'a,b\nc,d' })
    ).toEqual({
      startRowIndex: 1,
      startColId: 'col-1',
      matrix: [
        ['a', 'b'],
        ['c', 'd'],
      ],
    });
  });

  test('falls back to cell range when focusedCell is null and skips pinned rows', () => {
    const cell = document.createElement('div');
    const rangeApi = makeApi({
      focusedCell: null,
      cellRanges: [{ startRow: { rowIndex: 3, rowPinned: null }, startColumn: { getColId: () => 'col-2' } }],
    });

    expect(
      resolveTabularPastePayload({ api: rangeApi, gridEdition: 'enterprise', target: cell, clipboardText: 'x\ty' })
    ).toEqual({
      startRowIndex: 3,
      startColId: 'col-2',
      matrix: [['x', 'y']],
    });

    const pinnedApi = makeApi({
      focusedCell: { rowIndex: 0, rowPinned: 'top', column: { getColId: () => 'col-2' } },
    });
    expect(
      resolveTabularPastePayload({ api: pinnedApi, gridEdition: 'community', target: cell, clipboardText: 'x\ty' })
    ).toBeNull();
  });
});
