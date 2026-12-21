import { markStep, readProgress } from '@/lib/gettingStarted';
import { V3Provider } from '@/providers/V3Provider';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import WorkbooksPage from '../page';
import { editedLabel } from './editedLabel';
import { leadText } from './listCopy';

const MISSING = '\u2014';

const routerState = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
}));

const sessionState = vi.hoisted(() => ({
  onboarded: true,
  workspace: {
    id: 'w1',
    name: 'North',
    role: 'OWNER',
  } as { id: string; name: string; role: string } | null,
}));

const roleState = vi.hoisted(() => ({
  role: 'owner' as 'owner' | 'admin' | 'member',
}));

const apiState = vi.hoisted(() => ({
  listWorkbooks: vi.fn(),
  createWorkbook: vi.fn(),
  updateWorkbook: vi.fn(),
  deleteWorkbook: vi.fn(),
  deleteWorkbooks: vi.fn(),
  toggleFavorite: vi.fn(),
  isAuthReady: true,
}));

const toastState = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
}));

const billingState = vi.hoisted(() => ({ on: false }));

const writeText = vi.hoisted(() => vi.fn(async () => undefined));

vi.mock('@/billing/useBillingApi', () => ({
  useBillingApi: () => ({ getUsageByWorkbook: vi.fn(async () => ({ items: [] })), isAuthReady: true }),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/workbooks',
  useRouter: () => routerState,
  useSearchParams: () => new URLSearchParams(window.location.search),
}));

vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    onClick,
    className,
  }: {
    href: string;
    children?: ReactNode;
    className?: string;
    onClick?: (event: { stopPropagation: () => void }) => void;
  }) => (
    <a href={href} className={className} onClick={onClick}>
      {children}
    </a>
  ),
}));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuItem: ({
    children,
    onSelect,
  }: {
    children?: ReactNode;
    onSelect?: () => void;
  }) => <div onClick={() => onSelect?.()}>{children}</div>,
  DropdownMenuSeparator: () => <hr />,
}));

vi.mock('@repo/design-system/components/ui/checkbox', () => ({
  Checkbox: ({
    checked,
    onCheckedChange,
    onClick,
    'aria-label': ariaLabel,
    disabled,
  }: {
    checked?: boolean;
    onCheckedChange?: (checked: boolean) => void;
    onClick?: (event: { stopPropagation: () => void }) => void;
    'aria-label'?: string;
    disabled?: boolean;
  }) => (
    <button
      type="button"
      role="checkbox"
      aria-label={ariaLabel}
      aria-checked={checked ? 'true' : 'false'}
      disabled={disabled}
      onClick={(event) => {
        onClick?.(event);
        onCheckedChange?.(checked !== true);
      }}
    />
  ),
}));

vi.mock('@repo/design-system/components/ui/dialog', () => ({
  Dialog: ({ open, children }: { open?: boolean; children?: ReactNode }) =>
    open ? <>{children}</> : null,
  DialogContent: ({ children }: { children?: ReactNode }) => (
    <div role="dialog" aria-labelledby="stub-dialog-title">
      {children}
    </div>
  ),
  DialogHeader: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogFooter: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children?: ReactNode }) => <h2 id="stub-dialog-title">{children}</h2>,
  DialogDescription: ({ children }: { children?: ReactNode }) => <p>{children}</p>,
  DialogClose: ({
    children,
    onClick,
  }: {
    children?: ReactNode;
    onClick?: () => void;
  }) => (
    <button type="button" onClick={onClick}>
      {children}
    </button>
  ),
  DialogTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
}));

vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => billingState.on }));
vi.mock('@/billing/useBillingApi', () => ({ useBillingApi: () => ({ getUsageByWorkbook: vi.fn().mockResolvedValue({ items: [] }), isAuthReady: true }) }));
vi.mock('@/services/workbooksApi', () => ({
  useWorkbooksApi: () => apiState,
}));

const memory = new Map<string, string>();
const backlogState = vi.hoisted(() => ({ on: false }));

vi.mock('@/lib/backlog', () => ({
  get showBacklog() {
    return backlogState.on;
  },
}));

const templateApiState = vi.hoisted(() => ({
  cloneTemplate: vi.fn(),
  isAuthReady: true,
}));

vi.mock('@/services/useTemplateApi', () => ({
  useTemplateApi: () => templateApiState,
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({ createColumn: vi.fn(async () => ({})) }),
}));

vi.mock('@/services/tablesApi', () => ({
  useTablesApi: () => ({
    getTables: vi.fn(async () => ({ data: [] })),
    updateTable: vi.fn(),
    deleteTable: vi.fn(),
  }),
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({
    role: roleState.role,
    can: (need: 'owner' | 'admin' | 'member') => {
      const rank = { member: 0, admin: 1, owner: 2 };
      return rank[roleState.role] >= rank[need];
    },
    deny: () => undefined,
  }),
}));

vi.mock('@/store/selectors/index', () => ({
  selectIsOnboarded: () => sessionState.onboarded,
  selectActiveWorkspace: () => sessionState.workspace,
  selectCurrentUser: () => ({ firstName: 'Ana' }),
}));

vi.mock('react-redux', () => ({
  useSelector: (selector: () => unknown) => selector(),
}));

vi.mock('@/app/(authenticated)/dashboard/components/AboutYouModal', () => ({
  AboutYouModal: ({ isInvited }: { isInvited?: boolean }) => (
    <div data-testid="about-you">{String(Boolean(isInvited))}</div>
  ),
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: {
    success: (...args: unknown[]) => toastState.success(...args),
    error: (...args: unknown[]) => toastState.error(...args),
  },
}));

type Row = {
  id: string;
  workspaceId: string;
  name: string;
  description?: string;
  settings: Record<string, unknown>;
  isActive: boolean;
  isFavorite: boolean;
  tableCount: number;
  createdBy?: { id: string; firstName: string; lastName: string; email: string };
  createdAt: string;
  updatedAt: string;
};

function row(overrides: Partial<Row> = {}): Row {
  return {
    id: 'wb1',
    workspaceId: 'w1',
    name: 'Outbound',
    description: 'Leads from Q1',
    settings: {},
    isActive: true,
    isFavorite: false,
    tableCount: 2,
    createdBy: {
      id: 'u1',
      firstName: 'Ada',
      lastName: 'Lovelace',
      email: 'ada@example.com',
    },
    createdAt: '2026-03-01T00:00:00.000Z',
    updatedAt: new Date(2026, 10, 16, 9, 5, 0).toISOString(),
    ...overrides,
  };
}

