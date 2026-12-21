import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { InviteLookup } from '@/services/membersApi';
import { InviteV3 } from './InviteV3';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const search = vi.hoisted(() => ({ value: 'token=tok_1' }));
const auth = vi.hoisted(() => ({ isSignedIn: true, signOut: vi.fn() }));
const capabilities = vi.hoisted(() => ({ allowSignup: true }));
const client = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
const api = vi.hoisted(() => ({ lookup: vi.fn(), accept: vi.fn() }));
const push = vi.hoisted(() => vi.fn());
const ensureAccount = vi.hoisted(() => vi.fn());
vi.mock('@/lib/ensureAccount', async (original) => ({
  ...(await original<typeof import('@/lib/ensureAccount')>()),
  ensureAccount,
}));
const toast = vi.hoisted(() => vi.fn());
const store = vi.hoisted(() => vi.fn());

vi.mock('next/navigation', () => ({
  useSearchParams: () => new URLSearchParams(search.value),
  useRouter: () => ({ push }),
}));

vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    isLoaded: true,
    isSignedIn: auth.isSignedIn,
    getToken: async () => 'jwt',
  }),
  useAuthClient: () => ({ signOut: auth.signOut }),
  SignOutButton: ({ children }: { children?: ReactNode }) => <>{children}</>,
  useUser: () => ({
    user: { primaryEmailAddress: { emailAddress: 'sam@acme.io' } },
  }),
}));

vi.mock('@/providers/CapabilitiesProvider', () => ({ useCapabilities: () => capabilities }));

vi.mock('@/services/apiClient', () => ({
  createApiClient: () => client,
}));

vi.mock('@/services/membersApi', () => ({
  getInviteByToken: api.lookup,
  acceptInvite: api.accept,
}));

vi.mock('@/utils/workspace', () => ({ setWorkspaceInStorage: store }));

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

const invite: InviteLookup = {
  token: 'tok_1',
  role: 'member',
  inviter: 'Avery',
  workspaceName: 'Acme',
  memberCount: 4,
  expiresAt: '2026-12-04T10:00:00Z',
  status: 'pending',
};

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-12-01T09:00:00Z'));
  search.value = 'token=tok_1';
  auth.isSignedIn = true;
  capabilities.allowSignup = true;
  auth.signOut.mockReset().mockResolvedValue(undefined);
  for (const fn of [
    client.get,
    client.post,
    api.lookup,
    api.accept,
    push,
    toast,
    store,
  ]) {
    fn.mockReset();
  }
  ensureAccount.mockReset().mockResolvedValue({ ok: true, pendingInvites: 1, joinableWorkspaces: 0 });
  api.lookup.mockResolvedValue(invite);
  client.get.mockResolvedValue({
    data: { message: '', data: [{ id: 'tok_1', workspaceId: 'ws_9' }] },
  });
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.useRealTimers();
  cleanup();
});

const OWN = { name: 'Create your own workspace' };

test('accept sets the account up first', async () => {
  const order: string[] = [];
  ensureAccount.mockImplementation(async () => {
    order.push('account');
    return { ok: true, pendingInvites: 1, joinableWorkspaces: 0 };
  });
  api.accept.mockImplementation(async () => {
    order.push('accept');
  });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept and open' }));
  await vi.waitFor(() => expect(order).toEqual(['account', 'accept']));
});

