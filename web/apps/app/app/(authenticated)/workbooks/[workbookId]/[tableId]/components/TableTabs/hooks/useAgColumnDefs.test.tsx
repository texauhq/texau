import { renderHook } from '@testing-library/react';
import type { ColDef, ColGroupDef } from 'ag-grid-community';
import { describe, expect, test, vi } from 'vitest';
import type { TableColumn, TableRowData } from '@/services/types';
import {
  RowActionsCell,
  RowActionsHeader,
  RowNumberCell,
  RowNumberHeader,
  RowSelectCell,
  RowSelectHeader,
} from '../components/AGSerialColumn';
import { hasBrokenInputMapping, useAgColumnDefs, type UseAgColumnDefsOptions } from './useAgColumnDefs';

const caps = vi.hoisted(() => ({ richApiRequired: true }));
vi.mock('@/env', () => ({
  env: { NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1' },
}));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => false,
  useCapabilities: () => caps,
}));
vi.mock('@/store/hooks/useBilling', () => ({ useBillingSubscription: () => ({ subscription: null }) }));

const baseColumn: TableColumn = {
  id: 'col-1',
  name: 'Company',
  displayName: 'Company',
  type: 'text',
  columnType: 'static',
  dataType: 'text',
  columnOrder: 1,
} as TableColumn;

function buildDefs(columns: TableColumn[], options: Partial<UseAgColumnDefsOptions> = {}) {
  const { result } = renderHook(() =>
    useAgColumnDefs(columns, {
      hasProcessorColumns: true,
      onTypeChange: vi.fn(),
      onPanelOpen: vi.fn(),
      onAddColumn: vi.fn(),
      onRunRow: vi.fn(),
      onOpenRow: vi.fn(),
      onRunCell: vi.fn(),
      onRenameColumn: vi.fn(),
      onRunColumn: vi.fn(),
      onOpenJsonModal: vi.fn(),
      ...options,
    })
  );
  return result.current.columnDefs;
}

describe('useAgColumnDefs left-hand gutter columns', () => {
  test('produces 3 separate pinned-left columns (rowNumber, rowSelect, rowActions) before data columns', () => {
    const defs = buildDefs([baseColumn]);

    expect(defs.length).toBe(5); // 3 gutter + 1 data + 1 actions (+)
    const [rowNumber, rowSelect, rowActions, dataCol] = defs as ColDef<TableRowData>[];

    expect(rowNumber).toMatchObject({
      field: 'rowNumber',
      headerName: '#',
      width: 40,
      minWidth: 40,
      maxWidth: 40,
      pinned: 'left',
      lockPinned: true,
      lockPosition: true,
      headerComponent: RowNumberHeader,
      cellRenderer: RowNumberCell,
    });

    expect(rowSelect).toMatchObject({
      field: 'rowSelect',
      headerName: '',
      width: 36,
      minWidth: 36,
      maxWidth: 36,
      pinned: 'left',
      lockPinned: true,
      lockPosition: true,
      headerComponent: RowSelectHeader,
      cellRenderer: RowSelectCell,
    });

    expect(rowActions).toMatchObject({
      field: 'rowActions',
      headerName: '',
      width: 84,
      minWidth: 84,
      maxWidth: 84,
      pinned: 'left',
      lockPinned: true,
      lockPosition: true,
      headerComponent: RowActionsHeader,
      cellRenderer: RowActionsCell,
    });

    expect(dataCol).toMatchObject({ field: 'col-1', initialPinned: 'left' });
    expect(dataCol.lockPinned).toBeFalsy();
  });

  test('groups the 3 gutter columns under a blank header group when waterfall groups exist', () => {
    const waterfallCol: TableColumn = {
      ...baseColumn,
      id: 'col-wf',
      waterfallGroup: { id: 'wf-1', name: 'Email Waterfall' },
    } as TableColumn;

    const defs = buildDefs([waterfallCol]);
    const gutterGroup = defs[0] as ColGroupDef<TableRowData>;

    expect(gutterGroup.headerClass).toContain('texau-empty-col-group');
    expect((gutterGroup.children as ColDef<TableRowData>[]).map((c) => c.field)).toEqual([
      'rowNumber',
      'rowSelect',
      'rowActions',
    ]);
    expect(gutterGroup.children.every(c => 'pinned' in c && c.pinned === 'left' && c.lockPinned)).toBe(true);
    const dataGroup = defs[1] as ColGroupDef<TableRowData>;
    expect(dataGroup).toMatchObject({ marryChildren: true, children: [{ field: 'col-wf' }] });
    expect(dataGroup.children[0]).not.toHaveProperty('initialPinned');
  });

  test('reserves more space for six-digit row numbers without making the gutter resizable', () => {
    const [number] = buildDefs([baseColumn], { rowCount: 100_000 }) as ColDef<TableRowData>[];
    expect(number).toMatchObject({ width: 56, minWidth: 56, maxWidth: 56, resizable: false });
  });
});
const present = '01a26e2f-bde2-7dde-bc02-5ad47fc3b012';
const missing = '01a26e2f-0000-7000-8000-000000000000';
const col = (input_mapping: Record<string, string>) =>
  ({ id: 'c', processorConfig: { input_mapping } }) as unknown as TableColumn;

