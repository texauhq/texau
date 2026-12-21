// @vitest-environment node
import { NextRequest } from 'next/server';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { authProxy } from './middleware';
import { auth, currentUser, getAuthUser, getServerToken } from './server';
import { SESSION_COOKIE, USER_COOKIE, encodeUser } from './session';

const state = vi.hoisted(() => ({
  headers: new Headers(),
}));

vi.mock('server-only', () => ({}));

vi.mock('next/headers', () => ({
  headers: async () => state.headers,
}));

vi.mock('next/navigation', () => ({
  redirect(url: string): never {
    throw new Error(`REDIRECT:${url}`);
  },
}));

const jwt = (payload: object) =>
  `h.${Buffer.from(JSON.stringify(payload)).toString('base64url')}.s`;
const user = { id: 'u1', email: 'ada@example.com', name: 'Ada Lovelace' };
const token = jwt({ exp: 2_000_000_000 });

beforeEach(() => {
  vi.stubEnv('NEXT_PUBLIC_APP_URL', undefined);
  state.headers = new Headers({ 'x-forwarded-proto': 'http' });
});

afterEach(() => vi.unstubAllEnvs());

test('signed-out auth has no user and no token', async () => {
  const session = await auth();
  expect(session.userId).toBeNull();
  expect(session.sessionId).toBeNull();
  await expect(session.getToken()).resolves.toBeNull();
  await expect(currentUser()).resolves.toBeNull();
  await expect(getAuthUser()).resolves.toBeNull();
  await expect(getServerToken()).resolves.toBeNull();
});

test('signed-in auth returns the user id and token', async () => {
  state.headers.set('cookie', `${SESSION_COOKIE}=${token}; ${USER_COOKIE}=${encodeUser(user)}`);

  const session = await auth();
  expect(session.userId).toBe('u1');
  expect(session.sessionId).toBeNull();
  await expect(session.getToken()).resolves.toBe(token);
  await expect(getServerToken()).resolves.toBe(token);
  await expect(getAuthUser()).resolves.toEqual({
    id: 'u1',
    email: 'ada@example.com',
    firstName: 'Ada',
    lastName: 'Lovelace',
    imageUrl: null,
  });
});

test('redirectToSignIn throws the sign-in path', async () => {
  const session = await auth();
  expect(() =>
    session.redirectToSignIn({ returnBackUrl: '/workbooks' })
  ).toThrow('REDIRECT:/sign-in?redirect_url=%2Fworkbooks');
  expect(() => session.redirectToSignIn()).toThrow('REDIRECT:/sign-in');
});

test('redirectToSignIn carries the request return URL header when no returnBackUrl is passed', async () => {
  state.headers.set('x-texau-return-url', '/workbooks/wb1/t1?view=2');
  const session = await auth();
  expect(() => session.redirectToSignIn()).toThrow(
    'REDIRECT:/sign-in?redirect_url=%2Fworkbooks%2Fwb1%2Ft1%3Fview%3D2'
  );
});

test('redirectToSignIn rejects unsafe return targets in options and headers', async () => {
  for (const bad of [
    '//evil.example/x',
    '///evil.example/x',
    'http://evil.example/x',
    'http:evil.example',
    '\\\\evil.example',
    '/\\evil.example',
    'workbooks',
    '/sign-in',
    '/sign-up',
  ]) {
    state.headers = new Headers({ 'x-texau-return-url': bad });
    const session = await auth();
    expect(() => session.redirectToSignIn()).toThrow('REDIRECT:/sign-in');
    expect(() => session.redirectToSignIn({ returnBackUrl: bad })).toThrow(
      'REDIRECT:/sign-in'
    );
  }
});

test('currentUser returns the LocalUser', async () => {
  state.headers.set('cookie', `${SESSION_COOKIE}=${token}; ${USER_COOKIE}=${encodeUser(user)}`);

  const local = await currentUser();
  expect(local).toMatchObject({
    id: 'u1',
    firstName: 'Ada',
    lastName: 'Lovelace',
    fullName: 'Ada Lovelace',
    username: null,
    primaryEmailAddress: { id: 'primary', emailAddress: 'ada@example.com' },
    emailAddresses: [{ id: 'primary', emailAddress: 'ada@example.com' }],
    phoneNumbers: [],
    imageUrl: '',
    hasImage: false,
    twoFactorEnabled: false,
    createdAt: null,
  });
});

