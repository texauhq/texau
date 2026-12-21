import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { V3Provider } from '@/providers/V3Provider';
import SelectWorkspacePage from '../page';
import { SelectWorkspaceV3, roleWord } from './SelectWorkspaceV3';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const client = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
const storage = vi.hoisted(() => ({
  setWorkspaceInStorage: vi.fn(),
  getWorkspaceFromStorage: vi.fn(),
}));
const accept = vi.hoisted(() => vi.fn());
const ensureAccount = vi.hoisted(() => vi.fn());
vi.mock('@/lib/ensureAccount', () => ({ ensureAccount }));
const toast = vi.hoisted(() => vi.fn());
const push = vi.hoisted(() => vi.fn());

vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    isLoaded: true,
    isSignedIn: true,
    getToken: async () => 'jwt',
  }),
  useUser: () => ({
    user: { primaryEmailAddress: { emailAddress: 'sam@acme.io' } },
  }),
  SignOutButton: ({ children }: { children?: ReactNode }) => <>{children}</>,
}));

const search = vi.hoisted(() => ({ value: '' }));
vi.mock('next/navigation', () => ({
  useRouter: () => ({ push }),
  useSearchParams: () => new URLSearchParams(search.value),
}));
vi.mock('@/env', () => ({ env: { NEXT_PUBLIC_API_URL: 'http://api.test' } }));
vi.mock('@/services/apiClient', () => ({ createApiClient: () => client }));
vi.mock('@/services/membersApi', () => ({ acceptInvite: accept }));
vi.mock('@/utils/workspace', () => storage);
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));

// Radix dialogs load a second React copy under vitest; a plain stub is enough here.
vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  );
  return {
    Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
      open ? <div role="dialog">{children}</div> : null,
    DialogContent: Pass,
    DialogHeader: Pass,
    DialogFooter: Pass,
    DialogTitle: ({ children }: { children?: ReactNode }) => (
      <h2>{children}</h2>
    ),
    DialogDescription: Pass,
  };
});

const me = {
  message: 'ok',
  data: {
    Workspace: [
      { id: 'ws_7', name: 'Northwind', memberCount: 3 },
      { id: 'ws_8', name: 'Solo', lastOpened: null },
    ],
  },
};

const invites = {
  data: [
    {
      id: 'inv_2',
      workspaceId: 'ws_9',
      role: 'ADMIN',
      workspace: { id: 'ws_9', name: 'Globex' },
      inviter: { firstName: 'Avery', lastName: 'Lee' },
    },
  ],
};

function route(url: string) {
  if (url === '/users/me') {
    return Promise.resolve({ data: me, status: 200 });
  }
  return Promise.resolve({ data: invites, status: 200 });
}

beforeEach(() => {
  for (const fn of [
    client.get,
    client.post,
    storage.setWorkspaceInStorage,
    storage.getWorkspaceFromStorage,
    accept,
    toast,
    push,
  ]) {
    fn.mockReset();
  }
  search.value = '';
  ensureAccount.mockReset().mockResolvedValue(ok);
  storage.getWorkspaceFromStorage.mockReturnValue('ws_7');
  client.get.mockImplementation(route);
  // Most tests cover the shared page; the hosted sign-up call has its own test.
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
});

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
});

const ok = { ok: true, pendingInvites: 0, joinableWorkspaces: 0 };
type Lists = { mine?: unknown[]; joinable?: unknown[]; invited?: unknown[] };

function hosted({ mine = [], joinable = [], invited = [] }: Lists = {}) {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  client.get.mockImplementation((url: string) =>
    Promise.resolve({
      data:
        url === '/users/me'
          ? { data: { Workspace: mine, availableWorkspaces: joinable } }
          : { data: invited },
    })
  );
}

const colleagues = [
  { id: 'ws_5', name: 'Acme', orgId: 'o1' },
  { id: 'ws_6', name: 'Acme EMEA', orgId: 'o1' },
];
const headings = () =>
  screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);

test('hosted: sets the account up before loading workspaces', async () => {
  hosted({ mine: me.data.Workspace });
  let finish: (value: typeof ok) => void = () => undefined;
  ensureAccount.mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    })
  );
  render(<SelectWorkspaceV3 />);
  await Promise.resolve();
  expect(client.get).not.toHaveBeenCalled();
  finish(ok);
  expect(await screen.findByText('Northwind')).toBeTruthy();
  expect(ensureAccount).toHaveBeenCalledTimes(1);
});

