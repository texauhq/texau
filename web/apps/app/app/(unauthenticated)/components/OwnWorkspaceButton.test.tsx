import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { OwnWorkspaceButton } from './OwnWorkspaceButton';

const push = vi.hoisted(() => vi.fn());
const get = vi.hoisted(() => vi.fn());
const auth = vi.hoisted(() => ({ isSignedIn: true }));
vi.mock('next/navigation', () => ({ useRouter: () => ({ push }) }));
vi.mock('@/services/apiClient', () => ({ createApiClient: () => ({ get }) }));
vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    isSignedIn: auth.isSignedIn,
    getToken: async () => 'jwt',
  }),
}));

const NAME = { name: 'Create your own workspace' };

beforeEach(() => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  push.mockReset();
  get.mockReset();
  auth.isSignedIn = true;
});
afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
});

// signup=1 opens the rename form, so it is only for someone with no workspace to rename.
test.each([
  ['owns one', [{ role: 'OWNER' }], '/create-workspace?existing=1'],
  [
    'owns several',
    [{ role: 'OWNER' }, { role: 'OWNER' }],
    '/create-workspace?existing=1',
  ],
  ['only joined', [{ role: 'VIEWER' }], '/create-workspace?existing=1'],
  ['none', [], '/create-workspace?signup=1'],
])('a user who %s', async (_name, Workspace, href) => {
  get.mockResolvedValue({ data: { data: { Workspace } } });
  render(<OwnWorkspaceButton />);
  fireEvent.click(screen.getByRole('button', NAME));
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith(href));
  expect(get.mock.calls[0][0]).toBe('/users/me');
});

// What sign-up makes for a new user before they have seen it.
const madeAgo = (ms: number) => {
  const hex = (Date.now() - ms).toString(16).padStart(12, '0');
  return `${hex.slice(0, 8)}-${hex.slice(8)}-7000-8000-000000000000`;
};
const HOUR = 3_600_000;
const automatic = {
  id: madeAgo(48 * HOUR),
  name: "Ann's Workspace",
  role: 'OWNER',
  memberCount: 1,
  lastOpened: null,
};

test.each([
  ['untouched', false, [automatic], 'signup=1'],
  ['of an onboarded user', true, [automatic], 'existing=1'],
  // About you sets isOnboarded before the naming step.
  ['made an hour ago', true, [{ ...automatic, id: madeAgo(HOUR) }], 'signup=1'],
  ['with the fallback name', true, [{ ...automatic, id: madeAgo(HOUR), name: 'My workspace' }], 'signup=1'],
  ['that has its own name', true, [{ ...automatic, id: madeAgo(HOUR), name: 'Brightwater' }], 'existing=1'],
  ['made an hour ago and opened', true, [{ ...automatic, id: madeAgo(HOUR), lastOpened: '2026-12-01T09:00:00Z' }], 'existing=1'],
  ['without a known age', true, [{ ...automatic, id: '0b1f6d1c-6c1e-4b1c-9a55-2f1f6f0f0a11' }], 'existing=1'],
  [
    'that was opened',
    false,
    [{ ...automatic, lastOpened: '2026-12-01T09:00:00Z' }],
    'existing=1',
  ],
  ['with a team', false, [{ ...automatic, memberCount: 2 }], 'existing=1'],
  ['of someone else', false, [{ ...automatic, role: 'ADMIN' }], 'existing=1'],
  ['next to another', false, [automatic, automatic], 'existing=1'],
])(
  'an automatic workspace %s',
  async (_name, isOnboarded, Workspace, query) => {
    get.mockResolvedValue({ data: { data: { isOnboarded, Workspace } } });
    render(<OwnWorkspaceButton />);
    fireEvent.click(screen.getByRole('button', NAME));
    await vi.waitFor(() =>
      expect(push).toHaveBeenCalledWith(`/create-workspace?${query}`)
    );
  }
);

test('a user with no account yet has no workspace', async () => {
  get.mockRejectedValue({ status: 401, message: 'User not found' });
  render(<OwnWorkspaceButton />);
  fireEvent.click(screen.getByRole('button', NAME));
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith('/create-workspace?signup=1')
  );
});

test('when the workspaces do not load, Choose a workspace takes over', async () => {
  get.mockRejectedValue({ status: 403 });
  render(<OwnWorkspaceButton />);
  fireEvent.click(screen.getByRole('button', NAME));
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith('/select-workspace')
  );
});

test('signed out and self-host show nothing', () => {
  auth.isSignedIn = false;
  const { container, unmount } = render(<OwnWorkspaceButton />);
  expect(container.innerHTML).toBe('');
  unmount();
  auth.isSignedIn = true;
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  expect(render(<OwnWorkspaceButton />).container.innerHTML).toBe('');
});
