import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import WorkbookRoute from './page';

const state = vi.hoisted(() => ({
  getWorkbook: vi.fn(),
  getTables: vi.fn(),
  dispatch: vi.fn(),
  router: { replace: vi.fn() },
  search: new URLSearchParams(),
}));
vi.mock('next/navigation', () => ({
  useParams: () => ({ workbookId: 'w1' }),
  useRouter: () => state.router,
  useSearchParams: () => state.search,
}));
vi.mock('react-redux', () => ({ useSelector: () => 'workspace', useDispatch: () => state.dispatch }));
vi.mock('@/services/workbooksApi', () => ({ useWorkbooksApi: () => ({ getWorkbook: state.getWorkbook, isAuthReady: true }) }));
vi.mock('@/services/tablesApi', () => ({ useTablesApi: () => ({ getTables: state.getTables }) }));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
vi.mock('@/lib/backlog', () => ({ showBacklog: false }));
vi.mock('./v3/WorkbookCover', () => ({ WorkbookCover: () => null }));

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  state.search = new URLSearchParams();
});

test('a removed workbook has a heading and a Workbooks destination', async () => {
  state.getWorkbook.mockRejectedValue({ status: 404 });
  render(<WorkbookRoute />);
  expect(await screen.findByRole('heading', { name: 'Workbook not found' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Go to workbooks' }).getAttribute('href')).toBe('/workbooks');
  expect(screen.queryByRole('button', { name: 'Retry' })).toBeNull();
  expect(state.getWorkbook).toHaveBeenCalledWith('w1', { skipNotFoundToast: true });
  expect(state.router.replace).not.toHaveBeenCalled();
});

test('a temporary workbook error can retry into the first table', async () => {
  state.getWorkbook.mockRejectedValueOnce({ status: 503 }).mockResolvedValueOnce({});
  state.getTables.mockResolvedValue({ data: [{ id: 't1' }] });
  render(<WorkbookRoute />);
  fireEvent.click(await screen.findByRole('button', { name: 'Retry' }));
  await waitFor(() => expect(state.router.replace).toHaveBeenCalledWith('/workbooks/w1/t1'));
});

test('guided setup stays in the workbook without provisioning a table', () => {
  state.search = new URLSearchParams('guided=1');
  render(<WorkbookRoute />);
  expect(state.getWorkbook).not.toHaveBeenCalled();
  expect(state.getTables).not.toHaveBeenCalled();
  expect(state.router.replace).not.toHaveBeenCalled();
});