function pageOf(data: Row[], total = data.length) {
  return {
    data,
    pagination: { limit: 25, page: 1, total },
  };
}

function renderFlag(on: boolean) {
  return render(
    <V3Provider initial={on}>
      <WorkbooksPage />
    </V3Provider>
  );
}

beforeEach(() => {
  window.history.replaceState(null, '', '/');
  billingState.on = false;
  sessionState.onboarded = true;
  sessionState.workspace = { id: 'w1', name: 'North', role: 'OWNER' };
  roleState.role = 'owner';
  apiState.isAuthReady = true;
  apiState.listWorkbooks.mockReset();
  apiState.listWorkbooks.mockResolvedValue(pageOf([row()]));
  apiState.createWorkbook.mockReset();
  apiState.updateWorkbook.mockReset();
  apiState.deleteWorkbook.mockReset();
  apiState.deleteWorkbooks.mockReset();
  apiState.toggleFavorite.mockReset();
  apiState.toggleFavorite.mockResolvedValue(undefined);
  templateApiState.cloneTemplate.mockReset();
  templateApiState.isAuthReady = true;
  backlogState.on = false;
  memory.clear();
  vi.stubGlobal('localStorage', {
    getItem: (k: string) => memory.get(k) ?? null,
    setItem: (k: string, v: string) => void memory.set(k, v),
    removeItem: (k: string) => void memory.delete(k),
  });
  routerState.push.mockReset();
  routerState.replace.mockReset();
  toastState.success.mockReset();
  toastState.error.mockReset();
  writeText.mockReset();
  writeText.mockResolvedValue(undefined);
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText },
  });
});

afterEach(() => {
  cleanup();
});

test('editedLabel uses the local calendar day', () => {
  const now = new Date(2026, 10, 16, 15, 4, 30);
  const same = new Date(2026, 10, 16, 9, 5, 0);
  const yesterday = new Date(2026, 2, 1, 0, 15, 0);
  const previous = new Date(2026, 1, 28, 23, 40, 0);
  const older = new Date(2026, 0, 3, 8, 7, 0);
  expect(editedLabel(same, now)).toBe(`Today ${same.toTimeString().slice(0, 5)}`);
  expect(editedLabel(previous, yesterday)).toBe(
    `Yesterday ${previous.toTimeString().slice(0, 5)}`
  );
  expect(editedLabel(older, now)).toBe(
    `3 ${older.toLocaleString('en-US', { month: 'short' })} ${older.toTimeString().slice(0, 5)}`
  );
  expect(editedLabel('not-a-date', now)).toBe(MISSING);
  expect(editedLabel('', now)).toBe(MISSING);
  expect(editedLabel(null, now)).toBe(MISSING);
  expect(editedLabel(undefined, now)).toBe(MISSING);
});

test('leadText counts workbooks and a missing workspace', () => {
  expect(leadText(1, 'North')).toBe('1 workbook in North, shared with everyone in it.');
  expect(leadText(2, 'North')).toBe('2 workbooks in North, shared with everyone in it.');
  expect(leadText(18420, 'North')).toBe(
    '18,420 workbooks in North, shared with everyone in it.'
  );
  expect(leadText(0, 'North')).toBe('0 workbooks in North, shared with everyone in it.');
  expect(leadText(1, '')).toBe('1 workbook, shared with everyone in this workspace.');
});

test('flag off keeps New Workbook and skips the new empty heading', () => {
  apiState.listWorkbooks.mockResolvedValue(pageOf([], 0));
  renderFlag(false);
  expect(screen.getByRole('button', { name: 'New Workbook' })).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'No workbooks yet' })).toBeNull();
});

test('no count line while the list is loading', async () => {
  apiState.listWorkbooks.mockReturnValue(new Promise(() => {}));
  renderFlag(true);
  expect(document.querySelector('p > div[data-slot=skeleton]')).toBeNull();
  expect(await screen.findByRole('heading', { level: 1, name: 'Workbooks' })).toBeTruthy();
  expect(screen.queryByText(/workbooks? in North/)).toBeNull();
});

test('a failed first load shows no count and no skeleton', async () => {
  apiState.listWorkbooks.mockRejectedValue(new Error('boom'));
  const { container } = renderFlag(true);
  await waitFor(() => expect(container.querySelector('[data-slot="skeleton"], .animate-pulse')).toBeNull());
  expect(screen.queryByText(/workbooks? in North/)).toBeNull();
});

test('flag on lists the workbook columns from the list response', async () => {
  const sample = row();
  renderFlag(true);
  expect(await screen.findByRole('heading', { level: 1, name: 'Workbooks' })).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  expect(document.body.innerHTML).toContain("max-w-[1200px]");
  expect(screen.getByText(leadText(1, 'North'))).toBeTruthy();
  expect(screen.getByText('1 of 1 shown')).toBeTruthy();
  expect(screen.getByRole('columnheader', { name: 'Name' })).toBeTruthy();
  expect(screen.getByRole('columnheader', { name: 'Tables' })).toBeTruthy();
  expect(screen.getByRole('columnheader', { name: 'Last edited' })).toBeTruthy();
  expect(screen.getByRole('columnheader', { name: 'Owner' })).toBeTruthy();
  expect(screen.queryByRole('columnheader', { name: 'Rows' })).toBeNull();
  expect(screen.queryByRole('columnheader', { name: 'Last run' })).toBeNull();
  expect(screen.queryByRole('columnheader', { name: 'Credits used' })).toBeNull();
  expect(screen.queryByText('Templates')).toBeNull();
  expect(screen.queryByText('Find leads')).toBeNull();
  expect(screen.queryByText('Upload a CSV')).toBeNull();
  expect(screen.queryByText('Duplicate')).toBeNull();
  expect(screen.queryByText('Move to workspace')).toBeNull();
  expect(screen.queryByRole('button', { name: 'New Workbook' })).toBeNull();
  expect(screen.getByRole('link', { name: 'Outbound' }).getAttribute('href')).toBe(
    '/workbooks/wb1'
  );
  expect(screen.getByText('Leads from Q1')).toBeTruthy();
  expect(screen.getByText('2')).toBeTruthy();
  expect(screen.getByText('Ada Lovelace')).toBeTruthy();
  expect(screen.getByText(editedLabel(sample.updatedAt, new Date()))).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
  expect(apiState.listWorkbooks).toHaveBeenCalledWith({ page: 1, limit: 25 });
  expect(document.querySelector('[data-tour="new-workbook-btn"]')).toBeNull();
  await new Promise((resolve) => setTimeout(resolve, 350));
  expect(apiState.listWorkbooks).toHaveBeenCalledTimes(1);
});

