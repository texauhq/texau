import { act, cleanup, fireEvent, render, renderHook, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { WorkbookTablesStrip } from './WorkbookTablesStrip';
import { useWorkbookTargetTable } from '../../MenuModalBody/shared/useWorkbookTargetTable';
import type { WorkspaceTableItem } from '@/services/types';

const getWorkbook = vi.fn();
vi.mock('@/services/workbooksApi', () => ({ useWorkbooksApi: () => ({ getWorkbook, isAuthReady: true }) }));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => <div role="menu">{children}</div>,
  DropdownMenuItem: ({
    children,
    onSelect,
    disabled,
  }: { children?: ReactNode; onSelect?: () => void; disabled?: boolean }) => (
    <button
      type="button"
      role="menuitem"
      disabled={disabled}
      onClick={() => onSelect?.()}
    >
      {children}
    </button>
  ),
  DropdownMenuSeparator: () => <hr />,
}));

// Radix tooltip content mounts a popper. In this vitest app that popper pulls a
// second React and crashes, so the DS tooltip is rendered inline and opens on
// focus or hover — the same workaround as BlockedTip.test.tsx.
vi.mock('@repo/design-system/components/ui/tooltip', async () => {
  const React = await import('react');

  function Tooltip({ children }: { children: React.ReactNode }) {
    const [open, setOpen] = React.useState(false);
    return (
      <div onFocus={() => setOpen(true)} onMouseOver={() => setOpen(true)}>
        {React.Children.map(children, (child) =>
          React.isValidElement(child)
            ? React.cloneElement(child as React.ReactElement<{ open?: boolean }>, { open })
            : child
        )}
      </div>
    );
  }

  function TooltipTrigger({ children }: { children: React.ReactNode }) {
    return <>{children}</>;
  }

  function TooltipContent({ children, open }: { children: React.ReactNode; open?: boolean }) {
    if (!open) return null;
    return <div role="tooltip">{children}</div>;
  }

  return { Tooltip, TooltipTrigger, TooltipContent };
});

afterEach(cleanup);

// The strip observes its scroller. jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver;

test('the strip is h-10, each tab has a border-r separator, and focusing the add button shows Add table', async () => {
  render(
    <WorkbookTablesStrip
      tables={[
        { id: 'people', name: 'People', isActive: true },
        { id: 'companies', name: 'Companies' },
      ]}
      onAddTable={() => {}}
      onSelectTable={() => {}}
    />
  );

  const strip = screen.getByRole('tablist').parentElement as HTMLElement;
  expect(strip.className).toContain('h-10');

  const tabs = screen.getAllByRole('tab');
  expect(tabs).toHaveLength(2);
  for (const tab of tabs) {
    expect(tab.firstElementChild?.classList.contains('border-r')).toBe(true);
  }

  const add = screen.getByRole('button', { name: 'Add table' });
  fireEvent.focus(add);
  fireEvent.mouseOver(add);
  expect((await screen.findByRole('tooltip')).textContent).toContain('Add table');
});

test('table tab dropdown renders Rename, Duplicate, Move to workbook, Export as template, and Delete table', () => {
  const onRenameTable = vi.fn();
  const onDuplicateTable = vi.fn();
  const onMoveTable = vi.fn();
  const onExportTemplate = vi.fn();
  const onDeleteTable = vi.fn();

  render(
    <WorkbookTablesStrip
      tables={[{ id: 'people', name: 'People', isActive: true }]}
      onSelectTable={() => {}}
      onRenameTable={onRenameTable}
      onDuplicateTable={onDuplicateTable}
      onMoveTable={onMoveTable}
      onExportTemplate={onExportTemplate}
      onDeleteTable={onDeleteTable}
    />
  );

  fireEvent.click(screen.getByRole('menuitem', { name: /Rename/i }));
  fireEvent.click(screen.getByRole('menuitem', { name: /Duplicate/i }));
  fireEvent.click(screen.getByRole('menuitem', { name: /Move to workbook/i }));
  fireEvent.click(screen.getByRole('menuitem', { name: /Export as template/i }));
  fireEvent.click(screen.getByRole('menuitem', { name: /Delete table/i }));

  expect(onRenameTable).toHaveBeenCalledWith('people');
  expect(onDuplicateTable).toHaveBeenCalledWith('people');
  expect(onMoveTable).toHaveBeenCalledWith('people');
  expect(onExportTemplate).toHaveBeenCalledWith('people');
  expect(onDeleteTable).toHaveBeenCalledWith('people');
});

test('[QA09] target table survives a delayed list, repeated creation and confirmation by ID', async () => {
  const target = { id: 'target', name: 'Table 3', workbookId: 'book' } as WorkspaceTableItem;
  const renamed = { ...target, name: 'List Channels' };
  let release!: () => void;
  getWorkbook.mockImplementation((workbookId: string) => workbookId === 'book' && !release
    ? new Promise(resolve => { release = () => resolve({ tables: [] }); })
    : Promise.resolve({ tables: workbookId === 'book' ? [renamed] : [] }));

  const own = renderHook(() => useWorkbookTargetTable({ workbookId: 'book', currentTableId: 'source' }));
  const other = renderHook(() => useWorkbookTargetTable({ workbookId: 'other', currentTableId: 'source' }));

  await act(async () => {
    for (let i = 0; i < 2; i++) {
      window.dispatchEvent(new CustomEvent('texau:table-created', { detail: { workbookId: 'book', table: target } }));
    }
    own.result.current.setSelectedTargetTableId(target.id);
    release();
  });

  expect(own.result.current.workbookTables.filter(t => t.id === target.id)).toHaveLength(1);
  expect(other.result.current.workbookTables).toEqual([]);
  expect(own.result.current.selectedTargetTableId).toBe(target.id);

  await act(() => own.result.current.refresh());
  expect(own.result.current.workbookTables).toEqual([renamed]);
  await act(async () => {
    window.dispatchEvent(new CustomEvent('texau:table-created', { detail: { workbookId: 'book', table: target } }));
  });
  expect(own.result.current.workbookTables).toEqual([renamed]);
});
