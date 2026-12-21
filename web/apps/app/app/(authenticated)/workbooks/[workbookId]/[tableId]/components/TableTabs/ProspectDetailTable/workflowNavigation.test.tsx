import { act, cleanup, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { AllCommunityModule, createGrid } from 'ag-grid-community';
import { useEffect, useState } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import type { TableColumn, TableRowData } from '@/services/types';
import { prepareWorkflowColumn, useWorkflowNavigation } from './workflowNavigation';

vi.mock('@/env', () => ({
  env: { NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1' },
}));

afterEach(cleanup);

const visible = { id: 'visible', name: 'Email', columnType: 'static' } as TableColumn;
const hidden = { ...visible, id: 'hidden', isVisible: false };
const child = { ...visible, id: 'child', columnType: 'out', parentColumnId: 'visible' } as TableColumn;
const webhook = { ...visible, id: 'webhook', columnType: 'datasource', webhookConfigId: 'webhook-config' } as TableColumn;
const ai = { ...visible, id: 'ai', columnType: 'processor', processorConfig: { prompt_id: 'prompt' } } as TableColumn;
const columns = [visible, hidden, child, webhook, ai];

function setup(canEditCells = true, canEditWebhook = false, prepareGridColumn = vi.fn((_id: string) => true), initialColumns: TableColumn[] = columns) {
  const scrollColumnIntoView = vi.fn();
  const openSettings = vi.fn();
  const notifyHiddenColumn = vi.fn();
  const notifyUnavailableColumn = vi.fn();
  const result = renderHook(({ tableId, columns: currentColumns }) =>
    useWorkflowNavigation({
      enabled: true, tableId, columns: currentColumns, canEditCells, canEditWebhook,
      scrollColumnIntoView, openSettings, notifyHiddenColumn, prepareGridColumn, notifyUnavailableColumn,
    }),
    { initialProps: { tableId: 'table', columns: initialColumns } }
  );
  return { ...result, scrollColumnIntoView, openSettings, notifyHiddenColumn, prepareGridColumn, notifyUnavailableColumn };
}

test('keeps the table open after adding actions until the user opens Workflow', () => {
  const step = ai;
  const { result, rerender } = setup(true, false, undefined, [visible]);
  expect(result.current.active).toBe(false);
  rerender({ tableId: 'table', columns: [visible, step] });
  expect(result.current.active).toBe(false);
  act(() => result.current.openWorkflow());
  expect(result.current.active).toBe(true);
  act(() => result.current.closeWorkflow(false));
  rerender({ tableId: 'table', columns: [visible, step, { ...step, id: 'later' }] });
  expect(result.current.active).toBe(false);
});

// The webhook panel shows the new URL right after Create webhook; switching views would hide it.
test('a new incoming webhook does not open Workflow over its panel', () => {
  const { result, rerender } = setup(true, false, undefined, [visible]);
  rerender({ tableId: 'table', columns: [visible, webhook] });
  expect(result.current.active).toBe(false);
  rerender({ tableId: 'table', columns: [visible, webhook, ai] });
  expect(result.current.active).toBe(false);
});

test('existing integrations and plain inputs do not open Workflow automatically', () => {
  const { result, rerender } = setup();
  expect(result.current.active).toBe(false);
  rerender({ tableId: 'new-table', columns: [visible] });
  rerender({ tableId: 'new-table', columns: [visible, { ...visible, id: 'plain' }] });
  expect(result.current.active).toBe(false);
});

test('viewers can trace the live schema while all settings actions stay disabled', () => {
  const { result, openSettings } = setup(false, true);
  expect(result.current.mapProps).toBeNull();

  act(() => result.current.openWorkflow(visible.id));
  const viewerProps = result.current.mapProps!;
  expect(viewerProps.initialColumnId).toBe(visible.id);
  expect(viewerProps.columns).toBe(columns);
  expect(viewerProps.canOpenSettings?.(visible.id)).toBe(false);
  expect(viewerProps.canOpenSettings?.(webhook.id)).toBe(false);
  act(() => viewerProps.onOpenSettings?.(visible.id));
  expect(openSettings).not.toHaveBeenCalled();
});

test('hidden targets stay in the schema and never change column visibility', () => {
  const { result, scrollColumnIntoView, notifyHiddenColumn } = setup();
  act(() => result.current.openWorkflow(hidden.id));
  const hiddenProps = result.current.mapProps!;
  expect(hiddenProps.isColumnVisible(hidden.id)).toBe(false);
  expect(hiddenProps.canOpenSettings?.(hidden.id)).toBe(true);
  act(() => hiddenProps.onShowColumn(hidden.id));
  expect(result.current.mapProps?.open).toBe(true);
  expect(notifyHiddenColumn).toHaveBeenCalledOnce();
  expect(scrollColumnIntoView).not.toHaveBeenCalled();
});

test('normal reopen clears the trace request and shows the exact visible column', () => {
  const { result, openSettings, scrollColumnIntoView } = setup();
  act(() => result.current.openWorkflow(visible.id));
  act(() => result.current.mapProps!.onClose());
  expect(result.current.mapProps?.open).toBe(false);
  act(() => result.current.openWorkflow());
  expect(result.current.mapProps?.initialColumnId).toBeUndefined();
  expect(openSettings).not.toHaveBeenCalled();
  act(() => result.current.mapProps!.onShowColumn(visible.id));
  expect(scrollColumnIntoView).toHaveBeenCalledWith(visible.id);
});

test('settings use the exact column, suppress unsupported output children, and gate webhooks', () => {
  const member = setup();
  act(() => member.result.current.openWorkflow());
  expect(member.result.current.mapProps?.canOpenSettings?.(child.id)).toBe(false);
  expect(member.result.current.mapProps?.canOpenSettings?.(webhook.id)).toBe(false);
  expect(member.result.current.mapProps?.canOpenSettings?.('removed')).toBe(false);
  act(() => member.result.current.mapProps?.onOpenSettings?.(ai.id));
  expect(member.openSettings).toHaveBeenCalledWith(ai.id, 'editColumn');

  const admin = setup(true, true);
  act(() => admin.result.current.openWorkflow());
  act(() => admin.result.current.mapProps?.onOpenSettings?.(webhook.id));
  expect(admin.openSettings).toHaveBeenCalledWith(webhook.id, 'editWebhook');
});

test('the grid and its draft stay mounted under the map and its opener regains focus', () => {
  const discardDraft = vi.fn();
  const openSettings = vi.fn();

  function Draft() {
    const [value, setValue] = useState('');
    useEffect(() => () => { discardDraft(); }, []);
    return <input aria-label="Draft name" value={value} onChange={event => setValue(event.target.value)} />;
  }
  function Workbook() {
    const workflow = useWorkflowNavigation({
      enabled: true, tableId: 'table', columns, canEditCells: true, canEditWebhook: false,
      scrollColumnIntoView: vi.fn(), openSettings, notifyHiddenColumn: vi.fn(),
      prepareGridColumn: () => true, notifyUnavailableColumn: vi.fn(),
    });
    return <>
      <div {...workflow.gridProps}>
        <button data-workflow-opener="" onClick={() => workflow.openWorkflow()}>Workflow</button>
        <Draft />
      </div>
      {workflow.active && <button onClick={workflow.mapProps?.onClose}>Back to table</button>}
    </>;
  }
  render(<Workbook />);
  const draft = screen.getByRole<HTMLInputElement>('textbox', { name: 'Draft name' });
  const opener = screen.getByRole('button', { name: 'Workflow' });
  fireEvent.change(draft, { target: { value: 'Unsaved name' } });
  fireEvent.click(opener);
  expect(draft.closest('[inert]')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Back to table' }));
  expect(draft.closest('[inert]')).toBeNull();
  expect(screen.getByRole('textbox', { name: 'Draft name' })).toBe(draft);
  expect(draft.value).toBe('Unsaved name');
  expect(document.activeElement).toBe(opener);
  expect(discardDraft).not.toHaveBeenCalled();
  expect(openSettings).not.toHaveBeenCalled();
});

test('Show in table reveals an exact waterfall provider through nested groups', () => {
  const host = document.createElement('div');
  document.body.append(host);
  const api = createGrid<TableRowData>(host, {
    columnDefs: [
      {
        groupId: 'waterfall',
        children: [
          { colId: 'output' },
          {
            groupId: 'providers',
            columnGroupShow: 'open',
            children: [
              { colId: 'summary' },
              { colId: child.id, columnGroupShow: 'open' },
            ],
          },
        ],
      },
      {
        groupId: 'other-waterfall',
        children: [
          { colId: 'other-output' },
          { colId: 'other-provider', columnGroupShow: 'open' },
        ],
      },
    ],
    rowData: [],
  }, { modules: [AllCommunityModule] });
  try {
    expect(api.getAllDisplayedColumns().map(column => column.getColId())).toEqual(['output', 'other-output']);
    const { result, scrollColumnIntoView } = setup(true, false, vi.fn((id: string) => prepareWorkflowColumn(api, id)));
    act(() => result.current.openWorkflow());
    act(() => result.current.mapProps!.onShowColumn(child.id));
    expect(api.getAllDisplayedColumns().map(column => column.getColId())).toEqual(['output', 'summary', child.id, 'other-output']);
    expect(api.getColumnGroup('waterfall')?.isExpanded()).toBe(true);
    expect(api.getColumnGroup('providers')?.isExpanded()).toBe(true);
    expect(api.getColumnGroup('other-waterfall')?.isExpanded()).toBe(false);
    expect(result.current.mapProps?.open).toBe(false);
    expect(scrollColumnIntoView).toHaveBeenCalledWith(child.id);
  } finally {
    api.destroy();
    host.remove();
  }
});

test('Show in table explains when the grid cannot display a column and keeps the map open', () => {
  const { result, scrollColumnIntoView, notifyUnavailableColumn } = setup(true, false, vi.fn(() => false));
  act(() => result.current.openWorkflow());
  act(() => result.current.mapProps!.onShowColumn(visible.id));
  expect(result.current.mapProps?.open).toBe(true);
  expect(notifyUnavailableColumn).toHaveBeenCalledOnce();
  expect(scrollColumnIntoView).not.toHaveBeenCalled();
});

test('direct Workflow pointer activation leaves a real AG Grid cell editor active', () => {
  const notifyInlineEdit = vi.fn();
  const save = vi.fn();
  const host = document.createElement('div');
  host.style.width = '600px';
  host.style.height = '300px';
  const api = createGrid(host, {
    columnDefs: [{ field: 'name', editable: true, cellDataType: 'text' }],
    rowData: [{ name: 'Saved' }],
    stopEditingWhenCellsLoseFocus: true,
    onCellValueChanged: save,
  }, { modules: [AllCommunityModule] });
  function Workbook() {
    const workflow = useWorkflowNavigation({
      enabled: true, tableId: 'table', columns, canEditCells: true, canEditWebhook: false,
      scrollColumnIntoView: vi.fn(), openSettings: vi.fn(), notifyHiddenColumn: vi.fn(),
      prepareGridColumn: () => true, notifyUnavailableColumn: vi.fn(),
      hasEditingGridCell: () => api.getEditingCells().length > 0, notifyInlineEdit,
    });
    return <div {...workflow.gridProps}>
      <button onPointerDown={workflow.preserveInlineEdit} onClick={() => workflow.openWorkflow()}>Workflow</button>
      <div ref={element => { element?.appendChild(host); }} />
      {workflow.active && <div>Map is open</div>}
    </div>;
  }
  try {
    render(<Workbook />);
    api.startEditingCell({ rowIndex: 0, colKey: 'name' });
    const editor = host.querySelector<HTMLInputElement>('.ag-cell-inline-editing input')!;
    expect(editor).toBeTruthy();
    editor.focus();
    fireEvent.input(editor, { target: { value: 'Unfinished' } });
    const opener = screen.getByRole('button', { name: 'Workflow' });
    // The test DOM does not perform native pointer focus. Apply it only when the event permits it.
    const pointerDown = new MouseEvent('pointerdown', { bubbles: true, button: 0, cancelable: true });
    if (fireEvent(opener, pointerDown)) opener.focus();
    fireEvent.click(opener);
    expect(pointerDown.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(editor);
    expect(editor.value).toBe('Unfinished');
    expect(api.getEditingCells()).toHaveLength(1);
    expect(api.getDisplayedRowAtIndex(0)?.data?.name).toBe('Saved');
    expect(save).not.toHaveBeenCalled();
    expect(notifyInlineEdit).toHaveBeenCalledOnce();
    expect(screen.queryByText('Map is open')).toBeNull();

    api.stopEditing(true);
    fireEvent.click(opener);
    expect(screen.getByText('Map is open')).toBeTruthy();
    expect(save).not.toHaveBeenCalled();
  } finally {
    api.destroy();
  }
});
