import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { AuthGuard } from './AuthGuard';

const push = vi.hoisted(() => vi.fn());
const path = vi.hoisted(() => ({ value: '/workbooks' }));
const get = vi.hoisted(() => vi.fn());
vi.mock('@/services/apiClient', () => ({ createApiClient: () => ({ get }) }));
const v3State = vi.hoisted(() => ({ on: false }));
const flags = vi.hoisted(() => ({ local: false, emailEnabled: false }));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useCapabilities: () => flags }));
vi.mock('@/lib/edition', () => ({ authProvider: () => flags.local ? 'local' : 'clerk' }));
const userState = vi.hoisted(() => ({
  user: {
    currentUser: { id: 'u1', emailVerified: true },
    isAuthenticated: true,
    isLoading: false,
    workspaces: [] as unknown[],
    availableWorkspaces: [] as unknown[],
  },
}));

vi.mock('next/navigation', () => ({
  usePathname: () => path.value,
  useRouter: () => ({ push, replace: push }),
}));
vi.mock('next/image', () => ({ default: () => null }));
vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({ getToken: async () => 'jwt' }),
  SignOutButton: ({ children }: { children?: unknown }) => children,
}));
vi.mock('react-redux', () => ({
  useSelector: (select: (s: unknown) => unknown) => select({ ...userState }),
}));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => v3State.on }));
vi.mock('./TexAuLoader', () => ({ default: () => <div>Loading</div> }));
vi.mock('./BdayLoader', () => ({ default: () => null }));

beforeEach(() => {
  push.mockClear();
  path.value = '/workbooks';
  get.mockReset().mockResolvedValue({ data: { data: [] } });
  // A new object each time: the selectors remember the last one.
  userState.user = { ...userState.user, availableWorkspaces: [] };
  flags.local = false;
  flags.emailEnabled = false;
  userState.user.currentUser.emailVerified = true;
  window.history.replaceState(null, '', '/');
});
afterEach(cleanup);

test('with no workspace and v3 off, the guard shows the recovery screen', () => {
  v3State.on = false;
  render(<AuthGuard>app</AuthGuard>);
  expect(screen.getByText('No Workspace Available')).toBeTruthy();
  expect(push).not.toHaveBeenCalled();
});

test('with no workspace, no invites and v3 on, the guard sends the user to create one', async () => {
  v3State.on = true;
  render(<AuthGuard>app</AuthGuard>);
  expect(screen.queryByText('No Workspace Available')).toBeNull();
  await waitFor(() => expect(push).toHaveBeenCalledWith('/create-workspace?signup=1'));
  expect(get.mock.calls[0][0]).toBe('/users/invites');
  expect(push).toHaveBeenCalledTimes(1);
});

test('an invited user with no workspace goes to choose one', async () => {
  v3State.on = true;
  get.mockResolvedValue({ data: { data: [{ id: 'inv_1' }] } });
  render(<AuthGuard>app</AuthGuard>);
  await waitFor(() => expect(push).toHaveBeenCalledWith('/select-workspace'));
  expect(push).toHaveBeenCalledTimes(1);
});

test('when the invites cannot be read, the user still gets a screen with both ways on', async () => {
  v3State.on = true;
  get.mockRejectedValue({ status: 403 });
  render(<AuthGuard>app</AuthGuard>);
  await waitFor(() => expect(push).toHaveBeenCalledWith('/select-workspace'));
});

test('a rerender during the invite check does not lose the redirect', async () => {
  v3State.on = true;
  const { rerender } = render(<AuthGuard>app</AuthGuard>);
  userState.user = {
    ...userState.user,
    currentUser: { ...userState.user.currentUser },
  };
  rerender(<AuthGuard>app</AuthGuard>);
  await waitFor(() => expect(push).toHaveBeenCalledTimes(1));
});

test.each([true, false])('create-workspace stays open while a workspace can be joined (v3 %s)', (on) => {
  v3State.on = on;
  path.value = '/create-workspace';
  userState.user.availableWorkspaces = [{ id: 'w9', orgId: 'o1' }];
  render(<AuthGuard>app</AuthGuard>);
  expect(screen.getByText('app')).toBeTruthy();
  expect(push).not.toHaveBeenCalled();
});

test('other pages still send a user with a joinable workspace to choose', () => {
  v3State.on = true;
  userState.user.availableWorkspaces = [{ id: 'w9', orgId: 'o1' }];
  render(<AuthGuard>app</AuthGuard>);
  expect(push).toHaveBeenCalledWith('/select-workspace');
  expect(get).not.toHaveBeenCalled();
});

test('self-host goes straight to create', () => {
  v3State.on = true;
  flags.local = true;
  render(<AuthGuard>app</AuthGuard>);
  expect(push).toHaveBeenCalledWith('/create-workspace');
  expect(get).not.toHaveBeenCalled();
});

test.each([
  ['/landing', '/verify-email'],
  [
    '/landing?next=%2Fworkbooks%2Fw1%2Ft1%3Fview%3Dgrid%26row%3D3',
    '/verify-email?next=%2Fworkbooks%2Fw1%2Ft1%3Fview%3Dgrid%26row%3D3',
  ],
])('email verification on landing preserves explicit destinations and the default setup route', (path, expected) => {
  flags.local = true;
  flags.emailEnabled = true;
  userState.user.currentUser.emailVerified = false;
  window.history.replaceState(null, '', path);

  render(<AuthGuard>app</AuthGuard>);

  expect(push).toHaveBeenCalledWith(expected);
});

test('email verification preserves the current protected destination', () => {
  flags.local = true;
  flags.emailEnabled = true;
  userState.user.currentUser.emailVerified = false;
  window.history.replaceState(null, '', '/workbooks/w1/t1?view=grid#row-3');

  render(<AuthGuard>app</AuthGuard>);

  expect(push).toHaveBeenCalledWith('/verify-email?next=%2Fworkbooks%2Fw1%2Ft1%3Fview%3Dgrid%23row-3');
  expect(screen.queryByText('app')).toBeNull();
});
