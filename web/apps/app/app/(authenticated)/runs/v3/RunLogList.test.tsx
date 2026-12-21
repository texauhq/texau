import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { createContext, useContext, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { RunLogList } from './RunLogList';

const SelectCtx = createContext<{ value?: string; onValueChange?: (v: string) => void }>({});

vi.mock('@repo/design-system/components/ui/select', () => ({
  Select: ({
    value,
    onValueChange,
    children,
  }: {
    value?: string;
    onValueChange?: (value: string) => void;
    children?: ReactNode;
  }) => (
    <SelectCtx.Provider value={{ value, onValueChange }}>
      <div>{children}</div>
    </SelectCtx.Provider>
  ),
  SelectTrigger: ({
    children,
    ...props
  }: {
    children?: ReactNode;
    'aria-label'?: string;
    className?: string;
  }) => (
    <button type="button" role="combobox" {...props}>
      {children}
    </button>
  ),
  SelectValue: ({ placeholder, children }: { placeholder?: string; children?: ReactNode }) => (
    <span>{children ?? placeholder}</span>
  ),
  SelectContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  SelectGroup: ({ children }: { children?: ReactNode }) => <div role="group">{children}</div>,
  SelectLabel: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  SelectItem: ({ value, children }: { value: string; children?: ReactNode }) => {
    const ctx = useContext(SelectCtx);
    return (
      <div
        role="option"
        aria-selected={ctx.value === value}
        data-value={value}
        onClick={() => ctx.onValueChange?.(value)}
      >
        {children}
      </div>
    );
  },
}));

const state = vi.hoisted(() => ({
  billing: true,
  selfHost: false,
  query: {} as Record<string, unknown>,
  args: undefined as unknown[] | undefined,
  getTables: vi.fn(),
}));

vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => state.billing,
  useCapabilities: () => ({ richApiRequired: state.selfHost }),
}));
vi.mock('react-redux', () => ({ useSelector: () => 'ws_1' }));
vi.mock('@/store/selectors', () => ({ selectActiveWorkspaceId: () => 'ws_1' }));
vi.mock('next/navigation', () => ({ useSearchParams: () => new URLSearchParams('tableId=not-a-uuid') }));
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: React.ReactNode }) => <a href={href}>{children}</a>,
}));
vi.mock('@/services/tablesApi', () => ({
  useTablesApi: () => ({ isAuthReady: true, getTables: state.getTables }),
}));
vi.mock('@/store/api/wave4Api', () => ({
  useRunLogQuery: (...args: unknown[]) => {
    state.args = args;
    return state.query;
  },
}));

const run = (over: Record<string, unknown>) => ({
  id: 'r1', jobIds: [], startedAt: '2026-12-01T10:00:00Z', status: 'completed', jobType: 'x', targetType: 't',
  tableId: 't1', tableName: 'Leads', tableDeleted: false, columns: [], rows: 10, found: 8, notFound: 1,
  failed: 1, creditsUsed: 42, ...over,
});

beforeEach(() => {
  state.billing = true;
  state.getTables.mockReset();
  state.getTables.mockResolvedValue({ data: [] });
  state.query = {
    data: {
      data: [
        run({ id: 'a', status: 'completed' }),
        run({ id: 'b', status: 'failed', errorMessage: 'Provider timed out' }),
        run({ id: 'c', status: 'cancelled' }),
        run({ id: 'd', status: 'running' }),
      ],
      pagination: { page: 1, limit: 20, total: 4, totalPages: 1 },
    },
    isLoading: false, isFetching: false, isError: false, refetch: vi.fn(),
  };
});
afterEach(cleanup);

test('shows a pill per status, the failure reason, and credits when billing is on', () => {
  render(<RunLogList />);
  for (const label of ['Completed', 'Failed', 'Stopped', 'Running']) {
    expect(screen.getAllByText(label).length).toBeGreaterThan(0);
  }
  expect(screen.getByText('Provider timed out')).toBeTruthy();
  expect(screen.getAllByText('42').length).toBeGreaterThan(0);
});

test.each([
  ['richapi_invalid_key: RichAPI rejected your key.', /Run it again on TexAu credits/],
  ['API key for provider openrouter not found', /AI is not available right now/],
])('hosted does not name an own key: %s', (errorMessage, shown) => {
  state.query.data = { data: [run({ status: 'failed', errorMessage })], pagination: { page: 1, limit: 20, total: 1, totalPages: 1 } };
  render(<RunLogList />);
  expect(screen.getByText(shown)).toBeTruthy();
  expect(screen.queryByText(errorMessage)).toBeNull();
  cleanup();
  state.selfHost = true;
  render(<RunLogList />);
  state.selfHost = false;
  expect(screen.getByText(errorMessage)).toBeTruthy();
});