test('an account that cannot be made says why and does not accept', async () => {
  ensureAccount.mockResolvedValue({ ok: false, reason: 'disposable' });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept and open' }));
  expect(await screen.findByText('This email address cannot be used')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Sign out' })).toBeTruthy();
  expect(api.accept).not.toHaveBeenCalled();
});

test('Try again after a failed account repeats the decline, not an accept', async () => {
  ensureAccount.mockResolvedValueOnce({ ok: false, reason: 'temporary' });
  client.post.mockResolvedValue({ data: { ok: true, undoToken: null } });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  fireEvent.click(screen.getByRole('button', { name: 'Decline invite' }));
  await screen.findByText('We could not set up your account yet');
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/invite/decline?token=tok_1'));
  expect(api.accept).not.toHaveBeenCalled();
});

test('a full workspace says so and offers an own workspace', async () => {
  api.accept.mockRejectedValueOnce({ status: 403, code: 'MEMBER_LIMIT_REACHED' });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept and open' }));
  const alert = await screen.findByRole('alert');
  expect(alert.textContent).toContain('Acme is full');
  expect(alert.textContent).toContain('Ask Avery to free a seat, or create your own workspace.');
  expect(screen.getByRole('button', OWN)).toBeTruthy();
});

test.each(['expired', 'declined'] as const)('a signed-in user with a %s invite can make an own workspace', async (status) => {
  api.lookup.mockResolvedValue({ ...invite, status });
  render(<InviteV3 />);
  client.get.mockResolvedValue({ data: { data: { Workspace: [{ id: 'ws_1', role: 'OWNER' }] } } });
  fireEvent.click(await screen.findByRole('button', OWN));
  // A live workspace must never open in the rename form.
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/create-workspace?existing=1'));
  cleanup();
  auth.isSignedIn = false;
  render(<InviteV3 />);
  expect(await screen.findByRole('link', { name: 'Sign in' })).toBeTruthy();
  expect(screen.queryByRole('button', OWN)).toBeNull();
});

test('the wrong account can make an own workspace', async () => {
  api.accept.mockRejectedValueOnce({ status: 403, code: 'EMAIL_MISMATCH' });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept and open' }));
  expect(await screen.findByRole('button', OWN)).toBeTruthy();
});

test('self-host invites offer no own workspace', async () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  api.lookup.mockResolvedValue({ ...invite, status: 'expired' });
  render(<InviteV3 />);
  expect(await screen.findByText('This invite expired')).toBeTruthy();
  expect(screen.queryByRole('button', OWN)).toBeNull();
});

test('shows the invite with the role in words and no raw token', async () => {
  render(<InviteV3 />);
  expect(
    await screen.findByRole('heading', { name: 'Join Acme' })
  ).toBeTruthy();
  expect(api.lookup).toHaveBeenCalledWith('tok_1', 'jwt');
  expect(screen.getByText('Acme, 4 members')).toBeTruthy();
  expect(screen.getByText(/^Member\. You can build/)).toBeTruthy();
  expect(screen.getByText('4 Dec')).toBeTruthy();
  expect(screen.getByText('sam@acme.io')).toBeTruthy();
  expect(screen.queryByText('tok_1')).toBeNull();
});

test('an email link with inviteId looks the invite up', async () => {
  search.value = 'sender=Sam&workspace=Acme&inviteId=inv_7';
  render(<InviteV3 />);
  expect(
    await screen.findByRole('heading', { name: 'Join Acme' })
  ).toBeTruthy();
  expect(api.lookup).toHaveBeenCalledWith('inv_7', 'jwt');
});

test('a workspace name without a token is not an invite', () => {
  search.value = 'workspace=Acme&sender=Avery';
  render(<InviteV3 />);
  expect(screen.getByText('This invite link is not valid')).toBeTruthy();
  expect(api.lookup).not.toHaveBeenCalled();
});

test('an unknown token is not valid', async () => {
  api.lookup.mockResolvedValue(null);
  render(<InviteV3 />);
  expect(await screen.findByText('This invite link is not valid')).toBeTruthy();
});

test('a failed lookup shows an error with Try again', async () => {
  api.lookup.mockRejectedValueOnce(new Error('500'));
  render(<InviteV3 />);
  expect(await screen.findByText('The invite did not load')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(
    await screen.findByRole('heading', { name: 'Join Acme' })
  ).toBeTruthy();
});

test('an expired invitation offers sign-in without the unavailable return link', async () => {
  auth.isSignedIn = false;
  api.lookup.mockResolvedValue({ ...invite, status: 'expired' });
  render(<InviteV3 />);
  expect((await screen.findByRole('link', { name: 'Sign in' })).getAttribute('href')).toBe('/sign-in');
});

test('a signed-out visitor sees the invite and sign in or sign up links', async () => {
  auth.isSignedIn = false;
  render(<InviteV3 />);
  expect(await screen.findByText('Avery invited you as Member.')).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')
  ).toBe('/sign-in?redirect_url=%2Finvite%3Ftoken%3Dtok_1');
  expect(screen.getByRole('link', { name: 'Create account' })).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Accept and open' })).toBeNull();
});

test('a signed-out invite keeps sign in and hides signup when signup is closed', async () => {
  auth.isSignedIn = false;
  capabilities.allowSignup = false;
  render(<InviteV3 />);
  expect(await screen.findByRole('link', { name: 'Sign in' })).toBeTruthy();
  expect(screen.queryByRole('link', { name: 'Create account' })).toBeNull();
});