test('cancelling New workbook preserves the draft until discard is confirmed', async () => {
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
  try {
    renderFlag(true);
    await screen.findByText('Outbound');
    fireEvent.click(screen.getByRole('button', { name: 'New workbook' }));
    const dialog = screen.getByRole('dialog', { name: 'New workbook' });
    const name = within(dialog).getByRole<HTMLInputElement>('textbox', { name: 'Name' });
    const cancel = within(dialog).getByRole('button', { name: 'Cancel' });
    fireEvent.change(name, { target: { value: 'Workbook draft' } });
    fireEvent.click(cancel);
    expect(screen.getByRole('dialog', { name: 'New workbook' })).toBe(dialog);
    expect(name.value).toBe('Workbook draft');
    fireEvent.click(cancel);
    expect(screen.queryByRole('dialog', { name: 'New workbook' })).toBeNull();
    expect(confirm).toHaveBeenCalledTimes(2);
  } finally {
    confirm.mockRestore();
  }
});

test('a blank description is omitted and a missing owner uses the glyph', async () => {
  apiState.listWorkbooks.mockResolvedValue(
    pageOf([row({ description: '   ', createdBy: undefined, name: 'Bare' })])
  );
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Bare' })).toBeTruthy();
  expect(screen.queryByText('Leads from Q1')).toBeNull();
  expect(screen.getByText(MISSING)).toBeTruthy();
});

test('a member sees no delete control', async () => {
  roleState.role = 'member';
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  expect(screen.queryByText('Delete workbook')).toBeNull();
  expect(screen.queryByRole('checkbox', { name: 'Select Outbound' })).toBeNull();
});

test('admin and owner see checkboxes and delete', async () => {
  roleState.role = 'admin';
  renderFlag(true);
  expect(await screen.findByRole('checkbox', { name: 'Select Outbound' })).toBeTruthy();
  expect(screen.getByText('Delete workbook')).toBeTruthy();
  cleanup();
  roleState.role = 'owner';
  renderFlag(true);
  expect(await screen.findByRole('checkbox', { name: 'Select Outbound' })).toBeTruthy();
  expect(screen.getByText('Delete workbook')).toBeTruthy();
});

test('favourites sends isFavorite and All omits it', async () => {
  apiState.listWorkbooks.mockResolvedValue(pageOf([row()], 80));
  renderFlag(true);
  expect(await screen.findByRole('button', { name: 'Load more' })).toBeTruthy();
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select Outbound' }));
  expect(screen.getByRole('checkbox', { name: 'Select Outbound' }).getAttribute('aria-checked')).toBe(
    'true'
  );
  fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
  await waitFor(() => {
    expect(apiState.listWorkbooks).toHaveBeenCalledWith({ page: 2, limit: 25 });
  });
  fireEvent.click(screen.getByRole('tab', { name: 'Favourites' }));
  await waitFor(() => {
    expect(apiState.listWorkbooks).toHaveBeenCalledWith({
      page: 1,
      limit: 25,
      isFavorite: true,
    });
  });
  expect(screen.getByRole('checkbox', { name: 'Select Outbound' }).getAttribute('aria-checked')).toBe(
    'false'
  );
  fireEvent.click(screen.getByRole('tab', { name: 'All' }));
  await waitFor(() => {
    expect(apiState.listWorkbooks.mock.calls.at(-1)?.[0]).toEqual({ page: 1, limit: 25 });
  });
});

test('an empty workspace uses the first-empty copy', async () => {
  apiState.listWorkbooks.mockResolvedValue(pageOf([], 0));
  renderFlag(true);
  expect(await screen.findByRole('heading', { name: 'No workbooks yet' })).toBeTruthy();
  expect(
    screen.getByText(
      'A workbook holds tables of leads and the columns that enrich them. The first table takes about two minutes.'
    )
  ).toBeTruthy();
  expect(screen.getAllByRole('button', { name: 'New workbook' })).toHaveLength(1);
  expect(screen.queryByRole('heading', { name: 'No favourites yet' })).toBeNull();
  expect(screen.queryByRole('tablist')).toBeNull();
  expect(screen.queryByRole('textbox', { name: 'Search workbooks' })).toBeNull();
  expect(screen.queryByText('0 of 0 shown')).toBeNull();
});

test('enter in the name field creates the workbook', async () => {
  apiState.listWorkbooks.mockResolvedValue(pageOf([], 0));
  apiState.createWorkbook.mockResolvedValue({ id: 'new1' });
  renderFlag(true);
  await screen.findByRole('heading', { name: 'No workbooks yet' });
  fireEvent.click(screen.getByRole('button', { name: 'New workbook' }));
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  const name = within(dialog).getByPlaceholderText('Q1 outbound');
  fireEvent.change(name, { target: { value: 'Q1 test' } });
  fireEvent.submit(name.closest('form') as HTMLFormElement);
  await waitFor(() => expect(apiState.createWorkbook).toHaveBeenCalled());
});

test('an empty favourites tab has its own heading', async () => {
  apiState.listWorkbooks.mockImplementation(async (params: { isFavorite?: boolean }) => {
    if (params.isFavorite) return pageOf([], 0);
    return pageOf([row()], 1);
  });
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  fireEvent.click(screen.getByRole('tab', { name: 'Favourites' }));
  expect(await screen.findByRole('heading', { name: 'No favourites yet' })).toBeTruthy();
  expect(screen.getByText('Star a workbook in the All tab and it shows here.')).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'No workbooks yet' })).toBeNull();
});

test('a search miss can be cleared', async () => {
  apiState.listWorkbooks.mockImplementation(async (params: { search?: string }) => {
    if (params.search) return pageOf([], 0);
    return pageOf([row()], 1);
  });
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  fireEvent.change(screen.getByRole('textbox', { name: 'Search workbooks' }), {
    target: { value: 'zzz' },
  });
  expect(screen.queryByRole('heading', { name: 'No workbooks match "zzz"' })).toBeNull();
  expect(screen.getByRole('link', { name: 'Outbound' })).toBeTruthy();
  await new Promise((resolve) => setTimeout(resolve, 350));
  expect(await screen.findByRole('heading', { name: 'No workbooks match "zzz"' })).toBeTruthy();
  expect(
    screen.getByText('Check the spelling, or search by a word in the description.')
  ).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'No workbooks yet' })).toBeNull();
  expect(apiState.listWorkbooks).toHaveBeenCalledWith({ page: 1, limit: 25, search: 'zzz' });
  fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  expect(
    (screen.getByRole('textbox', { name: 'Search workbooks' }) as HTMLInputElement).value
  ).toBe('');
});