describe('hasBrokenInputMapping', () => {
  test('a literal value (a cloned Sheets range) is not a broken column reference', () => {
    expect(hasBrokenInputMapping(col({ range: 'Sheet1!A:D', value_input_option: 'USER_ENTERED' }), new Set([present]))).toBe(false);
  });
  test('a mapped column id that exists is fine', () => {
    expect(hasBrokenInputMapping(col({ values: present }), new Set([present]))).toBe(false);
    expect(hasBrokenInputMapping(col({ values: `{{${present}}}` }), new Set([present]))).toBe(false);
  });
  test('a mapped column id that was deleted is broken', () => {
    expect(hasBrokenInputMapping(col({ values: missing }), new Set([present]))).toBe(true);
    expect(hasBrokenInputMapping(col({ values: `{{ ${missing} }}` }), new Set([present]))).toBe(true);
  });
});

test('passes the one-to-many output table to processor cells', () => {
  const column = {
    ...baseColumn,
    columnType: 'processor',
    processorConfig: { output_mapping: { email: { tableInstanceId: 'child', columnId: 'email' } } },
  } as TableColumn;
  expect(buildDefs([column])[3]).toMatchObject({ cellRendererParams: { outputTableId: 'child' } });
  expect(buildDefs([baseColumn])[3]).toMatchObject({ cellRendererParams: { outputTableId: undefined } });
});

test('tells a hosted cell which TexAu service fills it', () => {
  const column = { ...baseColumn, columnType: 'processor', processorConfig: { prompt_id: 'p1' } } as TableColumn;
  expect(buildDefs([column])[3]).toMatchObject({ cellRendererParams: { service: undefined } });
  caps.richApiRequired = false;
  expect(buildDefs([column])[3]).toMatchObject({ cellRendererParams: { service: 'ai' } });
  caps.richApiRequired = true;
});

test('[QA05] accepts unrestricted decimal edits in number columns', () => {
  const defs = buildDefs([{ ...baseColumn, dataType: 'number' }]) as ColDef<TableRowData>[];
  expect(defs[3]).toMatchObject({ cellEditor: 'agNumberCellEditor' });
  expect(defs[3].cellEditorParams).not.toHaveProperty('precision');
  expect(defs[3].cellEditorParams).not.toHaveProperty('step');
  const parser = defs[3].valueParser;
  if (typeof parser !== 'function') throw new Error('Number column needs a value parser');
  const parse = (newValue: unknown) => parser({ newValue, oldValue: 37 } as never);
  expect(parse('37.125')).toBe(37.125);
  expect(parse('-0.5')).toBe(-0.5);
  expect(parse('0')).toBe(0);
  expect(parse('')).toBeNull();
  expect(parse(undefined)).toBe(37);
  expect(parse('invalid')).toBe(37);
  expect(parse('9007199254740993')).toBe(37);
  const getter = defs[3].valueGetter;
  if (typeof getter !== 'function') throw new Error('Number column needs a value getter');
  expect(getter({ data: { id: 'row', [baseColumn.id]: { value: null } } } as never)).toBeNull();
});

test('Trace in workflow forwards the exact column ID without dispatching a grid action', () => {
  const onTraceInWorkflow = vi.fn();
  const onPanelOpen = vi.fn();
  const onTypeChange = vi.fn();
  const defs = buildDefs([baseColumn], { onTraceInWorkflow, onPanelOpen, onTypeChange, canEditCells: false });
  const { fieldTypes, onModalOpen } = (defs[3] as ColDef<TableRowData>).headerComponentParams;
  const trace = fieldTypes.find((item: { label: string }) => item.label === 'Trace in workflow');
  expect(trace).toBeDefined();
  onModalOpen(trace.modalType);
  expect(onTraceInWorkflow).toHaveBeenCalledWith(baseColumn.id);
  expect(onPanelOpen).not.toHaveBeenCalled();
  expect(onTypeChange).not.toHaveBeenCalled();
});

test('keeps new column definitions stable when mutation callbacks change after the column loads', () => {
  const columns = [baseColumn];
  const callbacks = {
    hasProcessorColumns: false,
    onTypeChange: vi.fn(),
    onPanelOpen: vi.fn(),
    onAddColumn: vi.fn(),
    onRunRow: vi.fn(),
    onRunCell: vi.fn(),
    onRenameColumn: vi.fn(),
  };
  const { result, rerender } = renderHook((options) => useAgColumnDefs(columns, options), { initialProps: callbacks });
  const first = result.current.columnDefs;
  const nextRename = vi.fn();
  rerender({ ...callbacks, onTypeChange: vi.fn(), onPanelOpen: vi.fn(), onAddColumn: vi.fn(), onRenameColumn: nextRename });
  expect(result.current.columnDefs).toBe(first);
  const column = result.current.columnDefs.find((def) => 'field' in def && def.field === baseColumn.id) as ColDef<TableRowData>;
  column.headerComponentParams.onRename(baseColumn.id, 'Updated');
  expect(nextRename).toHaveBeenCalledWith(baseColumn.id, 'Updated');
});
