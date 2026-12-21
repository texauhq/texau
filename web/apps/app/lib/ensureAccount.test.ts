import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ensureAccount, withRetry } from './ensureAccount';

const post = vi.hoisted(() => vi.fn());
vi.mock('@/services/apiClient', () => ({ createApiClient: () => ({ post }) }));

const getToken = async () => 'jwt';
const created = {
  data: { data: { pendingInvites: 2, joinableWorkspaces: 1 } },
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  post.mockReset().mockResolvedValue(created);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
});

test('sends the token and names, and returns the two counts', async () => {
  await expect(
    ensureAccount(getToken, { firstName: 'Ann', lastName: null })
  ).resolves.toEqual({ ok: true, pendingInvites: 2, joinableWorkspaces: 1 });
  expect(post).toHaveBeenCalledTimes(1);
  expect(post.mock.calls[0].slice(0, 2)).toEqual([
    '/auth/clerk',
    { token: 'jwt', firstName: 'Ann', lastName: '' },
  ]);
});

test('calls at the same time share one request; a later call asks again', async () => {
  const [a, b] = await Promise.all([
    ensureAccount(getToken),
    ensureAccount(getToken),
  ]);
  expect(a).toEqual(b);
  expect(post).toHaveBeenCalledTimes(1);
  await ensureAccount(getToken);
  expect(post).toHaveBeenCalledTimes(2);
});

const jwtOf = (sub: string) => `h.${btoa(JSON.stringify({ sub }))}.s`;

test('another user in the same tab gets their own request', async () => {
  const [a, b] = await Promise.all([
    ensureAccount(async () => jwtOf('user_a')),
    ensureAccount(async () => jwtOf('user_b')),
  ]);
  expect([a.ok, b.ok]).toEqual([true, true]);
  expect(post.mock.calls.map(([, body]) => body.token)).toEqual([
    jwtOf('user_a'),
    jwtOf('user_b'),
  ]);
});

test('a retry never sends the next user with the names of the one before', async () => {
  post.mockRejectedValueOnce({ status: 503 });
  let user = 'user_a';
  const result = ensureAccount(async () => jwtOf(user), { firstName: 'Ann' });
  await vi.advanceTimersByTimeAsync(100);
  user = 'user_b';
  await vi.advanceTimersByTimeAsync(2000);
  await expect(result).resolves.toEqual({ ok: false, reason: 'temporary' });
  expect(post).toHaveBeenCalledTimes(1);
});

test('retries 503 after 500 ms and 1500 ms, then succeeds', async () => {
  post
    .mockRejectedValueOnce({ status: 503 })
    .mockRejectedValueOnce({ status: 503 });
  const result = ensureAccount(getToken);
  await vi.advanceTimersByTimeAsync(499);
  expect(post).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1);
  expect(post).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(1499);
  expect(post).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(1);
  await expect(result).resolves.toMatchObject({ ok: true });
  expect(post).toHaveBeenCalledTimes(3);
});

test('gives up after three tries, and the failure is not cached', async () => {
  post.mockRejectedValue({ status: 0, message: 'Failed to fetch' });
  const result = ensureAccount(getToken);
  await vi.advanceTimersByTimeAsync(2000);
  await expect(result).resolves.toEqual({ ok: false, reason: 'temporary' });
  expect(post).toHaveBeenCalledTimes(3);
  post.mockResolvedValue(created);
  await expect(ensureAccount(getToken)).resolves.toMatchObject({ ok: true });
});

test.each([
  [403, 'EMAIL_NOT_VERIFIED', '', 'not_verified'],
  [403, 'DISPOSABLE_EMAIL', '', 'disposable'],
  // The server text says "already exists", but this is not the old API's answer.
  [
    409,
    'EMAIL_ALREADY_REGISTERED',
    'An account with this email already exists. Sign in the way you did before.',
    'already_registered',
  ],
  [401, 'ACCOUNT_INACTIVE', 'This account is not active.', 'inactive'],
  [400, undefined, 'Bad request', 'temporary'],
])('%s %s is not retried', async (status, code, message, reason) => {
  post.mockRejectedValue({ status, code, message });
  await expect(ensureAccount(getToken)).resolves.toEqual({ ok: false, reason });
  expect(post).toHaveBeenCalledTimes(1);
});

test('an expired token is sent again with a fresh one', async () => {
  post.mockRejectedValueOnce({ status: 401, code: 'UNAUTHORIZED' });
  const tokens = ['old', 'old', 'new'];
  const result = ensureAccount(async () => tokens.shift() ?? 'new');
  await vi.advanceTimersByTimeAsync(500);
  await expect(result).resolves.toMatchObject({ ok: true });
  expect(post.mock.calls.map(([, body]) => body.token)).toEqual(['old', 'new']);
});

test('a token that stays refused is temporary, not an inactive account', async () => {
  post.mockRejectedValue({ status: 401, code: 'UNAUTHORIZED' });
  const result = ensureAccount(getToken);
  await vi.advanceTimersByTimeAsync(2000);
  await expect(result).resolves.toEqual({ ok: false, reason: 'temporary' });
  expect(post).toHaveBeenCalledTimes(3);
});

test('waits for a token that is not ready yet, and never sends an empty one', async () => {
  const tokens = [null, 'jwt', null, 'jwt'];
  const result = ensureAccount(async () => tokens.shift() ?? null);
  await vi.advanceTimersByTimeAsync(1000);
  await expect(result).resolves.toMatchObject({ ok: true });
  expect(post.mock.calls.map(([, body]) => body.token)).toEqual(['jwt']);
});

test('the old API answer "already exists" counts as an account', async () => {
  post.mockRejectedValue({
    status: 409,
    code: 'CONFLICT',
    message: 'user with email a@b.co already exists',
  });
  await expect(ensureAccount(getToken)).resolves.toEqual({
    ok: true,
    pendingInvites: 0,
    joinableWorkspaces: 0,
  });
});

test('self-host sends nothing', async () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  await expect(ensureAccount(getToken)).resolves.toEqual({
    ok: true,
    pendingInvites: 0,
    joinableWorkspaces: 0,
  });
  expect(post).not.toHaveBeenCalled();
});

test('a try that never answers ends after 10 seconds and is repeated', async () => {
  const signals: AbortSignal[] = [];
  const run = vi.fn((signal: AbortSignal) => {
    signals.push(signal);
    return signals.length === 1
      ? new Promise<string>(() => undefined)
      : Promise.resolve('done');
  });
  const result = withRetry(run);
  await vi.advanceTimersByTimeAsync(10_500);
  await expect(result).resolves.toBe('done');
  expect(signals[0].aborted).toBe(true);
  expect(signals[1].aborted).toBe(false);
});

test('withRetry repeats 429 but not 404', async () => {
  const limited = vi
    .fn()
    .mockRejectedValueOnce({ status: 429 })
    .mockResolvedValue('ok');
  const result = withRetry(limited);
  await vi.advanceTimersByTimeAsync(500);
  await expect(result).resolves.toBe('ok');
  const missing = vi.fn().mockRejectedValue({ status: 404 });
  await expect(withRetry(missing)).rejects.toEqual({ status: 404 });
  expect(missing).toHaveBeenCalledTimes(1);
});