test('status 503 and every other error use the two sentences', async () => {
  apiState.listWorkbooks.mockRejectedValueOnce({ status: 503, message: 'down' });
  renderFlag(true);
  expect(await screen.findByRole('heading', { name: 'Workbooks did not load' })).toBeTruthy();
  expect(
    screen.getByText(
      'The server answered 503. Running tables keep running and nothing was charged.'
    )
  ).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'No workbooks yet' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Copy error details' }));
  await waitFor(() => {
    expect(writeText).toHaveBeenCalledWith('503 down');
  });
  expect(toastState.success).toHaveBeenCalledWith('Error details copied');
  apiState.listWorkbooks.mockResolvedValueOnce(pageOf([row()]));
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();

  cleanup();
  toastState.success.mockReset();
  apiState.listWorkbooks.mockRejectedValueOnce({ status: 500, message: 'boom' });
  renderFlag(true);
  expect(await screen.findByRole('heading', { name: 'Workbooks did not load' })).toBeTruthy();
  expect(screen.getByText('Running tables keep running and nothing was charged.')).toBeTruthy();
  expect(
    screen.queryByText('The server answered 503. Running tables keep running and nothing was charged.')
  ).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Copy error details' }));
  await waitFor(() => {
    expect(writeText).toHaveBeenCalledWith('500 boom');
  });
});

test('the first load is busy and loading more appends to the rows', async () => {
  let resolveList: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.listWorkbooks.mockReturnValue(
    new Promise((resolve) => {
      resolveList = resolve;
    })
  );
  renderFlag(true);
  const region = screen.getByRole('region', { name: 'Workbooks' });
  expect(region.getAttribute('aria-busy')).toBe('true');
  expect(region.querySelector('[data-slot="skeleton"]')).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'No workbooks yet' })).toBeNull();
  resolveList(pageOf([row()], 2));
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  expect(region.getAttribute('aria-busy')).toBe('false');
  expect(screen.getByText('1 of 2 shown')).toBeTruthy();

  let resolveNext: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.listWorkbooks.mockReturnValue(
    new Promise((resolve) => {
      resolveNext = resolve;
    })
  );
  fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
  expect(region.getAttribute('aria-busy')).toBe('true');
  expect(apiState.listWorkbooks).toHaveBeenLastCalledWith({ page: 2, limit: 25 });
  expect(screen.getByRole('link', { name: 'Outbound' })).toBeTruthy();
  // The first row repeats on page 2 (a shifted offset) and is not shown twice.
  resolveNext(pageOf([row(), row({ id: 'wb2', name: 'Later' })], 2));
  expect(await screen.findByRole('link', { name: 'Later' })).toBeTruthy();
  expect(screen.getAllByRole('link', { name: 'Outbound' })).toHaveLength(1);
  expect(screen.getByText('2 of 2 shown')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
});

test('a failed later page keeps the rows on screen', async () => {
  apiState.listWorkbooks.mockResolvedValueOnce(pageOf([row()], 30));
  renderFlag(true);
  const more = await screen.findByRole('button', { name: 'Load more' });
  apiState.listWorkbooks.mockRejectedValueOnce(new Error('boom'));
  fireEvent.click(more);
  expect(screen.getByRole('link', { name: 'Outbound' })).toBeTruthy();
  expect(await screen.findByRole('button', { name: 'Load more' })).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'Workbooks did not load' })).toBeNull();
});

test('grouped counts use en-US grouping', async () => {
  apiState.listWorkbooks.mockResolvedValue(
    pageOf([row({ tableCount: 18420 })], 18420)
  );
  renderFlag(true);
  expect(await screen.findByText('18,420 workbooks in North, shared with everyone in it.')).toBeTruthy();
  expect(screen.getByText('1 of 18,420 shown')).toBeTruthy();
  expect(screen.getAllByText('18,420').length).toBeGreaterThan(0);
});

test('a missing workspace name is not replaced with a brand', async () => {
  sessionState.workspace = null;
  renderFlag(true);
  expect(
    await screen.findByText('1 workbook, shared with everyone in this workspace.')
  ).toBeTruthy();
});

test('create sends Table 1 and refuses an empty name', async () => {
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'New workbook' }));
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  expect(within(dialog).getByText('Everyone in North can see it.')).toBeTruthy();
  const name = within(dialog).getByPlaceholderText('Q1 outbound') as HTMLInputElement;
  const description = within(dialog).getByPlaceholderText(
    'Optional. Who is in it and why.'
  ) as HTMLTextAreaElement;
  expect(name.value).toBe('Untitled workbook');
  expect(name.maxLength).toBe(80);
  expect(description.maxLength).toBe(150);
  fireEvent.change(name, { target: { value: '' } });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  expect(apiState.createWorkbook).not.toHaveBeenCalled();
  fireEvent.change(name, { target: { value: '   ' } });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  expect(apiState.createWorkbook).not.toHaveBeenCalled();
  fireEvent.change(name, { target: { value: 'a'.repeat(85) } });
  expect(name.value).toBe('a'.repeat(80));
  fireEvent.change(name, { target: { value: 'Q1 list' } });
  fireEvent.change(description, { target: { value: ` ${'d'.repeat(160)}` } });
  expect(description.value.length).toBe(150);
  fireEvent.change(description, { target: { value: 'Why' } });
  apiState.createWorkbook.mockResolvedValue({ id: 'new1' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  await waitFor(() => {
    expect(apiState.createWorkbook).toHaveBeenCalledTimes(1);
  });
  expect(apiState.createWorkbook.mock.calls[0]).toEqual([
    { name: 'Q1 list', description: 'Why', tableName: 'Table 1' },
    undefined,
  ]);
  expect(routerState.push).toHaveBeenCalledWith('/workbooks/new1');
  expect(String(routerState.push.mock.calls[0]?.[0])).not.toContain('guided');
  expect(String(routerState.push.mock.calls[0]?.[0])).not.toContain('tour');
});

