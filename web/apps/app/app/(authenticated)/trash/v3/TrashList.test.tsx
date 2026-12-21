import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { TrashList } from './TrashList';

const state = vi.hoisted(() => ({ trash: vi.fn(), restore: vi.fn(), admin: true, query: {} as Record<string, unknown> }));

vi.mock('@/hooks/useRole', () => ({ useRole: () => ({ can: () => state.admin }) }));
vi.mock('react-redux', () => ({ useSelector: () => 'ws_1' }));
vi.mock('@/store/selectors', () => ({ selectActiveWorkspaceId: () => 'ws_1' }));
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('@/store/api/wave4Api', () => ({
  useTrashQuery: (...args: unknown[]) => { state.trash(...args); return state.query; },
  useRestoreWorkbookMutation: () => {
    const [isLoading, setLoading] = useState(false);
    return [() => { setLoading(true); return state.restore(); }, { isLoading }];
  },
  useRestoreTableMutation: () => [vi.fn(), { isLoading: false }],
}));

const soon = new Date(Date.now() + 3 * 86_400_000 + 3_600_000).toISOString();

beforeEach(() => {
  state.admin = true;
  state.query = {
    data: {
      retentionDays: 30,
      items: [{ type: 'workbook', id: 'w1', name: 'Old leads', deletedAt: '2026-11-01T00:00:00Z', purgeAt: soon, tableCount: 2 }],
    },
    isLoading: false, isError: false, refetch: vi.fn(),
  };
});
afterEach(cleanup);

test('admins get Restore and see the purge label', () => {
  render(<TrashList />);
  expect(screen.getByRole('button', { name: 'Restore' })).toBeTruthy();
  expect(screen.getByText(/^Purges in \d+ days/, { selector: 'td' })).toBeTruthy();
});

test('non-admins get no Restore button and a hint', () => {
  state.admin = false;
  render(<TrashList />);
  expect(screen.queryByRole('button', { name: 'Restore' })).toBeNull();
  expect(screen.getByText(/Ask an admin to restore/)).toBeTruthy();
});

test('404 reads as not available', () => {
  state.query = { error: { status: 404 }, isLoading: false, isError: true, refetch: vi.fn() };
  render(<TrashList />);
  expect(screen.getByText('Trash is not available on this server yet.')).toBeTruthy();
});

test('reopens Trash with fresh data and disables only the pending restore', () => {
  state.restore.mockReturnValue({ unwrap: () => new Promise(() => {}) });
  state.query.data = { items: ['a', 'b'].map(id => ({
    type: 'workbook', id, name: id, deletedAt: soon, purgeAt: soon,
  })) };
  render(<TrashList />);
  const [first, second] = screen.getAllByRole('button', { name: 'Restore' });
  fireEvent.click(first!);
  expect(first?.hasAttribute('disabled')).toBe(true);
  expect(second?.hasAttribute('disabled')).toBe(false);
  expect(state.trash).toHaveBeenCalledWith('ws_1', expect.objectContaining({ refetchOnMountOrArgChange: true }));
});