test('billing off hides credits', () => {
  state.billing = false;
  render(<RunLogList />);
  expect(screen.queryByText('42')).toBeNull();
  expect(screen.queryByRole('columnheader', { name: /credits/i })).toBeNull();
});

test('404 reads as not available, not as an error', () => {
  state.query = { error: { status: 404 }, isLoading: false, isFetching: false, isError: true, refetch: vi.fn() };
  render(<RunLogList />);
  expect(screen.getByText('Run history is not available on this server yet.')).toBeTruthy();
  expect(screen.queryByText('Could not load the run log')).toBeNull();
});

test('a non-uuid ?tableId is not sent to the API', () => {
  render(<RunLogList />);
  expect((state.args?.[0] as { tableId?: string }).tableId).toBeFalsy();
});

test('filters use design-system Select comboboxes rather than native select elements', () => {
  render(<RunLogList />);
  expect(document.querySelector('select')).toBeNull();
  const tableFilter = screen.getByRole('combobox', { name: 'Filter by table' });
  const userFilter = screen.getByRole('combobox', { name: 'Filter by user' });
  expect(tableFilter.tagName).not.toBe('SELECT');
  expect(userFilter.tagName).not.toBe('SELECT');
});

test('groups tables with the same name under workbook labels and skips deleted tables', async () => {
  state.getTables.mockResolvedValue({
    data: [
      { id: 't1', name: 'Leads', workbookId: 'wb1', workbookName: 'Outbound' },
      { id: 't2', name: 'Leads', workbookId: 'wb2', workbookName: 'Inbound' },
    ],
  });
  state.query = {
    data: {
      data: [
        run({ id: 'a', tableId: 't1', tableName: 'Leads', tableDeleted: false }),
        run({ id: 'del', tableId: 't-del', tableName: 'Old Leads', tableDeleted: true }),
      ],
      pagination: { page: 1, limit: 20, total: 2, totalPages: 1 },
    },
    isLoading: false, isFetching: false, isError: false, refetch: vi.fn(),
  };

  render(<RunLogList />);
  const tableFilter = screen.getByRole('combobox', { name: 'Filter by table' });
  fireEvent.click(tableFilter);

  await screen.findByText('Inbound');
  const groups = screen.getAllByRole('group').filter((group) => within(group).queryAllByRole('option').length > 0);
  expect(groups).toHaveLength(2);
  expect(within(groups[0] as HTMLElement).getByText('Outbound')).toBeTruthy();
  expect(within(groups[0] as HTMLElement).getByRole('option', { name: 'Leads' })).toBeTruthy();
  expect(within(groups[1] as HTMLElement).getByText('Inbound')).toBeTruthy();
  expect(within(groups[1] as HTMLElement).getByRole('option', { name: 'Leads' })).toBeTruthy();
  expect(screen.queryByRole('option', { name: 'Old Leads' })).toBeNull();

  fireEvent.click(within(groups[1] as HTMLElement).getByRole('option', { name: 'Leads' }));
  await waitFor(() => {
    expect((state.args?.[0] as { tableId?: string }).tableId).toBe('t2');
  });

  fireEvent.click(screen.getByRole('option', { name: 'All tables' }));
  await waitFor(() => {
    expect((state.args?.[0] as { tableId?: string }).tableId).toBeUndefined();
  });
});

test('shows the workbook-qualified name in the table filter trigger when selected', async () => {
  state.getTables.mockResolvedValue({
    data: [
      { id: 't1', name: 'Leads', workbookId: 'wb1', workbookName: 'Outbound' },
      { id: 't2', name: 'Contacts' },
    ],
  });

  render(<RunLogList />);
  await waitFor(() => {
    expect(state.getTables).toHaveBeenCalled();
  });

  const tableFilter = screen.getByRole('combobox', { name: 'Filter by table' });
  expect(tableFilter.textContent).toBe('All tables');

  fireEvent.click(tableFilter);
  const groups = (await screen.findAllByRole('group')).filter((group) => within(group).queryAllByRole('option').length > 0);
  fireEvent.click(within(groups[0] as HTMLElement).getByRole('option', { name: 'Leads' }));
  await waitFor(() => {
    expect(tableFilter.textContent).toBe('Outbound / Leads');
  });

  fireEvent.click(within(groups[1] as HTMLElement).getByRole('option', { name: 'Contacts' }));
  await waitFor(() => {
    expect(tableFilter.textContent).toBe('Contacts');
  });

  fireEvent.click(screen.getByRole('option', { name: 'All tables' }));
  await waitFor(() => {
    expect(tableFilter.textContent).toBe('All tables');
  });
});
