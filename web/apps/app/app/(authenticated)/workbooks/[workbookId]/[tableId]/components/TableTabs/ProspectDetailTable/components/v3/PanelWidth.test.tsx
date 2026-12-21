import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, onTestFinished, test, vi } from 'vitest';
import { ResponsiveSidePanel } from '@repo/design-system/components/ui/responsive-side-panel';
import { EnrichmentPanel } from './EnrichmentPanel';
import { RowDetail } from './RowDetail';
import { ToolbarMore } from './ToolbarMore';
import { Select, SelectContent, SelectItem, SelectTrigger } from '@repo/design-system/components/ui/select';
import { useState } from 'react';

vi.mock('@/hooks/useMoney', () => ({
  useMoney: () => ({
    pricing: {
      model: 'legacy',
      plan: 'unknown',
      limits: {
        workbooks: null,
        rowsPerWorkbook: null,
        actionsPerMonth: null,
        columns: null,
      },
      carryOverDays: 0,
    },
    left: null,
    moneyLine: null,
    costLines: () => ['No charge for this run.'],
    spendCheck: () => ({ ok: true }),
  }),
}));

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: 'member', can: () => true, deny: () => undefined }),
}));

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({ user: null }),
}));

vi.mock('@/hooks/useActiveWorkspace', () => ({
  useActiveWorkspace: () => null,
}));

vi.mock('@/store/api/runApi', () => ({
  useRunEstimateMutation: () => [vi.fn()],
  useRunTableMutation: () => [vi.fn()],
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({
    getWorkspaceTable: () => Promise.resolve({ data: { columns: [] } }),
    getTableRows: () =>
      Promise.resolve({
        data: [],
        pagination: { total: 0, page: 1, limit: 1, totalPages: 0 },
      }),
    updateCellValue: () => Promise.resolve({}),
  }),
}));

vi.mock('next/image', () => ({
  default: () => null,
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test('only one row or enrichment panel owns the slot', () => {
  render(
    <EnrichmentPanel
      tableId="tb_1"
      columnId="col_loading"
      columns={[]}
      rows={[]}
      rowCount={0}
      onSaved={() => undefined}
      onClose={() => undefined}
      onDelete={() => undefined}
    />
  );
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2']} />);
  expect(document.querySelectorAll('[data-panel="open"]').length).toBe(1);
});

test('moving an editor keeps the focused draft and only user blur saves it', () => {
  const tableFrame = document.createElement('div');
  let width = 1280;
  Object.defineProperty(tableFrame, 'clientWidth', { get: () => width });
  let measure = () => undefined;
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: () => undefined) { measure = callback; }
    observe() {}
    disconnect() {}
  });
  const onBlur = vi.fn();
  const captureFocusReturn = () => () => undefined;
  render(
    <ResponsiveSidePanel frame={tableFrame} title="Editor" onClose={() => undefined} captureFocusReturn={captureFocusReturn}>
      <input aria-label="Draft value" onBlur={onBlur} />
    </ResponsiveSidePanel>
  );
  const field = within(screen.getByRole('region', { name: 'Editor' }))
    .getByRole<HTMLInputElement>('textbox', { name: 'Draft value' });
  field.focus();
  fireEvent.change(field, { target: { value: 'Pending' } });

  act(() => {
    width = 375;
    measure();
    fireEvent.blur(field);
  });
  const sheet = screen.getByRole('dialog', { name: 'Editor' });
  expect(within(sheet).getByRole('textbox', { name: 'Draft value' })).toBe(field);
  expect(field.value).toBe('Pending');
  expect(document.activeElement).toBe(field);
  expect(onBlur).not.toHaveBeenCalled();

  act(() => {
    width = 1280;
    measure();
    fireEvent.blur(field);
  });
  expect(within(screen.getByRole('region', { name: 'Editor' }))
    .getByRole('textbox', { name: 'Draft value' })).toBe(field);
  expect(field.value).toBe('Pending');
  expect(onBlur).not.toHaveBeenCalled();
  fireEvent.blur(field);
  expect(onBlur).toHaveBeenCalledTimes(1);
});

test('Workflow can suspend a mobile editor without losing its draft or trapping focus', () => {
  const close = vi.fn();
  const capture = () => () => undefined;
  const panel = (suspended: boolean) => (
    <ResponsiveSidePanel frame={null} title="Editor" onClose={close} captureFocusReturn={capture} suspended={suspended}>
      <input aria-label="Draft value" />
    </ResponsiveSidePanel>
  );

  const { rerender } = render(panel(false));
  const draft = screen.getByRole<HTMLInputElement>('textbox', { name: 'Draft value' });
  fireEvent.change(draft, { target: { value: 'Pending' } });
  rerender(panel(true));
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(draft.isConnected).toBe(true);
  rerender(panel(false));
  expect(screen.getByRole('textbox', { name: 'Draft value' })).toBe(draft);
  expect(draft.value).toBe('Pending');
  expect(close).not.toHaveBeenCalled();
});

test('tab wraps in both directions inside the sheet', () => {
  render(
    <ResponsiveSidePanel frame={null} title="Editor" onClose={() => undefined} captureFocusReturn={() => () => undefined}>
      <button>First</button>
      <button>Last</button>
    </ResponsiveSidePanel>
  );
  const first = screen.getByRole('button', { name: 'First' });
  const last = screen.getByRole('button', { name: 'Last' });
  last.focus();
  fireEvent.keyDown(last, { key: 'Tab' });
  expect(document.activeElement).toBe(first);
  fireEvent.keyDown(first, { key: 'Tab', shiftKey: true });
  expect(document.activeElement).toBe(last);
});

test('nested Select and sheet Escape leave the More trigger exposed and focused', async () => {
  Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { configurable: true, value: vi.fn() });
  onTestFinished(() => { Reflect.deleteProperty(HTMLElement.prototype, 'scrollIntoView'); });
  function Fixture() {
    const [open, setOpen] = useState(false);
    return (
      <>
        <ToolbarMore selectedRowCount={0} onFilter={() => setOpen(true)} />
        {open && (
          <ResponsiveSidePanel
            frame={null}
            title="Filters"
            onClose={() => setOpen(false)}
            captureFocusReturn={() => () => {
              document.querySelector<HTMLElement>('[aria-label="More table tools"]')?.focus();
            }}
          >
            <Select defaultValue="is">
              <SelectTrigger aria-label="Operator">Is</SelectTrigger>
              <SelectContent><SelectItem value="is">Is</SelectItem></SelectContent>
            </Select>
          </ResponsiveSidePanel>
        )}
      </>
    );
  }
  render(<Fixture />);
  const more = screen.getByRole('button', { name: 'More table tools' });
  more.focus();
  fireEvent.keyDown(more, { key: 'Enter' });
  expect(screen.getByRole('menu')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'More table tools' })).toBe(more);
  fireEvent.click(screen.getByRole('menuitem', { name: 'Filter' }));
  const sheet = await screen.findByRole('dialog', { name: 'Filters' });
  const select = within(sheet).getByRole('combobox', { name: 'Operator' });
  fireEvent.keyDown(select, { key: 'ArrowDown' });
  expect(await screen.findByRole('listbox')).toBeTruthy();
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(screen.queryByRole('listbox')).toBeNull();
  expect(screen.getByRole('dialog', { name: 'Filters' })).toBe(sheet);
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(screen.queryByRole('dialog')).toBeNull();
  await vi.waitFor(() => {
    expect(screen.getByRole('button', { name: 'More table tools' })).toBe(more);
    expect(document.activeElement).toBe(more);
  });
});