test('hosted: sections come in order', async () => {
  hosted({
    mine: me.data.Workspace,
    joinable: colleagues,
    invited: invites.data,
  });
  render(<SelectWorkspaceV3 />);
  await screen.findByText('Northwind');
  await screen.findByText('Globex');
  expect(headings()).toEqual([
    'Invites waiting1',
    'Your team on TexAu',
    'Your workspaces',
    'New workspace',
  ]);
});

test('hosted: sections with nothing in them are hidden', async () => {
  hosted({ joinable: colleagues });
  render(<SelectWorkspaceV3 />);
  await screen.findByText('Acme');
  expect(headings()).toEqual(['Your team on TexAu', 'New workspace']);
  expect(
    screen.getByText(
      "You join as a Viewer. You can't create or import until an owner changes your role."
    )
  ).toBeTruthy();
  const join = screen.getAllByRole('button', { name: /^Join/ })[0];
  const own = screen.getByRole('link', { name: 'Create your own workspace' });
  expect(own.getAttribute('href')).toBe('/create-workspace?signup=1');
  expect(own.className).toBe(join.className);
});

test('hosted: with nothing at all the empty state stays', async () => {
  hosted();
  render(<SelectWorkspaceV3 />);
  expect(
    await screen.findByText('You are not in a workspace yet')
  ).toBeTruthy();
  expect(screen.queryByText('Invites waiting')).toBeNull();
  // Sign-up may still make a workspace before the next screen: name that one, do not add a second.
  fireEvent.click(screen.getByRole('button', { name: 'New workspace' }));
  expect(
    screen.getByText('A new workspace starts empty, with no members.')
  ).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Name'), {
    target: { value: 'Acme' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Create' }));
  expect(push).toHaveBeenCalledWith('/create-workspace?signup=1&name=Acme');
});

test('hosted: joining opens the workbooks of that workspace', async () => {
  hosted({ joinable: colleagues });
  client.post.mockResolvedValue({ data: { message: 'ok' } });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(
    await screen.findByRole('button', { name: 'Join Acme EMEA' })
  );
  await vi.waitFor(() =>
    expect(storage.setWorkspaceInStorage).toHaveBeenCalledWith('ws_6')
  );
  expect(client.post).toHaveBeenCalledWith('/workspaces/ws_6/join');
  expect(sessionStorage.getItem('v3_flash_toast')).toBe('You joined Acme EMEA');
  sessionStorage.clear();
});

test.each(['MEMBER_LIMIT_REACHED', 'FORBIDDEN'])(
  'hosted: a join refused with %s offers the way on',
  async (code) => {
    hosted({ joinable: colleagues });
    client.post.mockRejectedValue({ status: 403, code });
    render(<SelectWorkspaceV3 />);
    fireEvent.click(await screen.findByRole('button', { name: 'Join Acme' }));
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('You could not join Acme');
    expect(alert.textContent).toContain(
      'It may have no free seat. Create your own workspace, or ask an admin to invite you.'
    );
    expect(storage.setWorkspaceInStorage).not.toHaveBeenCalled();
    expect(
      screen.getByRole('button', { name: 'Join Acme' }).hasAttribute('disabled')
    ).toBe(false);
  }
);

test('hosted: a join that gets no answer does not claim the workspace is full', async () => {
  hosted({ joinable: colleagues });
  client.post.mockRejectedValue({ status: 503 });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Join Acme' }));
  expect(await screen.findByText('You did not join Acme yet')).toBeTruthy();
  expect(screen.queryByText(/no free seat/)).toBeNull();
});

test('hosted: a join that worked although its answer was lost goes on', async () => {
  hosted({ joinable: colleagues });
  client.post.mockImplementation(() => {
    hosted({ mine: [{ id: 'ws_5', name: 'Acme', role: 'VIEWER' }] });
    return Promise.reject({ status: 0 });
  });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Join Acme' }));
  await vi.waitFor(() =>
    expect(storage.setWorkspaceInStorage).toHaveBeenCalledWith('ws_5')
  );
  expect(screen.queryByText('You did not join Acme yet')).toBeNull();
  sessionStorage.clear();
});

test('hosted: the goal goes on to the own workspace', async () => {
  search.value = 'goal=search';
  hosted({ joinable: colleagues });
  render(<SelectWorkspaceV3 />);
  const own = await screen.findByRole('link', {
    name: 'Create your own workspace',
  });
  expect(own.getAttribute('href')).toBe(
    '/create-workspace?signup=1&goal=search'
  );
  fireEvent.click(screen.getByRole('button', { name: 'New workspace' }));
  fireEvent.change(screen.getByLabelText('Name'), {
    target: { value: 'Acme' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Create' }));
  expect(push).toHaveBeenCalledWith(
    '/create-workspace?signup=1&goal=search&name=Acme'
  );
});

test('hosted: failed invites do not point at a section that is hidden', async () => {
  hosted();
  const lists = client.get.getMockImplementation();
  client.get.mockImplementation((url: string) =>
    url === '/users/invites' ? Promise.reject(new Error('500')) : lists?.(url)
  );
  render(<SelectWorkspaceV3 />);
  expect(await screen.findByText('Invites did not load')).toBeTruthy();
  expect(
    await screen.findByRole('heading', { name: 'New workspace' })
  ).toBeTruthy();
  expect(screen.queryByText(/Your workspaces/)).toBeNull();
});

test('hosted: an invite to a full workspace says so', async () => {
  hosted({ invited: invites.data });
  accept.mockRejectedValue({ status: 403, code: 'MEMBER_LIMIT_REACHED' });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept' }));
  const alert = await screen.findByRole('alert');
  expect(alert.textContent).toContain('Globex is full');
  expect(alert.textContent).toContain(
    'Ask Avery Lee to free a seat, or create your own workspace.'
  );
  expect(
    screen
      .getByRole('link', { name: 'Create your own workspace' })
      .getAttribute('href')
  ).toBe('/create-workspace?signup=1');
});

test.each([
  ['disposable', 'This email address cannot be used', 'Sign out'],
  ['not_verified', 'Verify your email first', 'Try again'],
  ['already_registered', 'This email already has an account', 'Sign out'],
])(
  'hosted: account failure %s stops here with a way on',
  async (reason, title, button) => {
    hosted();
    ensureAccount.mockResolvedValue({ ok: false, reason });
    render(<SelectWorkspaceV3 />);
    expect((await screen.findByRole('alert')).textContent).toContain(title);
    expect(screen.getByRole('button', { name: button })).toBeTruthy();
    expect(client.get).not.toHaveBeenCalled();
    expect(screen.queryByRole('heading', { level: 2 })).toBeNull();
  }
);

test('hosted: a temporary account failure can be repeated', async () => {
  hosted({ mine: me.data.Workspace });
  const working = client.get.getMockImplementation();
  client.get.mockRejectedValue({ status: 401 });
  ensureAccount.mockResolvedValueOnce({ ok: false, reason: 'temporary' });
  render(<SelectWorkspaceV3 />);
  const alert = await screen.findByRole('alert');
  expect(alert.textContent).toContain('We could not set up your account yet');
  expect(alert.textContent).toContain(
    'Nothing is lost. Try again in a moment.'
  );
  client.get.mockImplementation(working as never);
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Northwind')).toBeTruthy();
  expect(ensureAccount).toHaveBeenCalledTimes(2);
});

test('hosted: a user who already has an account keeps working when sign-up is down', async () => {
  hosted({ mine: me.data.Workspace });
  ensureAccount.mockResolvedValue({ ok: false, reason: 'temporary' });
  render(<SelectWorkspaceV3 />);
  expect(await screen.findByText('Northwind')).toBeTruthy();
  expect(screen.queryByRole('alert')).toBeNull();
});

test('role words', () => {
  expect(roleWord('ADMIN')).toBe('Admin');
  expect(roleWord('member')).toBe('Member');
  expect(roleWord(undefined)).toBe('Member');
});

test('lists workspaces in a table and invites with the role in words', async () => {
  render(<SelectWorkspaceV3 />);
  expect(await screen.findByText('Northwind')).toBeTruthy();
  expect(screen.getByRole('columnheader', { name: 'Your role' })).toBeTruthy();
  expect(screen.getByText('3')).toBeTruthy();
  expect(screen.getByText('Current')).toBeTruthy();
  expect(screen.getByText('Now')).toBeTruthy();
  expect(await screen.findByText('Globex')).toBeTruthy();
  expect(screen.getByText('Avery Lee invited you as Admin.')).toBeTruthy();
  expect(screen.getByText(/Signed in as sam@acme.io/)).toBeTruthy();
});

test('the self-hosted selection route opens and stores the selected workspace', async () => {
  render(<V3Provider initial><SelectWorkspacePage /></V3Provider>);
  fireEvent.click(await screen.findByRole('button', { name: 'Open Solo' }));
  expect(storage.setWorkspaceInStorage).toHaveBeenCalledWith('ws_8');
});

test('a failed workspace load keeps the invites and offers Try again', async () => {
  client.get.mockImplementation((url: string) =>
    url === '/users/me' ? Promise.reject(new Error('503')) : route(url)
  );
  render(<SelectWorkspaceV3 />);
  expect(await screen.findByText('Workspaces did not load')).toBeTruthy();
  expect(await screen.findByText('Globex')).toBeTruthy();
  client.get.mockImplementation(route);
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Northwind')).toBeTruthy();
});

test('a failed invites load keeps the workspaces', async () => {
  client.get.mockImplementation((url: string) =>
    url === '/users/invites' ? Promise.reject(new Error('500')) : route(url)
  );
  render(<SelectWorkspaceV3 />);
  expect(await screen.findByText('Invites did not load')).toBeTruthy();
  expect(await screen.findByText('Northwind')).toBeTruthy();
});

test('no workspaces and no invites shows the empty states', async () => {
  client.get.mockImplementation((url: string) =>
    Promise.resolve({
      data: url === '/users/me' ? { data: { Workspace: [] } } : { data: [] },
    })
  );
  render(<SelectWorkspaceV3 />);
  expect(
    await screen.findByText('You are not in a workspace yet')
  ).toBeTruthy();
  expect(screen.getByText(/No invites waiting\./)).toBeTruthy();
});

test('accept joins and opens the workspace', async () => {
  accept.mockResolvedValue({ success: true, message: '' });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept' }));
  await vi.waitFor(() =>
    expect(storage.setWorkspaceInStorage).toHaveBeenCalledWith('ws_9')
  );
  expect(accept).toHaveBeenCalledWith(client, 'ws_9', 'inv_2');
  // The reload drops a live toast, so it is stored for the shell to show.
  expect(sessionStorage.getItem('v3_flash_toast')).toBe('You joined Globex');
  sessionStorage.clear();
});

test('decline confirms in a dialog, then toasts with Undo', async () => {
  client.post.mockResolvedValueOnce({
    data: { ok: true, undoToken: 'undo_2' },
  });
  client.post.mockResolvedValueOnce({ data: { ok: true } });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  expect(screen.getByText('Decline the invite to Globex?')).toBeTruthy();
  expect(client.post).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Decline invite' }));
  await vi.waitFor(() => expect(toast).toHaveBeenCalled());
  expect(client.post).toHaveBeenCalledWith(
    '/workspaces/ws_9/invites/inv_2/decline'
  );
  expect(screen.queryByText('Globex')).toBeNull();
  const [message, options] = toast.mock.calls[0];
  expect(message).toBe('Declined the Globex invite');
  options.action.onClick();
  await vi.waitFor(() =>
    expect(client.post).toHaveBeenCalledWith('/invites/undo', {
      undoToken: 'undo_2',
    })
  );
});

test('a decline without an undo token has no Undo', async () => {
  client.post.mockResolvedValueOnce({ data: { ok: true, undoToken: null } });
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  fireEvent.click(screen.getByRole('button', { name: 'Decline invite' }));
  await vi.waitFor(() => expect(toast).toHaveBeenCalled());
  expect(toast.mock.calls[0][1].action).toBeUndefined();
});

test('a failed decline keeps the invite and says so', async () => {
  client.post.mockRejectedValue(new Error('500'));
  render(<SelectWorkspaceV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  fireEvent.click(screen.getByRole('button', { name: 'Decline invite' }));
  expect(
    await screen.findByText('Could not decline the Globex invite')
  ).toBeTruthy();
  expect(screen.getAllByText('Globex').length).toBeGreaterThan(0);
});

test('New workspace asks for a name, then opens create-workspace', async () => {
  render(<SelectWorkspaceV3 />);
  await screen.findByText('Northwind');
  fireEvent.click(screen.getByRole('button', { name: 'New workspace' }));
  fireEvent.click(screen.getByRole('button', { name: 'Create' }));
  expect(screen.getByText('Name the workspace.')).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Name'), {
    target: { value: 'Acme EMEA' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Create' }));
  expect(push).toHaveBeenCalledWith(
    '/create-workspace?existing=1&name=Acme%20EMEA'
  );
});
