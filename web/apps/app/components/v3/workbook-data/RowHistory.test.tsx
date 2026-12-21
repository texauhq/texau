import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { RowHistoryResponse } from '@/services/types';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';

const getRowHistory = vi.fn();
const getWorkspaceTable = vi.fn();

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({ getRowHistory, getWorkspaceTable }),
}));

import { RowHistory } from './RowHistory';

const iso = (msAgo: number) => new Date(Date.now() - msAgo).toISOString();

beforeEach(() => {
  getRowHistory.mockReset();
  getWorkspaceTable.mockReset();
  getWorkspaceTable.mockResolvedValue({
    data: { id: 't1', columns: [{ id: 'c1', name: 'name', displayName: 'Company' }] },
  });
});

afterEach(cleanup);

test('shows each change with its column, labeled values, actor and relative time', async () => {
  getRowHistory.mockResolvedValue({
    items: [
      {
        id: 'h2', columnId: 'c1', rowVersion: 8, oldValue: 'Acme', newValue: 'Acme Inc',
        actor: { type: 'user', id: 'u1', label: 'Sam' }, source: 'manual', createdAt: iso(2 * 60 * 60 * 1000),
      },
      {
        id: 'h1', columnId: 'c1', rowVersion: 7, oldValue: null, newValue: 'Acme',
        actor: { type: 'user', id: 'u1', label: 'Sam' }, source: 'manual', createdAt: iso(3 * 24 * 60 * 60 * 1000),
      },
    ],
    page: 1, limit: 50, total: 2,
  });
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  const lines = await screen.findAllByRole('listitem');
  expect(lines).toHaveLength(2);
  expect(lines[0].textContent).toContain('Company');
  expect(lines[0].textContent).toContain('Acme');
  expect(lines[0].textContent).toContain('Acme Inc');
  expect(within(lines[0]).getByText('Before')).toBeTruthy();
  expect(within(lines[0]).getByText('After')).toBeTruthy();
  expect(lines[0].textContent).toContain('Sam');
  expect(lines[0].textContent).toContain('2 hours ago');
  expect(lines[1].textContent).toContain('3 days ago');
  expect(getRowHistory).toHaveBeenCalledWith('t1', 'r1', 1, 50);
});

test('an agent actor shows an Agent tag before the label', async () => {
  getRowHistory.mockResolvedValue({
    items: [
      {
        id: 'h1', columnId: 'c1', rowVersion: 1, oldValue: 'a', newValue: 'b',
        actor: { type: 'agent', id: 'g1', label: 'Claude' }, source: 'api', createdAt: iso(1000),
      },
    ],
    page: 1, limit: 50, total: 1,
  });
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  const line = await screen.findByRole('listitem');
  const text = line.textContent ?? '';
  expect(text).toContain('Agent');
  expect(text.indexOf('Agent')).toBeLessThan(text.indexOf('Claude'));
});

test('a user actor has no Agent tag', async () => {
  getRowHistory.mockResolvedValue({
    items: [
      {
        id: 'h1', columnId: 'c1', rowVersion: 1, oldValue: 'a', newValue: 'b',
        actor: { type: 'user', id: 'u1', label: 'Sam' }, source: 'manual', createdAt: iso(1000),
      },
    ],
    page: 1, limit: 50, total: 1,
  });
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  const line = await screen.findByRole('listitem');
  expect(line.textContent).not.toContain('Agent');
});

test('empty state', async () => {
  getRowHistory.mockResolvedValue({ items: [], page: 1, limit: 50, total: 0 });
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  expect(await screen.findByText('No changes recorded for this row.')).toBeTruthy();
});

test('a failed fetch shows an error with Retry, and Retry loads again', async () => {
  getRowHistory.mockRejectedValueOnce(new Error('boom'));
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  expect(await screen.findByText('Could not load history.')).toBeTruthy();
  getRowHistory.mockResolvedValueOnce({ items: [], page: 1, limit: 50, total: 0 });
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
  await waitFor(() => expect(screen.getByText('No changes recorded for this row.')).toBeTruthy());
  expect(getRowHistory).toHaveBeenCalledTimes(2);
});

