import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { useNotificationSSE } from './useNotificationSSE';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const auth = vi.hoisted(() => ({
  getToken: vi.fn(),
  isAuthReady: true,
  isSignedIn: true,
}));
const expireLocalSession = vi.hoisted(() => vi.fn());

vi.mock('@repo/auth/client', () => ({ useStableAuth: () => auth }));
vi.mock('@/env', () => ({
  env: { NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1' },
}));
const provider = vi.hoisted(() => ({ name: 'local' }));
vi.mock('@/lib/edition', () => ({ authProvider: () => provider.name }));
vi.mock('@/services/sessionExpiry', () => ({ expireLocalSession }));
vi.spyOn(Math, 'random').mockReturnValue(1);

const fetchMock = vi.fn();

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

beforeEach(() => {
  provider.name = 'local';
  vi.useFakeTimers();
  fetchMock.mockReset();
  expireLocalSession.mockReset();
  auth.getToken.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test('connects once the token arrives instead of giving up', async () => {
  auth.getToken.mockResolvedValueOnce(null).mockResolvedValue('token');
  fetchMock.mockResolvedValue({ ok: false, status: 500 });
  renderHook(() => useNotificationSSE());
  await advance(0);
  expect(fetchMock).not.toHaveBeenCalled();

  await advance(1000);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  expect(fetchMock.mock.calls[0][0]).toContain('/notifications/subscribe');
});

test('backs off while the server keeps failing', async () => {
  auth.getToken.mockResolvedValue('token');
  fetchMock.mockResolvedValue({ ok: false, status: 500 });
  renderHook(() => useNotificationSSE());
  await advance(0);
  expect(fetchMock).toHaveBeenCalledTimes(1);

  await advance(1000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await advance(1999);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await advance(1);
  expect(fetchMock).toHaveBeenCalledTimes(3);
});

test('a 401 ends the session and does not retry', async () => {
  auth.getToken.mockResolvedValue('token');
  fetchMock.mockResolvedValue({ ok: false, status: 401 });
  renderHook(() => useNotificationSSE());
  await advance(0);
  expect(expireLocalSession).toHaveBeenCalledTimes(1);

  await advance(120_000);
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

test('outside local sign-in a 401 is retried with backoff', async () => {
  provider.name = 'clerk';
  auth.getToken.mockResolvedValue('token');
  fetchMock.mockResolvedValue({ ok: false, status: 401 });
  renderHook(() => useNotificationSSE());
  await advance(0);
  expect(fetchMock).toHaveBeenCalledTimes(1);

  await advance(1000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(expireLocalSession).not.toHaveBeenCalled();
});
