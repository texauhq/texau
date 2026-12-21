import { stampPeerAddress } from '@repo/auth/local/peer';
import { encodeUser } from '@repo/auth/local/session';
import { expect, test, vi } from 'vitest';
import { createChangePasswordHandler } from './handler';

const user = { id: 'u1', email: 'a@b.co', name: 'Ada Lovelace' };
const cookie = `tx_session=old-token; tx_user=${encodeURIComponent(encodeUser(user))}`;
const secureCookie = `__Host-tx_session=old-token; __Host-tx_user=${encodeUser(user)}`;

function post(headers: Record<string, string> = { cookie }) {
  return new Request('http://localhost:3000/api/auth/change-password', {
    method: 'POST',
    headers: { host: 'localhost:3000', 'content-type': 'application/json', ...headers },
    body: JSON.stringify({ currentPassword: 'old-pass-1', newPassword: 'new-pass-22' }),
  });
}

function handlerFor(response: Response | Error) {
  const fetchImpl = vi.fn(async () => {
    if (response instanceof Error) {
      throw response;
    }
    return response;
  });
  const handler = createChangePasswordHandler({
    apiBase: () => 'http://api.local/api/v1',
    fetchImpl: fetchImpl as unknown as typeof fetch,
  });
  return { handler, fetchImpl };
}

test('stores the returned token in the session cookies', async () => {
  const { handler, fetchImpl } = handlerFor(
    Response.json({ ok: true, token: 'new-token', expiresAt: 4_102_444_800 })
  );
  const res = await handler(post());
  expect(await res.json()).toEqual({ ok: true, sessionReplaced: true });
  expect(res.cookies.get('tx_session')?.value).toBe('new-token');
  expect(res.cookies.get('tx_user')?.value).toBe(encodeUser(user));
  const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
  expect(url).toBe('http://api.local/api/v1/auth/change-password');
  expect((init.headers as Record<string, string>).authorization).toBe('Bearer old-token');
});

test('keeps the cookies when an older backend returns no token', async () => {
  const { handler } = handlerFor(Response.json({ ok: true }));
  const res = await handler(post());
  expect(await res.json()).toEqual({ ok: true, sessionReplaced: false });
  expect(res.cookies.get('tx_session')).toBeUndefined();
});

test('passes the backend error code through and sets no cookie', async () => {
  const { handler } = handlerFor(
    Response.json({ error: 'wrong', code: 'INVALID_CREDENTIALS' }, { status: 401 })
  );
  const res = await handler(post());
  expect(res.status).toBe(401);
  expect((await res.json()).code).toBe('INVALID_CREDENTIALS');
  expect(res.cookies.get('tx_session')).toBeUndefined();
});

test('rejects a signed-out request, a foreign origin and an unreachable backend', async () => {
  const signedOut = handlerFor(Response.json({ ok: true }));
  expect((await signedOut.handler(post({}))).status).toBe(401);
  expect(signedOut.fetchImpl).not.toHaveBeenCalled();
  expect((await signedOut.handler(post({ cookie, origin: 'https://evil.example' }))).status).toBe(403);
  const down = handlerFor(new Error('refused'));
  expect((await down.handler(post())).status).toBe(502);
});

test('rejects legacy cookies on a secure password change before calling the backend', async () => {
  const { handler, fetchImpl } = handlerFor(Response.json({ ok: true }));
  const res = await handler(post({ cookie, 'x-forwarded-proto': 'https' }));
  expect(res.status).toBe(401);
  expect(fetchImpl).not.toHaveBeenCalled();
});

test('forwards the stamped socket address and replaces secure session cookies', async () => {
  const peer = { headers: {} as Record<string, string>, socket: { remoteAddress: '198.51.100.14' } };
  stampPeerAddress(peer);
  const { handler, fetchImpl } = handlerFor(Response.json({ token: 'new-token' }));
  const res = await handler(post({ cookie: secureCookie, 'x-forwarded-proto': 'https', ...peer.headers }));
  const [, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
  expect(new Headers(init.headers).get('x-forwarded-for')).toBe('198.51.100.14');
  expect(res.cookies.get('__Host-tx_session')?.value).toBe('new-token');
  expect(res.cookies.get('__Host-tx_user')?.secure).toBe(true);
  expect(res.cookies.get('tx_session')?.maxAge).toBe(0);
});

test.each([
  [{ origin: 'http://localhost:3000', 'x-forwarded-proto': 'https' }, 403],
  [{ 'sec-fetch-site': 'cross-site' }, 403],
  [{ 'content-type': 'text/plain' }, 415],
] as const)('rejects invalid POST metadata %o', async (headers, status) => {
  const { handler, fetchImpl } = handlerFor(Response.json({ ok: true }));
  expect((await handler(post({ cookie, ...headers }))).status).toBe(status);
  expect(fetchImpl).not.toHaveBeenCalled();
});
