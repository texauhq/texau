import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import InviteAcceptPage from './accept/page';
import InviteDeclinePage from './decline/page';
import InvitePage from './page';

// The v2 invite pages, shown while the v3 flag is off.
const search = vi.hoisted(() => ({ value: '' }));
const router = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }));
const ensureAccount = vi.hoisted(() => vi.fn());
const getToken = vi.hoisted(() => async () => 'jwt');
const user = vi.hoisted(() => ({ firstName: 'Sam', lastName: 'Lee' }));

vi.mock('@/env', () => ({ env: { NEXT_PUBLIC_API_URL: 'http://api.test' } }));
vi.mock('@/lib/ensureAccount', () => ({ ensureAccount }));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => false }));
vi.mock('./v3/InviteV3', () => ({ InviteV3: () => null }));
vi.mock('./components/InviteLanding', () => ({ InviteLanding: () => null }));
vi.mock('./components/InviteResultV3', () => ({ InviteResultV3: () => null }));
vi.mock('next/navigation', () => ({
  useRouter: () => router,
  useSearchParams: () => new URLSearchParams(search.value),
}));
vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({ isLoaded: true, isSignedIn: true, getToken }),
  useUser: () => ({ user }),
  SignOutButton: ({ children }: { children?: ReactNode }) => <>{children}</>,
}));

const fetchMock = vi.fn();
const invite = (id: string, workspaceId: string) => ({
  id,
  workspaceId,
  role: 'MEMBER',
  workspace: { id: workspaceId, name: 'Acme' },
  inviter: { firstName: 'Avery', lastName: 'Lee' },
});

beforeEach(() => {
  router.push.mockReset();
  router.replace.mockReset();
  ensureAccount
    .mockReset()
    .mockResolvedValue({ ok: true, pendingInvites: 2, joinableWorkspaces: 0 });
  fetchMock
    .mockReset()
    .mockImplementation(async () =>
      Response.json({
        data: [invite('inv_1', 'ws_1'), invite('inv_2', 'ws_2')],
      })
    );
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test('accept takes the invite with the id, not the first with the name', async () => {
  search.value = 'inviteId=inv_2';
  render(<InviteAcceptPage />);
  fireEvent.click(await screen.findByRole('button', { name: 'Accept & Join' }));
  await vi.waitFor(() =>
    expect(fetchMock).toHaveBeenCalledWith(
      'http://api.test/workspaces/ws_2/invites/inv_2/accept',
      expect.objectContaining({ method: 'POST' })
    )
  );
  expect(ensureAccount).toHaveBeenCalledTimes(1);
});

test('accept without an id goes to the list of invites', async () => {
  search.value = 'workspace=Acme&sender=Avery';
  render(<InviteAcceptPage />);
  await vi.waitFor(() =>
    expect(router.replace).toHaveBeenCalledWith('/select-workspace')
  );
});

test.each([
  ['accept', InviteAcceptPage],
  ['decline', InviteDeclinePage],
])(
  '%s: an invite that is gone offers an own workspace',
  async (_name, Page) => {
    search.value = 'inviteId=inv_9';
    render(<Page />);
    fireEvent.click(
      await screen.findByRole('button', { name: 'Create your own workspace' })
    );
    expect(router.push).toHaveBeenCalledWith('/select-workspace');
  }
);

test.each([
  ['accept', InviteAcceptPage],
  ['decline', InviteDeclinePage],
])('%s: an account that cannot be made says why', async (_name, Page) => {
  search.value = 'inviteId=inv_1';
  ensureAccount.mockResolvedValue({ ok: false, reason: 'already_registered' });
  render(<Page />);
  expect(
    await screen.findByText('This email already has an account')
  ).toBeTruthy();
  expect(fetchMock).not.toHaveBeenCalled();
});

test('the invite link carries only the id to the accept page', async () => {
  search.value = 'sender=Avery&workspace=Acme&inviteId=inv_2';
  render(<InvitePage />);
  await vi.waitFor(() =>
    expect(router.replace).toHaveBeenCalledWith('/invite/accept?inviteId=inv_2')
  );
});

test('a decline link without an id says so instead of loading forever', async () => {
  search.value = '';
  render(<InviteDeclinePage />);
  expect(await screen.findByText('Invalid Link')).toBeTruthy();
});