test('create shows duplicate text, the limit message, and the fallback toast', async () => {
  renderFlag(true);
  expect(await screen.findByRole('button', { name: 'New workbook' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'New workbook' }));
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  fireEvent.change(within(dialog).getByPlaceholderText('Q1 outbound'), {
    target: { value: 'Q1 list' },
  });
  apiState.createWorkbook.mockRejectedValueOnce({ code: 'DUPLICATE_WORKBOOK', message: 'Taken name' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  expect(await within(dialog).findByText('Taken name')).toBeTruthy();
  expect(routerState.push).not.toHaveBeenCalled();

  apiState.createWorkbook.mockRejectedValueOnce({ code: 'DUPLICATE_WORKBOOK' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  expect(await within(dialog).findByText('A workbook with this name already exists')).toBeTruthy();

  apiState.createWorkbook.mockRejectedValueOnce({
    code: 'WORKBOOK_LIMIT_REACHED',
    message: 'You have hit the cap (1/1).',
  });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  await waitFor(() => {
    expect(toastState.error).toHaveBeenCalledWith('You have hit the cap (1/1).');
  });

  apiState.createWorkbook.mockRejectedValueOnce({ code: 'OTHER', message: 'boom' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  await waitFor(() => {
    expect(toastState.error).toHaveBeenCalledWith('Failed to create workbook');
  });
  expect(toastState.error).not.toHaveBeenCalledWith('boom');
});

test('create without a workspace name uses the generic helper', async () => {
  sessionState.workspace = { id: 'w1', name: '', role: 'MEMBER' };
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: 'New workbook' }));
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  expect(within(dialog).getByText('Everyone in this workspace can see it.')).toBeTruthy();
});

test('rename keeps the original title and shows a duplicate on the name', async () => {
  renderFlag(true);
  expect(await screen.findByText('Edit')).toBeTruthy();
  fireEvent.click(screen.getByText('Edit'));
  const dialog = await screen.findByRole('dialog', { name: 'Edit Outbound' });
  const name = within(dialog).getByDisplayValue('Outbound') as HTMLInputElement;
  expect(name.maxLength).toBe(80);
  fireEvent.change(name, { target: { value: '   ' } });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
  expect(apiState.updateWorkbook).not.toHaveBeenCalled();
  expect(screen.getByRole('heading', { name: 'Edit Outbound' })).toBeTruthy();
  fireEvent.change(name, { target: { value: 'Renamed' } });
  fireEvent.change(within(dialog).getByDisplayValue('Leads from Q1'), {
    target: { value: 'New text' },
  });
  apiState.updateWorkbook.mockRejectedValueOnce({
    code: 'DUPLICATE_WORKBOOK',
    message: 'Taken name',
  });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
  expect(await within(dialog).findByText('Taken name')).toBeTruthy();
  apiState.updateWorkbook.mockRejectedValueOnce({ code: 'DUPLICATE_WORKBOOK' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
  expect(
    await within(dialog).findByText('A workbook with this name already exists')
  ).toBeTruthy();
  apiState.updateWorkbook.mockResolvedValueOnce({ id: 'wb1' });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
  await waitFor(() => {
    expect(apiState.updateWorkbook).toHaveBeenCalledWith(
      'wb1',
      { name: 'Renamed', description: 'New text' },
      { skipToast: true }
    );
  });
  expect(toastState.success).toHaveBeenCalledWith('Workbook updated');
  expect(await screen.findByRole('link', { name: 'Renamed' })).toBeTruthy();
});

test('favourite flips locally and flips back when the call fails', async () => {
  let rejectFavorite: (error: unknown) => void = () => undefined;
  apiState.toggleFavorite.mockReturnValue(
    new Promise((_resolve, reject) => {
      rejectFavorite = reject;
    })
  );
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: 'Add Outbound to favourites' }));
  expect(screen.getByRole('button', { name: 'Remove Outbound from favourites' })).toBeTruthy();
  expect(apiState.toggleFavorite).toHaveBeenCalledWith('wb1');
  rejectFavorite(new Error('no'));
  await waitFor(() => {
    expect(screen.queryByRole('button', { name: 'Remove Outbound from favourites' })).toBeNull();
  });
  expect(toastState.error).toHaveBeenCalledWith('Failed to update favourite');
  expect(screen.getByRole('button', { name: 'Add Outbound to favourites' })).toBeTruthy();
});

test('favourite confirms with a toast', async () => {
  apiState.toggleFavorite.mockResolvedValue(undefined);
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: 'Add Outbound to favourites' }));
  await waitFor(() => {
    expect(toastState.success).toHaveBeenCalledWith('Added to favourites');
  });
  fireEvent.click(screen.getByRole('button', { name: 'Remove Outbound from favourites' }));
  await waitFor(() => {
    expect(toastState.success).toHaveBeenCalledWith('Removed from favourites');
  });
});

