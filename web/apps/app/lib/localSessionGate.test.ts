import { expect, test, vi } from 'vitest';
import { localSessionGate, sessionClearHref } from './localSessionGate';

const API = 'http://backend.test/api/v1';

test('no cookie shows the form and does not call the backend', async () => {
  const fetchImpl = vi.fn<typeof fetch>();
  await expect(
    localSessionGate({
      userId: null,
      token: null,
      apiBase: API,
      fetchImpl,
    })
  ).resolves.toBe('form');
  expect(fetchImpl).not.toHaveBeenCalled();
});

test('an accepted token may redirect', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(
    new Response('{}', { status: 200 })
  );
  await expect(
    localSessionGate({
      userId: 'u1',
      token: 'tok',
      apiBase: API,
      fetchImpl,
    })
  ).resolves.toBe('redirect');
});

test('a rejected token clears the cookies instead of redirecting', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(
    new Response('no', { status: 401 })
  );
  await expect(
    localSessionGate({
      userId: 'u1',
      token: 'stale',
      apiBase: API,
      fetchImpl,
    })
  ).resolves.toBe('clear');
  expect(sessionClearHref('/sign-in?redirect_url=%2Fworkbooks')).toBe(
    '/api/auth/clear?next=%2Fsign-in%3Fredirect_url%3D%252Fworkbooks'
  );
});