test('falls back to the column id when the table cannot be read', async () => {
  getWorkspaceTable.mockRejectedValue(new Error('nope'));
  getRowHistory.mockResolvedValue({
    items: [
      {
        id: 'h1', columnId: 'c-unknown', rowVersion: 1, oldValue: 'a', newValue: 'b',
        actor: { type: 'system', id: '', label: '' }, source: 'api', createdAt: iso(1000),
      },
    ],
    page: 1, limit: 50, total: 1,
  });
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  const line = await screen.findByRole('listitem');
  expect(line.textContent).toContain('c-unknown');
});

test('page shell has a title and a back link to the table', async () => {
  getRowHistory.mockResolvedValue({ items: [], page: 1, limit: 50, total: 0 });
  render(<RowHistory rowId="r1" tableId="t1" workbookId="w1" />);
  expect(screen.getByRole('heading', { name: 'Row history' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Back to table' }).getAttribute('href')).toBe('/workbooks/w1/t1');
  expect(screen.getByText('Row ID r1')).toBeTruthy();
  expect(await screen.findByText('No changes recorded for this row.')).toBeTruthy();
});

const historyPage = (page: number, ids: number[], total: number): RowHistoryResponse => ({
  items: ids.map(id => ({
    id: String(id), columnId: 'deleted-column', rowVersion: id,
    oldValue: null, newValue: { value: id },
    actor: { type: 'user', id: 'u1', label: 'Sam' },
    source: 'manual', createdAt: iso(1000),
  })),
  page, limit: 50, total,
});

test('a full first page needs no next page when the total is 50', async () => {
  getRowHistory.mockResolvedValueOnce(historyPage(1, Array.from({ length: 50 }, (_, i) => 50 - i), 50));
  render(<RowHistory rowId="r1" tableId="t1" />);
  expect(await screen.findAllByRole('listitem')).toHaveLength(50);
  expect(screen.queryByRole('button', { name: 'Load older' })).toBeNull();
});

test('keeps 50 changes on a second-page failure and retries without duplicating an overlapping record', async () => {
  getRowHistory.mockResolvedValueOnce(historyPage(1, Array.from({ length: 50 }, (_, i) => 51 - i), 51))
    .mockRejectedValueOnce(new Error('page unavailable'))
    .mockResolvedValueOnce(historyPage(2, [2, 1], 51));
  render(<RowHistory rowId="r1" tableId="t1" />);
  expect(await screen.findAllByRole('listitem')).toHaveLength(50);
  fireEvent.click(screen.getByRole('button', { name: 'Load older' }));
  expect((await screen.findByRole('alert')).textContent).toContain('Could not load older changes.');
  expect(screen.getAllByRole('listitem')).toHaveLength(50);
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
  await waitFor(() => expect(screen.getAllByRole('listitem')).toHaveLength(51));
  expect(screen.getAllByRole('listitem')[50].textContent).toContain('deleted-column');
  expect(screen.getByText('{"value":1}')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Load older' })).toBeNull();
  expect(getRowHistory.mock.calls.map(call => call[2])).toEqual([1, 2, 2]);
});

test('a late response for the old row cannot replace the newly opened history', async () => {
  let resolveFirst!: (history: RowHistoryResponse) => void;
  getRowHistory.mockReturnValueOnce(new Promise<RowHistoryResponse>(resolve => { resolveFirst = resolve; }))
    .mockResolvedValueOnce(historyPage(1, [9], 1));
  const { rerender } = render(<RowHistory rowId="r1" tableId="t1" />);
  expect(screen.getByText('Loading history…')).toBeTruthy();
  rerender(<RowHistory rowId="r2" tableId="t1" />);
  expect(await screen.findByText(/"value":9/)).toBeTruthy();
  await act(async () => resolveFirst(historyPage(1, [3], 1)));
  expect(screen.queryByText(/"value":3/)).toBeNull();
  expect(screen.getByText(/"value":9/)).toBeTruthy();
});

test('stops offering older changes if the next page is empty', async () => {
  getRowHistory.mockResolvedValueOnce(historyPage(1, Array.from({ length: 50 }, (_, i) => 51 - i), 51))
    .mockResolvedValueOnce(historyPage(2, [], 51));
  render(<RowHistory rowId="r1" tableId="t1" />);
  const loadOlder = await screen.findByRole('button', { name: 'Load older' });
  fireEvent.click(loadOlder);
  await waitFor(() => expect(screen.queryByRole('status')).toBeNull());
  expect(screen.getAllByRole('listitem')).toHaveLength(50);
  expect(screen.queryByRole('button', { name: 'Load older' })).toBeNull();
});