test('row controls open the workbook once', async () => {
  renderFlag(true);
  expect(await screen.findByRole('button', { name: 'Actions for Outbound' })).toBeTruthy();
  fireEvent.click(screen.getByText('Ada Lovelace'));
  expect(routerState.push).toHaveBeenCalledTimes(1);
  expect(routerState.push).toHaveBeenCalledWith('/workbooks/wb1');
  routerState.push.mockClear();
  fireEvent.click(screen.getByRole('link', { name: 'Outbound' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select Outbound' }));
  expect(routerState.push).not.toHaveBeenCalled();
  // The row, the name link and the star already cover open, new tab and favourite.
  expect(screen.queryByText('Open')).toBeNull();
  expect(screen.queryByText('Open in new tab')).toBeNull();
  expect(screen.queryByText('Add to favourites')).toBeNull();
  fireEvent.click(screen.getByText('Copy link'));
  await waitFor(() => {
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/workbooks/wb1`);
  });
  expect(toastState.success).toHaveBeenCalledWith('Link copied');
});

test('hides Credit usage when billing is off', async () => {
  renderFlag(true);
  expect(await screen.findByRole('checkbox', { name: 'Select Outbound' })).toBeTruthy();
  expect(screen.queryByText('Credit usage')).toBeNull();
});

test('Credit usage in the row menu opens the usage dialog', async () => {
  billingState.on = true;
  renderFlag(true);
  expect(await screen.findByRole('checkbox', { name: 'Select Outbound' })).toBeTruthy();
  fireEvent.click(screen.getByText('Credit usage'));
  expect(await screen.findByText('No credits used in the last 30 days.')).toBeTruthy();
});

test('one delete uses deleteWorkbook and does not add a permission toast', async () => {
  markStep('w1', 'import', '/workbooks/wb1/table');
  renderFlag(true);
  expect(await screen.findByRole('checkbox', { name: 'Select Outbound' })).toBeTruthy();
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select Outbound' }));
  fireEvent.click(screen.getByText('Delete workbook'));
  const dialog = await screen.findByRole('dialog', { name: 'Delete the workbook Outbound?' });
  expect(
    within(dialog).getByText(
      'This deletes 2 tables for everyone in North. This cannot be undone.'
    )
  ).toBeTruthy();
  expect(
    within(dialog).getByText(
      'Credits already spent on it are not refunded. Export first if you want the data.'
    )
  ).toBeTruthy();
  apiState.deleteWorkbook.mockResolvedValueOnce({});
  const callsBefore = apiState.listWorkbooks.mock.calls.length;
  fireEvent.click(within(dialog).getByRole('button', { name: 'Delete workbook' }));
  await waitFor(() => {
    expect(apiState.deleteWorkbook).toHaveBeenCalledWith('wb1');
  });
  expect(apiState.deleteWorkbooks).not.toHaveBeenCalled();
  expect(toastState.success).toHaveBeenCalledWith('Workbook deleted');
  expect(readProgress('w1')).toEqual({ done: ['import'], dismissed: false });
  await waitFor(() => {
    expect(apiState.listWorkbooks.mock.calls.length).toBeGreaterThan(callsBefore);
  });
  expect(screen.getByRole('checkbox', { name: 'Select Outbound' }).getAttribute('aria-checked')).toBe(
    'false'
  );

  cleanup();
  toastState.error.mockReset();
  toastState.success.mockReset();
  renderFlag(true);
  expect(await screen.findByText('Delete workbook')).toBeTruthy();
  fireEvent.click(screen.getByText('Delete workbook'));
  const denied = await screen.findByRole('dialog', { name: 'Delete the workbook Outbound?' });
  markStep('w1', 'enrich', '/workbooks/wb1/other-table');
  apiState.deleteWorkbook.mockRejectedValueOnce({ status: 403, message: 'no' });
  fireEvent.click(within(denied).getByRole('button', { name: 'Delete workbook' }));
  await waitFor(() => {
    expect(apiState.deleteWorkbook).toHaveBeenCalled();
  });
  expect(toastState.error).not.toHaveBeenCalled();
  expect(toastState.success).not.toHaveBeenCalled();
  expect(readProgress('w1').href).toBe('/workbooks/wb1/other-table');
});

test.each([
  { destination: 'b', fails: false },
  { destination: 'c', fails: false },
  { destination: 'b', fails: true },
])('bulk delete clears only a successfully deleted checklist destination (%j)', async ({ destination, fails }) => {
  markStep('w1', 'import', `/workbooks/${destination}/table`);
  apiState.listWorkbooks.mockResolvedValue(
    pageOf(
      [
        row({ id: 'a', name: 'Alpha', tableCount: 1 }),
        row({ id: 'b', name: 'Beta', tableCount: 18420 }),
      ],
      2
    )
  );
  renderFlag(true);
  expect(await screen.findByRole('checkbox', { name: 'Select Alpha' })).toBeTruthy();
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select Alpha' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select Beta' }));
  fireEvent.click(screen.getByRole('button', { name: 'Delete 2 workbooks' }));
  const dialog = await screen.findByRole('dialog', { name: 'Delete 2 workbooks?' });
  expect(
    within(dialog).getByText('Alpha (1 table), Beta (18,420 tables). This cannot be undone.')
  ).toBeTruthy();
  expect(within(dialog).queryByText(/row/i)).toBeNull();
  expect(within(dialog).queryByText(/scheduler/i)).toBeNull();
  if (fails) apiState.deleteWorkbooks.mockRejectedValueOnce({ status: 403 });
  else apiState.deleteWorkbooks.mockResolvedValueOnce({});
  fireEvent.click(within(dialog).getByRole('button', { name: 'Delete 2 workbooks' }));
  await waitFor(() => {
    expect(apiState.deleteWorkbooks).toHaveBeenCalledWith(['a', 'b']);
  });
  expect(apiState.deleteWorkbook).not.toHaveBeenCalled();
  if (fails) expect(toastState.success).not.toHaveBeenCalled();
  else expect(toastState.success).toHaveBeenCalledWith('Deleted 2 workbooks');
  expect(readProgress('w1').href).toBe(destination === 'b' && !fails ? undefined : `/workbooks/${destination}/table`);
});

test('delete copy uses this workspace when the name is missing', async () => {
  sessionState.workspace = { id: 'w1', name: '', role: 'OWNER' };
  apiState.listWorkbooks.mockResolvedValue(pageOf([row({ tableCount: 1 })]));
  renderFlag(true);
  expect(await screen.findByText('Delete workbook')).toBeTruthy();
  fireEvent.click(screen.getByText('Delete workbook'));
  const dialog = await screen.findByRole('dialog', { name: 'Delete the workbook Outbound?' });
  expect(
    within(dialog).getByText(
      'This deletes 1 table for everyone in this workspace. This cannot be undone.'
    )
  ).toBeTruthy();
});

test('the About you modal never opens: sign-up asks those questions', async () => {
  sessionState.onboarded = false;
  renderFlag(true);
  await screen.findByRole('link', { name: 'Outbound' });
  expect(screen.queryByTestId('about-you')).toBeNull();
});

test('a same-page import link opens create once, preserves other URL state, and opens CSV import', async () => {
  window.history.replaceState(null, '', '/workbooks?keep=1#recent');
  const view = renderFlag(true);
  await screen.findByRole('link', { name: 'Outbound' });
  expect(screen.queryByRole('dialog', { name: 'New workbook' })).toBeNull();

  window.history.replaceState(null, '', '/workbooks?new=1&import=1&keep=1#recent');
  view.rerender(<V3Provider initial><WorkbooksPage /></V3Provider>);
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  expect(window.location.search).toBe('?keep=1');
  expect(window.location.hash).toBe('#recent');

  fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  view.rerender(<V3Provider initial><WorkbooksPage /></V3Provider>);
  expect(screen.queryByRole('dialog', { name: 'New workbook' })).toBeNull();

  window.history.replaceState(null, '', '/workbooks?new=1&import=1&keep=1#recent');
  view.rerender(<V3Provider initial><WorkbooksPage /></V3Provider>);
  const reopened = await screen.findByRole('dialog', { name: 'New workbook' });
  fireEvent.change(within(reopened).getByPlaceholderText('Q1 outbound'), {
    target: { value: 'Q1 list' },
  });
  apiState.createWorkbook.mockResolvedValue({ id: 'new1', tables: [{ id: 't1' }] });
  fireEvent.click(within(reopened).getByRole('button', { name: 'Create workbook' }));
  await waitFor(() => {
    expect(routerState.push).toHaveBeenCalledWith('/workbooks/new1/t1?guidedOpen=csv');
  });
  window.history.replaceState(null, '', '/');
});

test('without ?new=1 the dialog stays closed', async () => {
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  expect(screen.queryByRole('dialog', { name: 'New workbook' })).toBeNull();
  expect(routerState.replace).not.toHaveBeenCalled();
});

test('start cards render, and Find leads shows only with the backlog flag', async () => {
  const first = renderFlag(true);
  await screen.findByRole('link', { name: 'Outbound' });
  expect(screen.getByRole('button', { name: /Import a CSV/ })).toBeTruthy();
  expect(screen.getByRole('button', { name: /Blank workbook/ })).toBeTruthy();
  expect(screen.queryByRole('link', { name: /Find leads/ })).toBeNull();
  first.unmount();
  backlogState.on = true;
  renderFlag(true);
  const link = await screen.findByRole('link', { name: /Find leads/ });
  expect(link.getAttribute('href')).toBe('/find-leads');
});

test('the Import a CSV card creates a workbook and opens the guided import', async () => {
  apiState.createWorkbook.mockResolvedValue({ id: 'wb9', tables: [{ id: 't9' }] });
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: /Import a CSV/ }));
  await waitFor(() => {
    expect(routerState.push).toHaveBeenCalledWith('/workbooks/wb9/t9?guidedOpen=csv');
  });
});

test('Hide removes the start cards and remembers it', async () => {
  const first = renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: 'Hide' }));
  expect(screen.queryByRole('button', { name: /Blank workbook/ })).toBeNull();
  expect(localStorage.getItem('texau.workbooks.startCards.hidden')).toBe('1');
  first.unmount();
  renderFlag(true);
  await screen.findByRole('link', { name: 'Outbound' });
  expect(screen.queryByRole('button', { name: /Blank workbook/ })).toBeNull();
});

test('two fast clicks on a start card make one workbook', async () => {
  apiState.createWorkbook.mockReturnValue(new Promise(() => {}));
  renderFlag(true);
  const card = await screen.findByRole('button', { name: /Blank workbook/ });
  fireEvent.click(card);
  fireEvent.click(card);
  expect(apiState.createWorkbook).toHaveBeenCalledTimes(1);
});

test('a failed start-card create shows the error toast', async () => {
  apiState.createWorkbook.mockRejectedValue(new Error('boom'));
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: /Blank workbook/ }));
  await waitFor(() => expect(toastState.error).toHaveBeenCalledWith('Failed to create workbook'));
});

test('clicking a starter card clones its template and navigates to the new table', async () => {
  templateApiState.cloneTemplate.mockResolvedValue({
    workbook_id: 'wb-starter',
    table_instance_id: 'tbl-starter',
  });
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: /Find work emails/ }));
  await waitFor(() => {
    expect(templateApiState.cloneTemplate).toHaveBeenCalledWith(
      '019e0021-0000-7000-8000-000000000003',
      { workspaceId: 'w1', name: 'Work emails' }
    );
  });
  expect(routerState.push).toHaveBeenCalledWith('/workbooks/wb-starter/tbl-starter');
});

test('credits column shows only when billing is on', async () => {
  row();
  billingState.on = true;
  const on = renderFlag(true);
  expect(await screen.findByRole('columnheader', { name: 'Credits, 30 days' })).toBeTruthy();
  on.unmount();
  cleanup();
  billingState.on = false;
  renderFlag(true);
  expect(await screen.findByRole('heading', { level: 1, name: 'Workbooks' })).toBeTruthy();
  expect(screen.queryByRole('columnheader', { name: /Credits/ })).toBeNull();
});

function expectTintedCard(element: HTMLElement) {
  const classes = element.className.split(/\s+/);
  expect(classes).toContain('bg-card');
  expect(classes).toContain('border');
  expect(classes).toContain('rounded-lg');
  expect(element.className).toContain('motion-safe:hover:-translate-y-0.5');
  expect(element.className).toContain('duration-200');
  expect(element.querySelector('.size-8')).not.toBeNull();
}

test('start cards are white bordered cards with a tinted icon tile', async () => {
  backlogState.on = true;
  renderFlag(true);
  const csv = await screen.findByRole('button', { name: /Import a CSV/ });
  const blank = screen.getByRole('button', { name: /Blank workbook/ });
  const find = screen.getByRole('link', { name: /Find leads/ });
  for (const card of [csv, blank, find]) expectTintedCard(card);
  expect(csv.innerHTML).toContain('bg-soft-yellow/40');
  expect(find.innerHTML).toContain('bg-soft-pink/40');
  expect(blank.innerHTML).toContain('bg-soft-blue/40');
});

test('the empty list shows three tiles: find, enrich, AI', async () => {
  apiState.listWorkbooks.mockResolvedValue(pageOf([], 0));
  renderFlag(true);
  await screen.findByRole('heading', { name: 'No workbooks yet' });
  const find = screen.getByRole('button', { name: /Find work emails/ });
  const enrich = screen.getByRole('button', { name: /Enrich companies/ });
  const ai = screen.getByRole('button', { name: /Score leads with AI/ });
  for (const tile of [find, enrich, ai]) expectTintedCard(tile);
  expect(find.innerHTML).toContain('bg-soft-pink/40');
  expect(enrich.innerHTML).toContain('bg-soft-mint/40');
  expect(ai.innerHTML).toContain('bg-soft-lavender/40');
});

test('start cards keep their existing actions', async () => {
  backlogState.on = true;
  apiState.createWorkbook.mockResolvedValue({ id: 'wb9', tables: [{ id: 't9' }] });
  const csvPage = renderFlag(true);
  const csv = await screen.findByRole('button', { name: /Import a CSV/ });
  expect(csv.innerHTML).toContain('bg-soft-yellow/40');
  fireEvent.click(csv);
  await waitFor(() => {
    expect(routerState.push).toHaveBeenCalledWith('/workbooks/wb9/t9?guidedOpen=csv');
  });
  expect(screen.getByRole('link', { name: /Find leads/ }).getAttribute('href')).toBe('/find-leads');
  csvPage.unmount();
  cleanup();
  apiState.createWorkbook.mockResolvedValue({ id: 'wb8', tables: [{ id: 't8' }] });
  renderFlag(true);
  const blank = await screen.findByRole('button', { name: /Blank workbook/ });
  expect(blank.innerHTML).toContain('bg-soft-blue/40');
  fireEvent.click(blank);
  await waitFor(() => {
    expect(routerState.push).toHaveBeenCalledWith('/workbooks/wb8');
  });
});

test('Lead Search action on the workbook dashboard creates a workbook and navigates into lead-search', async () => {
  apiState.createWorkbook.mockResolvedValue({ id: 'wb-ls', tables: [{ id: 't-ls' }] });
  renderFlag(true);
  await screen.findByRole('link', { name: 'Outbound' });

  // Header button and start card both render
  const headerBtn = screen.getByRole('button', { name: 'Lead Search' });
  const startCard = screen.getByRole('button', { name: /Lead Search.*Find leads by title/i });
  expect(headerBtn).toBeTruthy();
  expect(startCard).toBeTruthy();

  fireEvent.click(startCard);
  await waitFor(() => {
    expect(apiState.createWorkbook).toHaveBeenCalledWith({ name: 'Lead Search', tableName: 'Leads' }, { createDefaults: false });
    expect(routerState.push).toHaveBeenCalledWith('/workbooks/wb-ls/t-ls?guidedOpen=lead-search');
  });
});

test('new workbook dialog defaults the name', async () => {
  apiState.createWorkbook.mockResolvedValue({ id: 'new1' });
  renderFlag(true);
  expect(await screen.findByRole('link', { name: 'Outbound' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'New workbook' }));
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  const name = within(dialog).getByLabelText('Name') as HTMLInputElement;
  expect(name.value).toBe('Untitled workbook');
  expect(name.selectionStart).toBe(0);
  expect(name.selectionEnd).toBe('Untitled workbook'.length);
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  await waitFor(() => {
    expect(apiState.createWorkbook).toHaveBeenCalledWith(
      { name: 'Untitled workbook', tableName: 'Table 1' },
      undefined
    );
  });
});

test('hidden quick actions can be shown again', async () => {
  memory.set('texau.workbooks.startCards.hidden', '1');
  renderFlag(true);
  await screen.findByRole('link', { name: 'Outbound' });
  expect(screen.queryByRole('button', { name: /Blank workbook/ })).toBeNull();
  const showBtn = screen.getByRole('button', { name: 'Show quick actions' });
  fireEvent.click(showBtn);
  expect(screen.getByRole('button', { name: /Blank workbook/ })).toBeTruthy();
  expect(screen.getByRole('button', { name: /Import a CSV/ })).toBeTruthy();
  expect(localStorage.getItem('texau.workbooks.startCards.hidden')).toBeNull();
});

test('import CSV without tableId shows an error', async () => {
  apiState.createWorkbook.mockResolvedValue({ id: 'wb9', tables: [] });
  renderFlag(true);
  fireEvent.click(await screen.findByRole('button', { name: /Import a CSV/ }));
  await waitFor(() => {
    expect(toastState.error).toHaveBeenCalled();
  });
  expect(routerState.push).not.toHaveBeenCalled();

  cleanup();
  toastState.error.mockReset();
  routerState.push.mockReset();
  window.history.replaceState(null, '', '/workbooks?new=1&import=1');
  renderFlag(true);
  const dialog = await screen.findByRole('dialog', { name: 'New workbook' });
  apiState.createWorkbook.mockResolvedValue({ id: 'wb10', tables: [] });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Create workbook' }));
  await waitFor(() => {
    expect(toastState.error).toHaveBeenCalled();
  });
  expect(routerState.push).not.toHaveBeenCalled();
  window.history.replaceState(null, '', '/');
});

test('favourites never shows the previous tab while loading and removes an unstarred row immediately', async () => {
  renderFlag(true);
  await screen.findByText('Outbound');
  apiState.listWorkbooks.mockResolvedValue(pageOf([row({ isFavorite: true })], 1));
  fireEvent.click(screen.getByRole('tab', { name: 'Favourites' }));
  expect(screen.queryByText('Outbound')).toBeNull();
  fireEvent.click(await screen.findByRole('button', { name: 'Remove Outbound from favourites' }));
  expect(screen.queryByText('Outbound')).toBeNull();
  await screen.findByText('No favourites yet');
});

test('reloads favourites after a failed removal', async () => {
  apiState.listWorkbooks.mockResolvedValue(pageOf([row({ isFavorite: true })], 1));
  apiState.toggleFavorite.mockRejectedValueOnce(new Error('offline'));
  renderFlag(true);
  await screen.findByText('Outbound');
  fireEvent.click(screen.getByRole('tab', { name: 'Favourites' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Remove Outbound from favourites' }));
  expect(screen.queryByText('Outbound')).toBeNull();
  expect(await screen.findByText('Outbound')).toBeTruthy();
});


test('[QA15] an older list cannot put a workbook back in Favourites during removal', async () => {
  const outbound = pageOf([row({ isFavorite: true })], 1);
  apiState.listWorkbooks.mockResolvedValue(outbound);
  let finishRemoval!: () => void;
  apiState.toggleFavorite.mockImplementationOnce(() => new Promise<void>((resolve) => { finishRemoval = resolve; }));
  renderFlag(true);
  await screen.findByText('Outbound');
  const favourites = screen.getByRole('tab', { name: 'Favourites' });
  fireEvent.click(favourites);
  fireEvent.click(await screen.findByRole('button', { name: 'Remove Outbound from favourites' }));
  expect(screen.queryByText('Outbound')).toBeNull();

  fireEvent.click(screen.getByRole('tab', { name: 'All' }));
  await screen.findByText('Outbound');
  fireEvent.click(favourites);
  await screen.findByText('No favourites yet');
  expect(screen.queryByText('Outbound')).toBeNull();

  apiState.listWorkbooks.mockResolvedValue(pageOf([], 0));
  finishRemoval();
  await waitFor(() => expect(toastState.success).toHaveBeenCalledWith('Removed from favourites'));
  expect(screen.queryByText('Outbound')).toBeNull();
});
