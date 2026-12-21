import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { useSSE } from './useSSE';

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
vi.mock('@/utils/workspace', () => ({ getWorkspaceFromStorage: () => 'ws1' }));
vi.mock('@/store/selectors', () => ({
  selectActiveWorkspaceOrganizationId: () => null,
}));
vi.mock('react-redux', () => ({ useSelector: () => null }));
vi.mock('@sentry/nextjs', () => ({ captureException: vi.fn() }));
// Math.random() of 1 puts every delay at its ceiling: 1 s, 2 s, 4 s ...
vi.spyOn(Math, 'random').mockReturnValue(1);

const fetchMock = vi.fn();

function closedStream() {
  return {
    ok: true,
    status: 200,
    body: {
      getReader: () => ({
        read: async () => ({ done: true, value: undefined }),
      }),
    },
  };
}

async function flush() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
}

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
  auth.getToken.mockResolvedValue('token');
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test('retries with a doubling delay while the connection keeps failing', async () => {
  fetchMock.mockRejectedValue(new Error('network down'));
  renderHook(() => useSSE('/tables/t1/subscribe', { autoConnect: true }));
  await flush();
  expect(fetchMock).toHaveBeenCalledTimes(1);

  await advance(999);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  await advance(1);
  expect(fetchMock).toHaveBeenCalledTimes(2);

  await advance(1999);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await advance(1);
  expect(fetchMock).toHaveBeenCalledTimes(3);
});

test('a connection that opens resets the delay to one second', async () => {
  fetchMock
    .mockRejectedValueOnce(new Error('network down'))
    .mockRejectedValueOnce(new Error('network down'))
    .mockResolvedValueOnce(closedStream())
    .mockRejectedValue(new Error('network down'));
  renderHook(() => useSSE('/tables/t1/subscribe', { autoConnect: true }));
  await flush();
  await advance(1000);
  await advance(2000);
  expect(fetchMock).toHaveBeenCalledTimes(3);

  // The stream opened and closed, so the next retry waits 1 s, not 4 s.
  await advance(999);
  expect(fetchMock).toHaveBeenCalledTimes(3);
  await advance(1);
  expect(fetchMock).toHaveBeenCalledTimes(4);
});

test('a 401 ends the session and does not retry', async () => {
  fetchMock.mockResolvedValue({ ok: false, status: 401, statusText: 'Unauthorized' });
  const { result } = renderHook(() =>
    useSSE('/tables/t1/subscribe', { autoConnect: true })
  );
  await flush();
  expect(expireLocalSession).toHaveBeenCalledTimes(1);
  expect(result.current.connectionState).toBe('error');

  await advance(120_000);
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

test('outside local sign-in a 401 is retried with backoff', async () => {
  provider.name = 'clerk';
  fetchMock.mockResolvedValue({ ok: false, status: 401, statusText: 'Unauthorized' });
  renderHook(() => useSSE('/tables/t1/subscribe', { autoConnect: true }));
  await flush();
  expect(fetchMock).toHaveBeenCalledTimes(1);

  await advance(1000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(expireLocalSession).not.toHaveBeenCalled();
});


test('changing tables while the old token is pending opens only the new stream', async () => {
  let finishOldToken!: (token: string) => void;
  auth.getToken.mockImplementationOnce(() => new Promise<string>((resolve) => {
    finishOldToken = resolve;
  }));
  fetchMock.mockResolvedValue(closedStream());
  const { rerender } = renderHook(
    ({ tableId }) => useSSE(`/tables/${tableId}/subscribe`, { autoConnect: true }),
    { initialProps: { tableId: 'old' } },
  );
  rerender({ tableId: 'new' });
  await flush();
  finishOldToken('token');
  await flush();

  expect(fetchMock).toHaveBeenCalledTimes(1);
  expect(fetchMock.mock.calls[0][0]).toBe('http://localhost:8080/api/v1/tables/new/subscribe');
});
