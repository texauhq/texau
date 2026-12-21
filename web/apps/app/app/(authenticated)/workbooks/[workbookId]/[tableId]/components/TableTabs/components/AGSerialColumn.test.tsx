import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { RowNode, type GridApi, type IRowNode } from 'ag-grid-community';
import type { SelectionState } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/ProspectDetailTable/hooks/useTableRowOperations';
import type { TableRowData } from '@/services/types';
import {
  RowActionsCell,
  RowActionsHeader,
  RowNumberCell,
  RowNumberHeader,
  RowSelectCell,
  RowSelectHeader,
} from './AGSerialColumn';

const nav = vi.hoisted(() => ({
  push: vi.fn(),
  v3: true,
  billingOn: false,
  params: { workbookId: 'wb-1', tableId: 'tbl-1' } as Record<string, string | undefined>,
}));

vi.mock('@/providers/V3Provider', () => ({ useV3: () => nav.v3 }));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => nav.billingOn }));
vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: nav.push }),
  useParams: () => nav.params,
}));

afterEach(() => {
  cleanup();
  nav.push.mockClear();
  nav.v3 = true;
  nav.billingOn = false;
  nav.params = { workbookId: 'wb-1', tableId: 'tbl-1' };
});

function makeSelectionState(overrides?: Partial<SelectionState>): React.RefObject<SelectionState> {
  return {
    current: {
      selectAllActive: false,
      deselectedRowIds: new Set<string>(),
      manuallySelectedIds: new Set<string>(),
      totalRows: 2,
      onRowClick: vi.fn(),
      onToggleSelectAll: vi.fn(),
      ...overrides,
    },
  };
}

function renderActionsCell(overrides?: Record<string, unknown>) {
  const onRunRow = vi.fn();
  const onOpenRow = vi.fn();
  render(
    <RowActionsCell
      {...({
        data: { id: 'row-1' } as TableRowData,
        node: { data: { id: 'row-1' }, rowIndex: 0, isSelected: () => false },
        api: {
          forEachNodeAfterFilterAndSort: (cb: (n: { data?: { id?: string } }) => void) => {
            cb({ data: { id: 'row-1' } });
            cb({ data: { id: 'row-2' } });
          },
        },
        hasProcessorColumns: false,
        onRunRow,
        ...overrides,
      } as any)}
    />
  );
  return { onRunRow, onOpenRow };
}

describe('RowNumberHeader & RowNumberCell', () => {
  test('renders # in the header and 1-based row index in the cell', () => {
    render(
      <>
        <RowNumberHeader />
        <RowNumberCell {...({ node: { rowIndex: 0 } } as any)} />
        <RowNumberCell {...({ node: { rowIndex: 9 } } as any)} />
        <RowNumberCell {...({ node: { rowIndex: null } } as any)} />
      </>
    );

    expect(screen.getByText('#')).toBeTruthy();
    expect(screen.getByText('1')).toBeTruthy();
    expect(screen.getByText('10')).toBeTruthy();
  });

  test.each([9, 10, 999, 1000, 10_000, 100_000])('renders position %i once', (position) => {
    render(<RowNumberCell {...({ node: { rowIndex: position - 1 } } as any)} />);
    expect(screen.getAllByText(String(position))).toHaveLength(1);
  });

  test('updates the displayed position when a retained row moves', () => {
    const node = new RowNode<TableRowData>({ frameworkOverrides: {} } as ConstructorParameters<typeof RowNode>[0]);
    node.setRowIndex(999);
    render(<RowNumberCell {...({ node } as any)} />);
    expect(screen.getByText('1000')).toBeTruthy();
    act(() => node.setRowIndex(998));
    expect(screen.getByText('999')).toBeTruthy();
    expect(screen.queryByText('1000')).toBeNull();
  });
});

