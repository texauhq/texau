import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { TablePicker } from './TablePicker';

const getTables = vi.hoisted(() => vi.fn());
vi.mock('@/services/tablesApi', () => ({ useTablesApi: () => ({ getTables, isAuthReady: true }) }));
vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: React.ReactNode }) => <div>{children}</div>;
  return { Dialog: ({ open, children }: { open: boolean; children?: React.ReactNode }) => (open ? <div>{children}</div> : null), DialogContent: Pass, DialogHeader: Pass, DialogTitle: Pass, DialogDescription: Pass };
});

beforeEach(() => {
  getTables.mockReset();
  getTables.mockResolvedValue({ data: [{ id: 't1', name: 'Leads' }] });
});
afterEach(cleanup);

const mount = () =>
  render(<TablePicker open onOpenChange={() => undefined} title="Pick" onPick={() => undefined} onOpenWorkbooks={() => undefined} />);

test('typing sends the search param to the API', async () => {
  mount();
  expect(await screen.findByText('Leads')).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Search tables'), { target: { value: 'acme' } });
  await waitFor(() => expect(getTables).toHaveBeenLastCalledWith({ page: 1, limit: 50, search: 'acme' }));
});

test('a failed load shows an error line, not "Create a table first."', async () => {
  getTables.mockRejectedValue(new Error('boom'));
  mount();
  expect(await screen.findByRole('alert')).toBeTruthy();
  expect(screen.queryByText('Create a table first.')).toBeNull();
});

test('groups tables by workbook with counts, toggles expand/collapse, and selects on click', async () => {
  const onPick = vi.fn();
  getTables.mockResolvedValue({
    data: [
      { id: 't1', name: 'Outbound Leads', workbookId: 'wb-1', workbookName: 'Sales' },
      { id: 't2', name: 'Accounts', workbookId: 'wb-1', workbookName: 'Sales' },
      { id: 't3', name: 'Ungrouped Table' },
    ],
  });
  render(
    <TablePicker
      open
      onOpenChange={() => undefined}
      title="Pick"
      onPick={onPick}
      onOpenWorkbooks={() => undefined}
    />
  );

  const salesHeader = await screen.findByRole('button', { name: /Sales/i });
  const otherHeader = screen.getByRole('button', { name: /Other/i });
  expect(salesHeader.textContent).toContain('2');
  expect(otherHeader.textContent).toContain('1');
  expect(salesHeader.getAttribute('aria-expanded')).toBe('false');
  expect(screen.queryByText('Outbound Leads')).toBeNull();

  // Expand Sales and pick a table
  fireEvent.click(salesHeader);
  expect(salesHeader.getAttribute('aria-expanded')).toBe('true');
  const leadBtn = screen.getByRole('button', { name: 'Outbound Leads in Sales' });
  fireEvent.click(leadBtn);
  expect(onPick).toHaveBeenCalledWith({ id: 't1', name: 'Outbound Leads', workbookName: 'Sales' });

  // Collapse Sales again
  fireEvent.click(salesHeader);
  expect(screen.queryByText('Outbound Leads')).toBeNull();
});

test('auto-expands matching workbooks while searching', async () => {
  getTables.mockResolvedValue({
    data: [
      { id: 't1', name: 'Outbound Leads', workbookId: 'wb-1', workbookName: 'Sales' },
      { id: 't2', name: 'Blog Signups', workbookId: 'wb-2', workbookName: 'Marketing' },
    ],
  });
  mount();

  expect(await screen.findByRole('button', { name: /Sales/i })).toBeTruthy();
  expect(screen.queryByText('Blog Signups')).toBeNull();

  fireEvent.change(screen.getByLabelText('Search tables'), { target: { value: 'Signups' } });
  expect(screen.getByRole('button', { name: 'Blog Signups in Marketing' })).toBeTruthy();
  expect(screen.queryByText('Outbound Leads')).toBeNull();
});

test('loads the next page and distinguishes two tables named Leads by workbook', async () => {
  getTables.mockImplementation(({ page }) => Promise.resolve({
    data: [{ id: `t${page}`, name: 'Leads', workbookId: `w${page}`, workbookName: page === 1 ? 'Sales' : 'Marketing' }],
    pagination: { page, totalPages: 2, limit: 50, total: 51 },
  }));
  const onPick = vi.fn();
  render(<TablePicker open onOpenChange={vi.fn()} title="Pick" onPick={onPick} onOpenWorkbooks={vi.fn()} />);
  fireEvent.click(await screen.findByRole('button', { name: 'Load more tables' }));
  fireEvent.click(await screen.findByRole('button', { name: /Marketing/ }));
  fireEvent.click(screen.getByRole('button', { name: 'Leads in Marketing' }));
  expect(onPick).toHaveBeenCalledWith(expect.objectContaining({ id: 't2', name: 'Leads', workbookName: 'Marketing' }));
});
