import { expect, test, vi } from 'vitest';

vi.mock('@repo/design-system/components/ui/AGDataGrid/ag-grid-theme.css', () => ({}));
vi.mock('@repo/design-system/components/ui/AGDataGrid/modules', () => ({
  registerGridModules: vi.fn(),
}));
vi.mock('next/navigation', () => ({
  useParams: () => ({ workbookId: 'wb-1', tableId: 'tbl-1' }),
}));

import { buildCellContextMenuItems } from './AGDataTable';

test('includes Rerun cell and Rerun column for action columns and triggers force rerun', () => {
  const onRunRows = vi.fn();
  const onRunCell = vi.fn();
  const onRunColumn = vi.fn();
  const onOpenRowHistory = vi.fn();

  const items = buildCellContextMenuItems({
    rowId: 'r1',
    columnId: 'col-enrich',
    rowIds: ['r1'],
    creditCostEstimate: 2,
    isActionColumn: true,
    showRowHistory: true,
    onRunRows,
    onRunCell,
    onRunColumn,
    onOpenRowHistory,
  });

  expect(items.map((item) => item.name)).toEqual([
    'Run 1 row',
    'Rerun cell',
    'Rerun column',
    'History',
  ]);

  items.find((item) => item.name === 'Rerun cell')?.action();
  expect(onRunCell).toHaveBeenCalledWith('r1', 'col-enrich');

  items.find((item) => item.name === 'Rerun column')?.action();
  expect(onRunColumn).toHaveBeenCalledWith('all', 'col-enrich', { onlyEmpty: false });
});

test('omits Rerun cell and Rerun column for static columns', () => {
  const items = buildCellContextMenuItems({
    rowId: 'r1',
    columnId: 'col-static',
    rowIds: ['r1'],
    creditCostEstimate: 1,
    isActionColumn: false,
    showRowHistory: true,
    onRunRows: vi.fn(),
    onRunCell: vi.fn(),
    onRunColumn: vi.fn(),
    onOpenRowHistory: vi.fn(),
  });

  expect(items.map((item) => item.name)).toEqual(['Run 1 row', 'History']);
});

test('hides Rerun items below member role', () => {
  const items = buildCellContextMenuItems({
    rowId: 'r1',
    columnId: 'col-enrich',
    rowIds: ['r1'],
    isActionColumn: true,
    canRerun: false,
    showRowHistory: false,
    onRunCell: vi.fn(),
    onRunColumn: vi.fn(),
    onOpenRowHistory: vi.fn(),
  });
  expect(items.map((item) => item.name)).toEqual([]);
});


test('includes Lock cell / Unlock cell when onToggleManualOverride is provided', () => {
  const onToggle = vi.fn();
  const locked = buildCellContextMenuItems({
    rowId: 'r1',
    columnId: 'col-1',
    rowIds: ['r1'],
    isActionColumn: true,
    showRowHistory: true,
    isManualOverride: false,
    onToggleManualOverride: onToggle,
    onOpenRowHistory: vi.fn(),
  });
  expect(locked.map((item) => item.name)).toContain('Lock cell');
  locked.find((item) => item.name === 'Lock cell')?.action();
  expect(onToggle).toHaveBeenCalledWith('r1', 'col-1', true);

  const unlocked = buildCellContextMenuItems({
    rowId: 'r1',
    columnId: 'col-1',
    rowIds: ['r1'],
    isActionColumn: true,
    showRowHistory: true,
    isManualOverride: true,
    onToggleManualOverride: onToggle,
    onOpenRowHistory: vi.fn(),
  });
  expect(unlocked.map((item) => item.name)).toContain('Unlock cell');
  unlocked.find((item) => item.name === 'Unlock cell')?.action();
  expect(onToggle).toHaveBeenCalledWith('r1', 'col-1', false);
});

test('hides Lock cell / Unlock cell when canEditCells is false', () => {
  const blocked = buildCellContextMenuItems({
    rowId: 'r1',
    columnId: 'col-1',
    rowIds: ['r1'],
    isActionColumn: true,
    canEditCells: false,
    showRowHistory: true,
    isManualOverride: false,
    onToggleManualOverride: vi.fn(),
    onOpenRowHistory: vi.fn(),
  });
  expect(blocked.map((item) => item.name)).not.toContain('Lock cell');
  expect(blocked.map((item) => item.name)).not.toContain('Unlock cell');
});