describe('RowSelectHeader & RowSelectCell', () => {
  test('manually selecting all loaded rows is mixed when there are more results', () => {
    const selectionStateRef = makeSelectionState({
      totalRows: 100_000,
      manuallySelectedIds: new Set(['row-1', 'row-2']),
    });
    const api = {
      forEachNodeAfterFilterAndSort: (cb: (node: { data: { id: string } }) => void) => {
        cb({ data: { id: 'row-1' } });
        cb({ data: { id: 'row-2' } });
      },
    };
    render(<RowSelectHeader {...({ api, selectionStateRef } as any)} />);
    expect(screen.getByRole('checkbox', { name: 'Select all rows' }).getAttribute('aria-checked')).toBe('mixed');
  });
  test('header checkbox reflects none / some / all states and toggles select all', () => {
    const selectionStateRef = makeSelectionState();
    const api = {
      forEachNodeAfterFilterAndSort: (cb: (n: { data?: { id: string } }) => void) => {
        cb({ data: { id: 'row-1' } });
        cb({ data: { id: 'row-2' } });
      },
    } as unknown as GridApi;

    const { rerender } = render(<RowSelectHeader {...({ api, selectionStateRef } as any)} />);
    expect(screen.getByRole('checkbox', { name: 'Select all rows' }).getAttribute('aria-checked')).toBe('false');

    selectionStateRef.current.manuallySelectedIds.add('row-1');
    rerender(<RowSelectHeader {...({ api, selectionStateRef } as any)} />);
    expect(screen.getByRole('checkbox', { name: 'Select all rows' }).getAttribute('aria-checked')).toBe('mixed');

    selectionStateRef.current.selectAllActive = true;
    rerender(<RowSelectHeader {...({ api, selectionStateRef } as any)} />);
    expect(screen.getByRole('checkbox', { name: 'Select all rows' }).getAttribute('aria-checked')).toBe('true');

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select all rows' }));
    expect(selectionStateRef.current.onToggleSelectAll).toHaveBeenCalledWith(api, true);
  });

  test('row checkbox reflects virtual SelectionState and triggers onRowClick', () => {
    const selectionStateRef = makeSelectionState({
      manuallySelectedIds: new Set(['row-1']),
    });
    const node = { rowIndex: 0, isSelected: () => false } as unknown as IRowNode;
    const api = {} as GridApi;

    render(
      <RowSelectCell
        {...({
          data: { id: 'row-1' } as TableRowData,
          node,
          api,
          selectionStateRef,
        } as any)}
      />
    );

    const checkbox = screen.getByRole('checkbox', { name: 'Select row 1' });
    expect(checkbox.getAttribute('aria-checked')).toBe('true');
    fireEvent.click(checkbox);
    expect(selectionStateRef.current.onRowClick).toHaveBeenCalledWith('row-1', node, api);
  });
});