test('an invite that expires during acceptance shows the expired screen', async () => {
  api.accept.mockRejectedValueOnce({ status: 410, code: 'INVITE_EXPIRED' });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept and open' }));
  expect(await screen.findByText('This invite expired')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
});

test('expired, accepted and declined invites have no actions on the invite', async () => {
  api.lookup.mockResolvedValue({ ...invite, status: 'expired' });
  render(<InviteV3 />);
  expect(await screen.findByText('This invite expired')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Decline' })).toBeNull();
  cleanup();

  api.lookup.mockResolvedValue({
    ...invite,
    status: 'accepted',
    workspaceId: 'ws_9',
  });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Open Acme' }));
  expect(store).toHaveBeenCalledWith('ws_9');
  expect(push).toHaveBeenCalledWith('/workbooks');
  cleanup();

  api.lookup.mockResolvedValue({ ...invite, status: 'declined' });
  render(<InviteV3 />);
  expect(await screen.findByText('You declined this invite')).toBeTruthy();
});

test('accept finds the workspace, joins, and opens the result page', async () => {
  api.accept.mockResolvedValue({ success: true, message: '' });
  render(<InviteV3 />);
  fireEvent.click(
    await screen.findByRole('button', { name: 'Accept and open' })
  );
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith('/invite/accept?token=tok_1')
  );
  expect(api.accept).toHaveBeenCalledWith(client, 'ws_9', 'tok_1');
  expect(store).toHaveBeenCalledWith('ws_9');
});

test.each(['accept', 'decline'] as const)('QA29 %s offers an account switch on an email mismatch', async (action) => {
  const mismatch = { status: 403, code: 'EMAIL_MISMATCH', message: 'Private receiver@example.test' };
  (action === 'accept' ? api.accept : client.post).mockRejectedValueOnce(mismatch);
  render(<InviteV3 />);

  if (action === 'accept') {
    fireEvent.click(await screen.findByRole('button', { name: 'Accept and open' }));
  } else {
    fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: /^Decline/ }));
  }

  expect(await screen.findByText('Sign in with the account that received this invitation.')).toBeTruthy();
  expect(screen.queryByText(/receiver@example.test|sam@acme.io/)).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Switch account' }));
  expect(auth.signOut).toHaveBeenCalledWith({ redirectUrl: '/sign-in?redirect_url=%2Finvite%3Ftoken%3Dtok_1' });
  expect(push).not.toHaveBeenCalled();
  expect(store).not.toHaveBeenCalled();
});

test('a failed accept keeps the invite and offers Try again', async () => {
  api.accept.mockRejectedValue(new Error('500'));
  render(<InviteV3 />);
  fireEvent.click(
    await screen.findByRole('button', { name: 'Accept and open' })
  );
  expect(await screen.findByText('You did not join yet')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
  expect(push).not.toHaveBeenCalled();
});

test('decline confirms, then toasts with Undo and opens the result page', async () => {
  client.post.mockResolvedValue({ data: { ok: true, undoToken: 'undo_1' } });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  fireEvent.click(
    await screen.findByRole('button', { name: 'Decline invite' })
  );
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith('/invite/decline?token=tok_1')
  );
  expect(client.post).toHaveBeenCalledWith(
    '/workspaces/ws_9/invites/tok_1/decline'
  );
  const [message, options] = toast.mock.calls[0];
  expect(message).toBe('Declined the Acme invite');
  options.action.onClick();
  expect(client.post).toHaveBeenCalledWith('/invites/undo', {
    undoToken: 'undo_1',
  });
});

test('a decline without an undo token has no Undo action', async () => {
  api.lookup.mockResolvedValue({ ...invite, workspaceId: 'ws_2' });
  client.post.mockResolvedValue({ data: { ok: true, undoToken: null } });
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  fireEvent.click(
    await screen.findByRole('button', { name: 'Decline invite' })
  );
  await vi.waitFor(() => expect(toast).toHaveBeenCalled());
  expect(client.get).not.toHaveBeenCalled();
  expect(toast.mock.calls[0][1].action).toBeUndefined();
});

test('a failed decline shows the error and keeps the invite', async () => {
  client.post.mockRejectedValue(new Error('500'));
  render(<InviteV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Decline' }));
  fireEvent.click(
    await screen.findByRole('button', { name: 'Decline invite' })
  );
  expect(
    await screen.findByText('Could not decline the Acme invite')
  ).toBeTruthy();
  expect(push).not.toHaveBeenCalled();
});
