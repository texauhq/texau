import { denyMessage } from '@/constants/roles';
import { FilterBuilder, operatorsFor } from '@/components/FilterBuilder';
import type { TableColumn } from '@/services/types';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { ToolbarMore } from './ToolbarMore';

const toast = vi.hoisted(() => vi.fn());

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: (...args: unknown[]) => toast(...args),
}));

vi.mock('@repo/design-system/components/ui/select', () => ({
  Select: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  SelectTrigger: ({ children }: { children?: ReactNode }) => (
    <button type="button" role="combobox">
      {children}
    </button>
  ),
  SelectValue: () => null,
  SelectContent: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  SelectItem: ({ children }: { children?: ReactNode }) => (
    <div role="option">{children}</div>
  ),
}));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => (
    <>{children}</>
  ),
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => (
    <div role="menu">{children}</div>
  ),
  DropdownMenuItem: ({
    children,
    onSelect,
  }: { children?: ReactNode; onSelect?: () => void }) => (
    <div
      role="menuitem"
      tabIndex={-1}
      onClick={() => onSelect?.()}
      onKeyDown={() => undefined}
    >
      {children}
    </div>
  ),
  DropdownMenuSeparator: () => <hr />,
}));

const backlog = vi.hoisted(() => ({ showBacklog: false }));
vi.mock('@/lib/backlog', () => backlog);

vi.mock('@repo/design-system/components/ui/HierarchicalAutoComplete', () => ({
  HierarchicalAutoComplete: () => null,
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({
    role: 'member' as const,
    can: (need: 'owner' | 'admin' | 'member') => need === 'member',
    deny: (need: 'owner' | 'admin' | 'member') => {
      toast(denyMessage('member', need));
    },
  }),
}));

afterEach(() => {
  cleanup();
  toast.mockClear();
});

const column = {
  id: 'col-email',
  type: 'text',
  name: 'Email',
  displayName: 'Email',
  description: null,
  dataType: 'text',
  createdAt: '',
  updatedAt: '',
} satisfies TableColumn;

test('at a 390px width More lists the prototype tools, then the other wide toolbar actions', () => {
  const onAddColumn = vi.fn();
  const onExport = vi.fn();
  render(
    <ToolbarMore
      selectedRowCount={2}
      onAddColumn={onAddColumn}
      onExport={onExport}
    />
  );
  const labels = screen
    .getAllByRole('menuitem')
    .map((item) => item.textContent);
  expect(labels).toEqual([
    'Filter',
    'Views',
    'Columns',
    'Add column',
    'Export visible rows',
    'Delete 2 rows',
    'Schedule',
    'Actions',
    'Edit schedule',
    'Edit webhook',
  ]);
  fireEvent.click(screen.getByRole('menuitem', { name: 'Add column' }));
  fireEvent.click(
    screen.getByRole('menuitem', { name: 'Export visible rows' })
  );
  expect(onAddColumn).toHaveBeenCalled();
  expect(onExport).toHaveBeenCalled();
});

test('Push to CRM shows only with the backlog on', () => {
  backlog.showBacklog = true;
  render(<ToolbarMore selectedRowCount={0} workbookId="wb-1" />);
  expect(screen.getByRole('menuitem', { name: 'Push to CRM' })).toBeTruthy();
  backlog.showBacklog = false;
});

test('renders Export as template when onExportAsTemplate is passed and calls it on click', () => {
  const onExportAsTemplate = vi.fn();
  render(
    <ToolbarMore
      selectedRowCount={0}
      onExportAsTemplate={onExportAsTemplate}
    />
  );
  const item = screen.getByRole('menuitem', { name: 'Export as template' });
  fireEvent.click(item);
  expect(onExportAsTemplate).toHaveBeenCalledTimes(1);
});

test('a member who clicks Delete workbook sees the admin ask', () => {
  const onDeleteWorkbook = vi.fn();
  render(
    <ToolbarMore
      selectedRowCount={0}
      onDeleteWorkbook={onDeleteWorkbook}
    />
  );
  fireEvent.click(screen.getByRole('menuitem', { name: 'Delete workbook' }));
  expect(toast).toHaveBeenCalledWith(
    'Your role is Member. Ask an Admin or Owner to do this.'
  );
  expect(onDeleteWorkbook).not.toHaveBeenCalled();
});

test('a member who clicks Edit schedule sees the admin ask', () => {
  const onEditSchedule = vi.fn();
  render(
    <ToolbarMore
      selectedRowCount={0}
      onEditSchedule={onEditSchedule}
    />
  );
  fireEvent.click(screen.getByRole('menuitem', { name: 'Edit schedule' }));
  expect(toast).toHaveBeenCalledWith(
    'Your role is Member. Ask an Admin or Owner to do this.'
  );
  expect(onEditSchedule).not.toHaveBeenCalled();
});

test('a member who clicks Edit webhook sees the admin ask', () => {
  const onEditWebhook = vi.fn();
  render(
    <ToolbarMore
      selectedRowCount={0}
      onEditWebhook={onEditWebhook}
    />
  );
  fireEvent.click(screen.getByRole('menuitem', { name: 'Edit webhook' }));
  expect(toast).toHaveBeenCalledWith(
    'Your role is Member. Ask an Admin or Owner to do this.'
  );
  expect(onEditWebhook).not.toHaveBeenCalled();
});

test('the pickable menus omit failed and an existing failed condition shows the word', () => {
  for (const dataType of ['text', 'number', 'date', 'boolean', undefined]) {
    expect(
      operatorsFor(dataType).some((option) => option.value === 'failed')
    ).toBe(false);
  }
  render(
    <FilterBuilder
      tableId="table-1"
      columns={[column]}
      initialConditions={[
        { id: 'c1', columnId: 'col-email', operator: 'failed' },
      ]}
      onChange={() => undefined}
    />
  );
  expect(screen.getByText('failed')).toBeTruthy();
  fireEvent.click(screen.getByRole('combobox'));
  expect(screen.queryByRole('option', { name: 'failed' })).toBeNull();
});