describe('RowActionsCell', () => {
  test('the row History button opens the history dialog in place, never navigates', () => {
    const opened = vi.fn();
    window.addEventListener('texau:open-row-history', opened);
    renderActionsCell();
    fireEvent.click(screen.getByRole('button', { name: /Row history/ }));
    window.removeEventListener('texau:open-row-history', opened);
    expect(opened).toHaveBeenCalledTimes(1);
    expect(nav.push).not.toHaveBeenCalled();
  });

  test('there is no History button outside the V3 design, where the page does not exist', () => {
    nav.v3 = false;
    renderActionsCell();
    expect(screen.queryByRole('button', { name: /Row history/ })).toBeNull();
  });

  test('there is no History button when the workbook or table id is missing (hosted tutorial grid)', () => {
    nav.params = {};
    renderActionsCell();
    expect(screen.queryByRole('button', { name: /Row history/ })).toBeNull();
  });

  test('the History button names its row and accepts keyboard focus', () => {
    renderActionsCell();
    const button = screen.getByRole('button', { name: 'Row history for row 1' });
    expect(button.tabIndex).toBe(0);
  });

  test('renders separate Run row (Play) and Open row (non-Play PanelRightOpen) buttons in V3', () => {
    const onRunRow = vi.fn();
    const onOpenRow = vi.fn();
    renderActionsCell({ hasProcessorColumns: true, onRunRow, onOpenRow });

    const runButton = screen.getByRole('button', { name: 'Run row 1' });
    const openButton = screen.getByRole('button', { name: 'Open row 1' });

    const runSvg = runButton.querySelector('svg');
    const openSvg = openButton.querySelector('svg');
    expect(runSvg?.getAttribute('class')).toContain('lucide-play');
    expect(openSvg?.getAttribute('class')).toContain('lucide-panel-right-open');
    expect(openSvg?.getAttribute('class')).not.toContain('lucide-play');

    fireEvent.click(runButton);
    expect(onRunRow).toHaveBeenCalledWith('row-1');
    expect(onOpenRow).not.toHaveBeenCalled();

    fireEvent.click(openButton);
    expect(onOpenRow).toHaveBeenCalledWith('row-1', ['row-1', 'row-2']);
    expect(onRunRow).toHaveBeenCalledTimes(1);
  });

  test('hides Run row when hasProcessorColumns is false and hides Open row outside V3', () => {
    const onOpenRow = vi.fn();
    const { unmount } = render(
      <RowActionsCell
        {...({
          data: { id: 'row-1' } as TableRowData,
          node: { rowIndex: 0 },
          hasProcessorColumns: false,
          onRunRow: vi.fn(),
          onOpenRow,
        } as any)}
      />
    );
    expect(screen.queryByRole('button', { name: /Run row/i })).toBeNull();
    expect(screen.getByRole('button', { name: 'Open row 1' })).toBeTruthy();

    unmount();
    nav.v3 = false;
    renderActionsCell({ hasProcessorColumns: true, onOpenRow });
    expect(screen.getByRole('button', { name: 'Run row 1' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Open row 1' })).toBeNull();
  });

  test('disables Run row when mappings are broken or row is processing', () => {
    const onRunRow = vi.fn();
    const { rerender } = render(
      <RowActionsCell
        {...({
          data: { id: 'row-1' } as TableRowData,
          node: { rowIndex: 0 },
          hasProcessorColumns: true,
          hasBrokenMappings: true,
          onRunRow,
        } as any)}
      />
    );
    const brokenButton = screen.getByRole('button', { name: /Cannot run/i });
    expect((brokenButton as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(brokenButton);
    expect(onRunRow).not.toHaveBeenCalled();

    rerender(
      <RowActionsCell
        {...({
          data: { id: 'row-1', colA: { status: 'processing', value: null } } as TableRowData,
          node: { rowIndex: 0 },
          hasProcessorColumns: true,
          hasBrokenMappings: false,
          onRunRow,
        } as any)}
      />
    );
    const processingButton = screen.getByRole('button', { name: 'Row 1 is processing' });
    expect((processingButton as HTMLButtonElement).disabled).toBe(true);
  });
});

describe('RowActionsHeader', () => {
  test('renders bulk-run, cancel, and broken-mapping warning controls', () => {
    const onRunSelectedRows = vi.fn();
    const onCancelJobs = vi.fn();
    const liveRef = {
      current: {
        selectedRowCount: 3,
        isRunning: false,
        isPolling: false,
        creditCostEstimate: 2,
        onRunSelectedRows,
        onCancelJobs,
        brokenMappingColumnNames: [] as string[],
      },
    };

    const { rerender } = render(
      <RowActionsHeader {...({ liveRef, hasProcessorColumns: true } as any)} />
    );

    const runSelectedButton = screen.getByRole('button', { name: /Run 3 rows/i });
    fireEvent.click(runSelectedButton);
    expect(onRunSelectedRows).toHaveBeenCalledTimes(1);

    liveRef.current = {
      ...liveRef.current,
      selectedRowCount: 0,
      isPolling: true,
    };
    rerender(<RowActionsHeader {...({ liveRef, hasProcessorColumns: true } as any)} />);
    const stopButton = screen.getByRole('button');
    fireEvent.click(stopButton);
    expect(onCancelJobs).toHaveBeenCalledTimes(1);

    liveRef.current = {
      ...liveRef.current,
      isPolling: false,
      brokenMappingColumnNames: ['Email'],
    };
    rerender(<RowActionsHeader {...({ liveRef, hasProcessorColumns: true } as any)} />);
    expect(screen.getByRole('button', { name: 'Broken input mapping' })).toBeTruthy();
  });
});
