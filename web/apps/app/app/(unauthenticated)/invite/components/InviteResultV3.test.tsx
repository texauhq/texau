import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { InviteResultV3 } from './InviteResultV3';

const state = vi.hoisted(() => ({
  query: '',
  signedIn: true,
  lookup: null as unknown,
  replace: vi.fn(),
}));

vi.mock('next/navigation', () => ({
  useSearchParams: () => new URLSearchParams(state.query),
  useRouter: () => ({ replace: state.replace, push: vi.fn() }),
}));
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => (
    <a href={href}>{children}</a>
  ),
}));
vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    isLoaded: true,
    isSignedIn: state.signedIn,
    getToken: async () => 'session',
  }),
}));
vi.mock('@/services/apiClient', () => ({ createApiClient: vi.fn() }));
vi.mock('@/services/membersApi', () => ({
  getInviteByToken: async () => state.lookup,
}));
vi.mock('@/lib/edition', () => ({ isHosted: () => true }));
const setWorkspace = vi.hoisted(() => vi.fn());
vi.mock('@/utils/workspace', () => ({ setWorkspaceInStorage: setWorkspace }));

afterEach(() => {
  cleanup();
  state.replace.mockClear();
});

const declined = {
  token: 'd1',
  role: 'member',
  inviter: 'Ana',
  workspaceName: 'Acme',
  memberCount: 3,
  expiresAt: '2026-12-31',
  status: 'declined',
};

test('no token goes to the invite page', async () => {
  state.query = 'workspace=Acme&sender=Ana%20Ruiz';
  render(<InviteResultV3 kind="accept" />);
  await vi.waitFor(() => expect(state.replace).toHaveBeenCalledWith('/invite'));
  expect(screen.queryByRole('heading', { name: /You joined/ })).toBeNull();
});

test('an email decline link confirms on the invite page first', async () => {
  state.query = 'inviteId=i9';
  state.lookup = { ...declined, token: 'i9', status: 'pending' };
  render(<InviteResultV3 kind="decline" />);
  await vi.waitFor(() =>
    expect(state.replace).toHaveBeenCalledWith('/invite?token=i9')
  );
});

test('decline signed out offers sign in', async () => {
  state.query = 'token=d1';
  state.lookup = declined;
  state.signedIn = false;
  render(<InviteResultV3 kind="decline" />);
  expect(
    await screen.findByRole('heading', { name: 'You declined the invite' })
  ).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')
  ).toBe('/sign-in');
  state.signedIn = true;
});

test('decline signed in goes to the workspaces', async () => {
  state.query = 'token=d1';
  state.lookup = declined;
  render(<InviteResultV3 kind="decline" />);
  expect(
    (
      await screen.findByRole('link', { name: 'Go to your workspaces' })
    ).getAttribute('href')
  ).toBe('/select-workspace');
  expect(
    screen.getByRole('button', { name: 'Create your own workspace' })
  ).toBeTruthy();
});

test('an expired invite on the accept page goes back to the invite', async () => {
  state.query = 'token=d1';
  state.lookup = { ...declined, status: 'expired' };
  render(<InviteResultV3 kind="accept" />);
  await vi.waitFor(() =>
    expect(state.replace).toHaveBeenCalledWith('/invite?token=d1')
  );
});

test('a token uses the invite lookup', async () => {
  state.query = 'token=t1';
  state.lookup = {
    token: 't1',
    role: 'member',
    inviter: 'Marcus Bell',
    workspaceName: 'Bluefin Labs',
    memberCount: 3,
    expiresAt: '2026-12-31',
    status: 'accepted',
  };
  render(<InviteResultV3 kind="accept" />);
  expect(
    await screen.findByRole('heading', { name: 'You joined Bluefin Labs' })
  ).toBeTruthy();
  expect(screen.getByText(/Marcus Bell sees you/)).toBeTruthy();
});

test('a token for an unanswered invite goes back to the invite', async () => {
  state.query = 'token=t2';
  state.lookup = {
    ...(state.lookup as object),
    token: 't2',
    status: 'pending',
  };
  render(<InviteResultV3 kind="accept" />);
  await vi.waitFor(() =>
    expect(state.replace).toHaveBeenCalledWith('/invite?token=t2')
  );
});

test('Open switches to the joined workspace', async () => {
  state.query = 'token=t3';
  state.lookup = {
    ...declined,
    token: 't3',
    workspaceId: 'ws_9',
    status: 'accepted',
  };
  render(<InviteResultV3 kind="accept" />);
  const open = await screen.findByRole('link', { name: 'Open Acme' });
  open.addEventListener('click', (e) => e.preventDefault());
  fireEvent.click(open);
  expect(setWorkspace).toHaveBeenCalledWith('ws_9');
  expect(open.getAttribute('href')).toBe('/workbooks');
});