test('middleware reads a valid session and ignores an expired token', async () => {
  const handler = authProxy(async (auth) => Response.json(await auth()));

  const valid = await handler(
    new NextRequest('http://app.local/select-workspace', {
      headers: {
        cookie: `${SESSION_COOKIE}=${token}; ${USER_COOKIE}=${encodeUser(user)}`,
      },
    })
  );
  expect(await valid.json()).toEqual({ userId: 'u1' });

  const expired = await handler(
    new NextRequest('http://app.local/select-workspace', {
      headers: {
        cookie: `${SESSION_COOKIE}=${jwt({ exp: 1 })}; ${USER_COOKIE}=${encodeUser(user)}`,
      },
    })
  );
  expect(await expired.json()).toEqual({ userId: null });
});

test('authProxy forwards pathname and search on next responses and overwrites spoofed headers', async () => {
  const handler = authProxy(async () => {
    return new Response(null, {
      headers: {
        'x-middleware-next': '1',
        'content-security-policy': "default-src 'self'",
      },
    });
  });

  const res = await handler(
    new NextRequest('http://app.local/workbooks/wb1/t1?view=2&tab=a', {
      headers: {
        cookie: `${SESSION_COOKIE}=${token}`,
        'x-texau-return-url': 'https://evil.example',
      },
    })
  );

  expect(res.headers.get('content-security-policy')).toBe("default-src 'self'");
  expect(res.headers.get('x-middleware-request-x-texau-return-url')).toBe(
    '/workbooks/wb1/t1?view=2&tab=a'
  );
  const overrideList = (res.headers.get('x-middleware-override-headers') ?? '')
    .split(',')
    .map((h) => h.trim());
  expect(overrideList).toContain('cookie');
  expect(overrideList).toContain('x-texau-return-url');
  expect(res.headers.get('x-middleware-request-cookie')).toBe(
    `${SESSION_COOKIE}=${token}`
  );
});

test('authProxy does not attach return-url override headers to redirect responses', async () => {
  const handler = authProxy(async () =>
    Response.redirect('http://app.local/sign-in', 307)
  );

  const res = await handler(
    new NextRequest('http://app.local/select-workspace?a=1')
  );

  expect(res.headers.get('x-middleware-request-x-texau-return-url')).toBeNull();
});

test.each([
  { protocol: 'https', prefix: '', signedIn: false },
  { protocol: 'https', prefix: '__Host-', signedIn: true },
  { protocol: 'http', prefix: '', signedIn: true },
  { protocol: 'http', prefix: '__Host-', signedIn: false },
  { protocol: 'http', appUrl: 'https://app.test', prefix: '', signedIn: false },
  { protocol: 'http', appUrl: 'https://app.test', prefix: '__Host-', signedIn: true },
])('server auth and middleware select cookies for $protocol (appUrl=$appUrl, prefix=$prefix)', async ({
  protocol, appUrl, prefix, signedIn,
}) => {
  vi.stubEnv('NEXT_PUBLIC_APP_URL', appUrl);
  const cookie = `${prefix}tx_session=${token}; ${prefix}tx_user=${encodeUser(user)}`;
  state.headers = new Headers({ cookie, 'x-forwarded-proto': protocol });
  await expect(getServerToken()).resolves.toBe(signedIn ? token : null);
  const handler = authProxy(async (auth) => Response.json(await auth()));
  const res = await handler(new NextRequest(`${protocol}://app.test/`, { headers: { cookie } }));
  expect(await res.json()).toEqual({ userId: signedIn ? user.id : null });
});

test('server auth requires host-prefixed cookies when the request scheme is unavailable', async () => {
  state.headers = new Headers({ cookie: `tx_session=${token}; tx_user=${encodeUser(user)}` });
  await expect(getServerToken()).resolves.toBeNull();
  state.headers.set('cookie', `__Host-tx_session=${token}; __Host-tx_user=${encodeUser(user)}`);
  await expect(getServerToken()).resolves.toBe(token);
});

test('server auth requires host-prefixed cookies when any forwarded hop is HTTPS', async () => {
  state.headers = new Headers({
    cookie: `tx_session=${token}; tx_user=${encodeUser(user)}`,
    'x-forwarded-proto': 'https, http',
  });
  await expect(getServerToken()).resolves.toBeNull();
});
