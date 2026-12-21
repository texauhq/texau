import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';

const api = vi.hoisted(() => ({
  getRowHistory: vi.fn().mockResolvedValue({ items: [], page: 1, limit: 50, total: 0 }),
  getWorkspaceTable: vi.fn().mockResolvedValue({ data: { id: 't1', columns: [] } }),
}));
vi.mock('@/services/workspaceTablesApi', () => ({ useWorkspaceTablesApi: () => api }));

import { openRowHistory } from './openRowHistory';
import { RowHistoryDialog } from './RowHistoryDialog';

afterEach(cleanup);

test('opens row history in a dialog on the same page, with no back link', async () => {
  render(<RowHistoryDialog tableId="t1" />);
  expect(screen.queryByRole('dialog')).toBeNull();
  act(() => openRowHistory('r1'));
  expect(await screen.findByRole('dialog')).toBeTruthy();
  expect(await screen.findByText('No changes recorded for this row.')).toBeTruthy();
  expect(screen.queryByText('Back to table')).toBeNull();
});

test('Escape dismisses history and returns focus to the opener', async () => {
  render(<>
    <button onClick={() => openRowHistory('r1')}>Inspect row</button>
    <RowHistoryDialog tableId="t1" />
  </>);
  const opener = screen.getByRole('button', { name: 'Inspect row' });
  opener.focus();
  fireEvent.click(opener);
  const dialog = await screen.findByRole('dialog');
  fireEvent.keyDown(dialog, { key: 'Escape' });
  await waitFor(() => expect(document.activeElement).toBe(opener));
  expect(screen.queryByRole('dialog')).toBeNull();
});
