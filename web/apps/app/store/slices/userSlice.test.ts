import { configureStore } from '@reduxjs/toolkit';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { fetchUser, refreshUserData, userSlice } from './userSlice';

const get = vi.hoisted(() => vi.fn());
const ensureAccount = vi.hoisted(() => vi.fn());
vi.mock('../../services/apiClient', () => ({
  createApiClient: () => ({ get }),
}));
vi.mock('@/lib/ensureAccount', () => ({ ensureAccount }));

const missing = {
  status: 401,
  code: 'UNAUTHORIZED',
  message: 'User not found',
};
const me = {
  data: { message: 'ok', data: { id: 'u1', Workspace: [{ id: 'w1' }] } },
};
const makeStore = () =>
  configureStore({ reducer: { user: userSlice.reducer } });

beforeEach(() => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  get.mockReset().mockResolvedValue(me);
  ensureAccount
    .mockReset()
    .mockResolvedValue({ ok: true, pendingInvites: 0, joinableWorkspaces: 0 });
  window.history.replaceState(null, '', '/workbooks');
});
afterEach(() => vi.unstubAllEnvs());

test.each([
  ['fetchUser', fetchUser],
  ['refreshUserData', refreshUserData],
])(
  '%s makes the missing account once and reloads once',
  async (_name, thunk) => {
    get.mockRejectedValueOnce(missing);
    const store = makeStore();
    await store.dispatch(thunk('jwt')).unwrap();
    expect(ensureAccount).toHaveBeenCalledTimes(1);
    await expect(ensureAccount.mock.calls[0][0]()).resolves.toBe('jwt');
    expect(get).toHaveBeenCalledTimes(2);
    expect(store.getState().user.workspaces).toEqual([{ id: 'w1' }]);
    expect(store.getState().user.error).toBeNull();
  }
);

test.each([
  ['fetchUser', fetchUser],
  ['refreshUserData', refreshUserData],
])(
  '%s gives an error and stays on the page when the repair does not help',
  async (_name, thunk) => {
    get.mockRejectedValue(missing);
    const store = makeStore();
    await store.dispatch(thunk('jwt'));
    expect(ensureAccount).toHaveBeenCalledTimes(1);
    expect(get).toHaveBeenCalledTimes(2);
    expect(store.getState().user.error).toBe('User not found');
    expect(window.location.pathname).toBe('/workbooks');
  }
);

test('a failed repair does not reload', async () => {
  get.mockRejectedValue(missing);
  ensureAccount.mockResolvedValue({ ok: false, reason: 'disposable' });
  const store = makeStore();
  await store.dispatch(fetchUser('jwt'));
  expect(get).toHaveBeenCalledTimes(1);
  expect(store.getState().user.error).toBe('User not found');
  expect(store.getState().user.accountFailure).toBe('disposable');
  get.mockResolvedValue(me);
  await store.dispatch(fetchUser('jwt'));
  expect(store.getState().user.accountFailure).toBeNull();
});

test('another 401 is not repaired', async () => {
  get.mockRejectedValue({ ...missing, message: 'Invalid or expired token' });
  const store = makeStore();
  await store.dispatch(refreshUserData('jwt'));
  expect(ensureAccount).not.toHaveBeenCalled();
  expect(store.getState().user.error).toBe('Invalid or expired token');
});

test('self-host does not repair: its session has ended', async () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  get.mockRejectedValue(missing);
  await makeStore().dispatch(fetchUser('jwt'));
  expect(ensureAccount).not.toHaveBeenCalled();
  expect(get).toHaveBeenCalledTimes(1);
});
