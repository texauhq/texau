// @vitest-environment node
import { beforeEach, expect, test, vi } from 'vitest';
import { PEER_HEADER, stampPeerAddress } from './peer';
import { createAuthRoutes } from './routes';
import { encodeUser } from './session';

const email = 'ada@example.com';
const password = 'password1';
const name = 'Ada Lovelace';
const user = { id: 'u1', email, name };
const API = 'http://backend.test/api/v1';

const jwt = (payload: object) =>
  `h.${Buffer.from(JSON.stringify(payload)).toString('base64url')}.s`;

const backend = vi.fn<typeof fetch>();
const routes = createAuthRoutes({
  apiBase: () => API,
  fetchImpl: backend,
});

function post(
  url: string,
  body: unknown,
  headers?: Record<string, string>
): Request {
  return new Request(url, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...headers },
    body: JSON.stringify(body),
  });
}

function ctx(action: string): { params: Promise<{ action: string }> } {
  return { params: Promise.resolve({ action }) };
}

function url(action: string): string {
  return `http://192.168.1.10:3000/api/auth/${action}`;
}

function headerValue(
  init: RequestInit | undefined,
  name: string
): string | null {
  return new Headers(init?.headers).get(name);
}

beforeEach(() => {
  backend.mockReset();
  backend.mockResolvedValue(
    Response.json({
      token: jwt({ exp: 2_000_000_000 }),
      expiresAt: 2_000_000_000_000,
      user,
    })
  );
});

test('login sets httpOnly cookies, not Secure on http', async () => {
  const res = await routes.POST(
    post('http://192.168.1.10:3000/api/auth/login', { email, password }),
    ctx('login')
  );
  expect(res.status).toBe(200);
  expect(await res.json()).toEqual({ user });
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*HttpOnly/i);
  expect(set).toMatch(/tx_user=.*HttpOnly/i);
  expect(set).not.toMatch(/Secure/i);
  expect(backend).toHaveBeenCalledWith(
    `${API}/auth/login`,
    expect.objectContaining({
      method: 'POST',
      body: JSON.stringify({ email, password }),
    })
  );
});

test('Secure behind an https proxy', async () => {
  const res = await routes.POST(
    post(url('login'), { email, password }, { 'x-forwarded-proto': 'https' }),
    ctx('login')
  );
  expect(res.status).toBe(200);
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*Secure/i);
  expect(set).toMatch(/tx_user=.*Secure/i);
});

test('Secure when the request URL is https', async () => {
  const res = await routes.POST(
    post('https://app.example/api/auth/login', { email, password }),
    ctx('login')
  );
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*Secure/i);
  expect(set).toMatch(/tx_user=.*Secure/i);
});

test('signup 403 passes through', async () => {
  backend.mockResolvedValueOnce(
    Response.json(
      { error: 'Sign-ups are closed', code: 'SIGNUP_CLOSED' },
      { status: 403 }
    )
  );
  const res = await routes.POST(
    post(url('signup'), { email, password, name }),
    ctx('signup')
  );
  expect(res.status).toBe(403);
  expect(res.headers.getSetCookie()).toEqual([]);
  expect(await res.json()).toEqual({
    error: 'Sign-ups are closed',
    code: 'SIGNUP_CLOSED',
  });
  expect(backend).toHaveBeenCalledWith(
    `${API}/auth/signup`,
    expect.objectContaining({
      method: 'POST',
      body: JSON.stringify({ email, password, name }),
    })
  );
});

test('login 401 passes through with no cookies', async () => {
  backend.mockResolvedValueOnce(
    Response.json({ error: 'Invalid credentials' }, { status: 401 })
  );
  const res = await routes.POST(
    post(url('login'), { email, password }),
    ctx('login')
  );
  expect(res.status).toBe(401);
  expect(res.headers.getSetCookie()).toEqual([]);
  const body = await res.json();
  expect(body.error).toBe('Invalid credentials');
});

test('backend error without a message becomes Request failed', async () => {
  backend.mockResolvedValueOnce(new Response('nope', { status: 500 }));
  const res = await routes.POST(
    post(url('login'), { email, password }),
    ctx('login')
  );
  expect(res.status).toBe(500);
  expect(res.headers.getSetCookie()).toEqual([]);
  expect(await res.json()).toEqual({ error: 'Request failed' });
});

test('backend down → 502', async () => {
  backend.mockRejectedValueOnce(new Error('connect ECONNREFUSED'));
  const res = await routes.POST(
    post(url('login'), { email, password }),
    ctx('login')
  );
  expect(res.status).toBe(502);
  expect(await res.json()).toEqual({ error: 'Could not reach the server.' });
  expect(res.headers.getSetCookie()).toEqual([]);
});

test('missing API base → 502', async () => {
  const local = createAuthRoutes({
    apiBase: () => undefined,
    fetchImpl: backend,
  });
  const res = await local.POST(
    post(url('login'), { email, password }),
    ctx('login')
  );
  expect(res.status).toBe(502);
  expect(await res.json()).toEqual({ error: 'Could not reach the server.' });
  expect(backend).not.toHaveBeenCalled();
});

test('cross-origin POST → 403', async () => {
  const res = await routes.POST(
    post(
      url('login'),
      { email, password },
      { origin: 'https://evil.example', host: 'app.local' }
    ),
    ctx('login')
  );
  expect(res.status).toBe(403);
  expect(await res.json()).toEqual({ error: 'Bad origin', code: 'BAD_ORIGIN' });
  expect(backend).not.toHaveBeenCalled();
});

test('same-host Origin is allowed', async () => {
  const res = await routes.POST(
    post(
      url('login'),
      { email, password },
      { origin: 'http://192.168.1.10:3000', host: '192.168.1.10:3000' }
    ),
    ctx('login')
  );
  expect(res.status).toBe(200);
  expect(backend).toHaveBeenCalled();
});

test('Origin matching only x-forwarded-host is rejected', async () => {
  const res = await routes.POST(
    post(
      url('login'),
      { email, password },
      {
        origin: 'https://app.example',
        host: 'internal:3000',
        'x-forwarded-host': 'app.example',
      }
    ),
    ctx('login')
  );
  expect(res.status).toBe(403);
  expect(await res.json()).toEqual({ error: 'Bad origin', code: 'BAD_ORIGIN' });
  expect(backend).not.toHaveBeenCalled();
});

test('Origin matching the configured app URL is allowed when Host differs', async () => {
  const local = createAuthRoutes({
    apiBase: () => API,
    fetchImpl: backend,
    appUrl: () => 'https://app.example',
  });
  const res = await local.POST(
    post(
      url('login'),
      { email, password },
      {
        origin: 'https://app.example',
        host: 'internal:3000',
        'x-forwarded-host': 'evil.example',
      }
    ),
    ctx('login')
  );
  expect(res.status).toBe(200);
  expect(backend).toHaveBeenCalled();
});

test('a leading http does not downgrade a later https', async () => {
  const res = await routes.POST(
    post(url('login'), { email, password }, { 'x-forwarded-proto': 'http, https' }),
    ctx('login')
  );
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*Secure/i);
});

test('a trailing http does not downgrade an earlier https', async () => {
  const res = await routes.POST(
    post(url('login'), { email, password }, { 'x-forwarded-proto': 'https, http' }),
    ctx('login')
  );
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*Secure/i);
});

test('logout clears cookies even if backend fails', async () => {
  backend.mockRejectedValueOnce(new Error('down'));
  const token = jwt({ exp: 2_000_000_000 });
  const res = await routes.POST(
    new Request(url('logout'), {
      method: 'POST',
      headers: {
        cookie: `tx_session=${token}; tx_user=${encodeUser(user)}`,
      },
    }),
    ctx('logout')
  );
  expect(res.status).toBe(200);
  expect(await res.json()).toEqual({ ok: true });
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*Max-Age=0/i);
  expect(set).toMatch(/tx_user=.*Max-Age=0/i);
  expect(set).toMatch(/^__Host-tx_session=; .*Max-Age=0.*; Secure/m);
  expect(set).toMatch(/^__Host-tx_user=; .*Max-Age=0.*; Secure/m);
  const [target, init] = backend.mock.calls[0] ?? [];
  expect(target).toBe(`${API}/auth/logout`);
  expect(headerValue(init, 'authorization')).toBe(`Bearer ${token}`);
});

test('login treats 201 as success and omits a client-supplied X-Forwarded-For', async () => {
  const iso = '2030-01-01T00:00:00.000Z';
  backend.mockResolvedValueOnce(
    Response.json({ token: 'tok', expiresAt: iso, user }, { status: 201 })
  );
  const res = await routes.POST(
    post(
      url('login'),
      { email, password },
      { 'x-forwarded-for': '203.0.113.9, 10.0.0.1', 'x-real-ip': '203.0.113.9' }
    ),
    ctx('login')
  );
  expect(res.status).toBe(200);
  expect(await res.json()).toEqual({ user });
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toContain(`Expires=${new Date(iso).toUTCString()}`);
  const [target, init] = backend.mock.calls[0] ?? [];
  expect(target).toBe(`${API}/auth/login`);
  expect(headerValue(init, 'x-forwarded-for')).toBeNull();
  expect(headerValue(init, 'x-real-ip')).toBeNull();
});

test('login forwards X-Forwarded-For when a trusted proxy is configured', async () => {
  const local = createAuthRoutes({
    apiBase: () => API,
    fetchImpl: backend,
    trustProxy: () => true,
  });
  const res = await local.POST(
    post(
      url('login'),
      { email, password },
      { 'x-forwarded-for': '203.0.113.9, 10.0.0.1' }
    ),
    ctx('login')
  );
  expect(res.status).toBe(200);
  const [target, init] = backend.mock.calls[0] ?? [];
  expect(target).toBe(`${API}/auth/login`);
  expect(headerValue(init, 'x-forwarded-for')).toBe('203.0.113.9, 10.0.0.1');
});

test('numeric expiresAt is a millisecond cookie date', async () => {
  const expiresAt = 2_000_000_000_000;
  backend.mockResolvedValueOnce(
    Response.json({ token: 'tok', expiresAt, user })
  );
  const res = await routes.POST(
    post(url('login'), { email, password }),
    ctx('login')
  );
  expect(res.status).toBe(200);
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toContain(`Expires=${new Date(expiresAt).toUTCString()}`);
});

test('session route returns the token only when signed in', async () => {
  const token = jwt({ exp: 2_000_000_000 });
  const signedIn = await routes.GET(
    new Request(url('session'), {
      headers: {
        cookie: `tx_session=${token}; tx_user=${encodeUser(user)}`,
      },
    }),
    ctx('session')
  );
  expect(signedIn.status).toBe(200);
  expect(signedIn.headers.get('cache-control')).toBe('private, no-store');
  const body = await signedIn.json();
  expect(body).toEqual({
    signedIn: true,
    token,
    expiresAt: 2_000_000_000_000,
    user,
  });
  expect(typeof body.expiresAt).toBe('number');

  const signedOut = await routes.GET(
    new Request(url('session')),
    ctx('session')
  );
  expect(signedOut.status).toBe(200);
  expect(signedOut.headers.get('cache-control')).toBe('private, no-store');
  expect(await signedOut.json()).toEqual({ signedIn: false });
});

test('unknown action → 404', async () => {
  const posted = await routes.POST(post(url('nope'), {}), ctx('nope'));
  expect(posted.status).toBe(404);
  const got = await routes.GET(new Request(url('nope')), ctx('nope'));
  expect(got.status).toBe(404);
  expect(backend).not.toHaveBeenCalled();
});

test('login forwards the socket peer and ignores a client X-Forwarded-For', async () => {
  const peer = { headers: {} as Record<string, string>, socket: { remoteAddress: '198.51.100.14' } };
  stampPeerAddress(peer);
  const res = await routes.POST(
    post(
      url('login'),
      { email, password },
      {
        'x-forwarded-for': '203.0.113.9',
        'x-real-ip': '203.0.113.8',
        ...peer.headers,
      }
    ),
    ctx('login')
  );
  expect(res.status).toBe(200);
  const [, init] = backend.mock.calls[0] ?? [];
  expect(headerValue(init, 'x-forwarded-for')).toBe('198.51.100.14');
  expect(headerValue(init, PEER_HEADER)).toBeNull();
  expect(peer.headers[PEER_HEADER]).not.toBe('198.51.100.14');
});

test('login ignores unauthenticated peer metadata when the capture hook is absent', async () => {
  await routes.POST(
    post(url('login'), { email, password }, { 'x-forwarded-for': '203.0.113.9', [PEER_HEADER]: '192.0.2.1' }),
    ctx('login')
  );
  const [, init] = backend.mock.calls[0] ?? [];
  expect(headerValue(init, 'x-forwarded-for')).toBeNull();
});

test('a trusted proxy forwards its header, not the socket peer', async () => {
  const local = createAuthRoutes({
    apiBase: () => API,
    fetchImpl: backend,
    trustProxy: () => true,
  });
  await local.POST(
    post(
      url('login'),
      { email, password },
      { 'x-forwarded-for': '203.0.113.9', 'x-texau-peer': '10.0.0.2' }
    ),
    ctx('login')
  );
  const [, init] = backend.mock.calls[0] ?? [];
  expect(headerValue(init, 'x-forwarded-for')).toBe('203.0.113.9');
});

test('an https app URL sets Secure when the proxy sends no proto', async () => {
  const local = createAuthRoutes({
    apiBase: () => API,
    fetchImpl: backend,
    appUrl: () => 'https://app.example',
  });
  const res = await local.POST(
    post('http://192.168.1.10:3000/api/auth/login', { email, password }),
    ctx('login')
  );
  expect(res.headers.getSetCookie().join('\n')).toMatch(/Secure/i);
});

test('epoch seconds become a millisecond cookie date', async () => {
  const seconds = 2_000_000_000;
  backend.mockResolvedValueOnce(
    Response.json({ token: 'tok', expiresAt: seconds, user })
  );
  const res = await routes.POST(post(url('login'), { email, password }), ctx('login'));
  expect(res.headers.getSetCookie().join('\n')).toContain(
    `Expires=${new Date(seconds * 1000).toUTCString()}`
  );
});

test('an out-of-range expiresAt falls back to the JWT exp', async () => {
  const token = jwt({ exp: 2_000_000_000 });
  backend.mockResolvedValueOnce(
    Response.json({ token, expiresAt: 1e20, user })
  );
  const res = await routes.POST(post(url('login'), { email, password }), ctx('login'));
  expect(res.headers.getSetCookie().join('\n')).toContain(
    `Expires=${new Date(2_000_000_000_000).toUTCString()}`
  );
});

test('a cookie value with a semicolon is encoded', async () => {
  backend.mockResolvedValueOnce(
    Response.json({ token: 'a;b\r\nSet-Cookie: evil', expiresAt: 2_000_000_000_000, user })
  );
  const res = await routes.POST(post(url('login'), { email, password }), ctx('login'));
  const set = res.headers.getSetCookie().join('\n');
  expect(set).toContain('tx_session=a%3Bb%0D%0ASet-Cookie%3A%20evil');
  expect(set).not.toMatch(/tx_session=a;b/);
});

test('a bad origin is a 403 with BAD_ORIGIN', async () => {
  const local = createAuthRoutes({
    apiBase: () => API,
    fetchImpl: backend,
    appUrl: () => 'https://app.example',
  });
  const res = await local.POST(
    post(url('login'), { email, password }, { origin: 'https://evil.example' }),
    ctx('login')
  );
  expect(res.status).toBe(403);
  expect(await res.json()).toEqual({ error: 'Bad origin', code: 'BAD_ORIGIN' });
  expect(backend).not.toHaveBeenCalled();
});

test('clear drops the session cookies and only redirects on-site', async () => {
  const token = jwt({ exp: 2_000_000_000 });
  const cleared = await routes.GET(
    new Request(`${url('clear')}?next=${encodeURIComponent('/sign-in?redirect_url=%2Fworkbooks')}`, {
      headers: { cookie: `tx_session=${token}` },
    }),
    ctx('clear')
  );
  expect(cleared.status).toBe(303);
  expect(cleared.headers.get('location')).toBe('/sign-in?redirect_url=%2Fworkbooks');
  const set = cleared.headers.getSetCookie().join('\n');
  expect(set).toMatch(/tx_session=.*Max-Age=0/i);
  expect(set).toMatch(/tx_user=.*Max-Age=0/i);

  const offsite = await routes.GET(
    new Request(`${url('clear')}?next=${encodeURIComponent('https://evil.example')}`),
    ctx('clear')
  );
  expect(offsite.headers.get('location')).toBe('/sign-in');

  for (const bad of ['/%09/evil.example', '/\n/evil.example', '//evil.example', '/\\evil.example']) {
    const res = await routes.GET(
      new Request(`${url('clear')}?next=${encodeURIComponent(bad)}`),
      ctx('clear')
    );
    expect(res.headers.get('location')).toBe('/sign-in');
  }
});

test('reset passes only its fields, sets no cookies, and passes errors through', async () => {
  backend.mockResolvedValueOnce(Response.json({ ok: true }));
  const ok = await routes.POST(
    post(url('reset'), { token: 't1', password, extra: 'x' }),
    ctx('reset')
  );
  expect(ok.status).toBe(200);
  expect(ok.headers.getSetCookie()).toEqual([]);
  expect(backend).toHaveBeenCalledWith(
    `${API}/auth/reset`,
    expect.objectContaining({ body: JSON.stringify({ token: 't1', password }) })
  );

  backend.mockResolvedValueOnce(
    Response.json({ error: 'This link is invalid or has expired' }, { status: 400 })
  );
  const bad = await routes.POST(post(url('verify'), { token: 'old' }), ctx('verify'));
  expect(bad.status).toBe(400);
  expect(await bad.json()).toEqual({ error: 'This link is invalid or has expired' });
});

test('an inherited object key is not an action', async () => {
  const res = await routes.POST(post(url('toString'), {}), ctx('toString'));
  expect(res.status).toBe(404);
  expect(backend).not.toHaveBeenCalled();
});

test('profile saves the name on the backend and rewrites the user cookie', async () => {
  const token = jwt({ exp: 2_000_000_000 });
  const cookie = `tx_session=${token}; tx_user=${encodeUser(user)}`;
  backend.mockResolvedValueOnce(Response.json({ message: 'ok' }));
  const res = await routes.POST(
    post(
      url('profile'),
      { firstName: ' Grace ', lastName: 'Hopper' },
      { cookie }
    ),
    ctx('profile')
  );
  expect(res.status).toBe(200);
  expect(await res.json()).toEqual({ user: { ...user, name: 'Grace Hopper' } });
  expect(res.headers.getSetCookie().join('\n')).toContain(
    `tx_user=${encodeURIComponent(encodeUser({ ...user, name: 'Grace Hopper' }))}`
  );
  const [calledUrl, init] = backend.mock.calls[0];
  expect(calledUrl).toBe(`${API}/users/me`);
  expect(init?.method).toBe('PUT');
  expect(headerValue(init, 'authorization')).toBe(`Bearer ${token}`);
  expect(init?.body).toBe(
    JSON.stringify({ firstName: 'Grace', lastName: 'Hopper' })
  );

  backend.mockResolvedValueOnce(
    Response.json({ message: 'nope' }, { status: 400 })
  );
  const failed = await routes.POST(
    post(
      url('profile'),
      { firstName: 'Grace', lastName: 'Hopper' },
      { cookie }
    ),
    ctx('profile')
  );
  expect(failed.status).toBe(400);
  expect(await failed.json()).toEqual({ error: 'nope' });
  expect(failed.headers.getSetCookie()).toEqual([]);

  const empty = await routes.POST(
    post(url('profile'), { firstName: 'Grace' }, { cookie }),
    ctx('profile')
  );
  expect(empty.status).toBe(400);

  const signedOut = await routes.POST(
    post(url('profile'), { firstName: 'A', lastName: 'B' }),
    ctx('profile')
  );
  expect(signedOut.status).toBe(401);
});

const invalidOriginHeaders: Record<string, string>[] = [
  { origin: 'http://app.example', host: 'app.example' },
  { origin: 'https://other.example', host: 'other.example' },
  { origin: 'https://app.example', 'sec-fetch-site': 'cross-site' },
];
test.each(invalidOriginHeaders)('login rejects invalid origin metadata %o', async (headers) => {
  const local = createAuthRoutes({
    apiBase: () => API,
    fetchImpl: backend,
    appUrl: () => 'https://app.example',
  });
  const res = await local.POST(post(url('login'), { email, password }, headers), ctx('login'));
  expect(res.status).toBe(403);
  expect(backend).not.toHaveBeenCalled();
});

test('login requires a JSON media type', async () => {
  const res = await routes.POST(
    post(url('login'), { email, password }, { 'content-type': 'text/plain' }),
    ctx('login')
  );
  expect(res.status).toBe(415);
  expect(backend).not.toHaveBeenCalled();
});

test.each([
  ['tx_session=first-token; tx_session=second-token', 'first-token'],
  ['tx_session=%invalid; tx_session=valid-token', 'valid-token'],
])('session parsing preserves the first decodable cookie', async (cookies, expected) => {
  const res = await routes.GET(new Request(url('session'), {
    headers: { cookie: `${cookies}; tx_user=${encodeUser(user)}` },
  }), ctx('session'));
  expect(await res.json()).toMatchObject({ signedIn: true, token: expected });
});

test.each([
  { origin: 'https://app.example', prefix: '', signedIn: false },
  { origin: 'https://app.example', prefix: '__Host-', signedIn: true },
  { origin: 'http://app.example', prefix: '', signedIn: true },
  { origin: 'http://app.example', prefix: '__Host-', signedIn: false },
  { origin: 'http://app.example', appUrl: 'https://app.example', prefix: '', signedIn: false },
  { origin: 'http://app.example', appUrl: 'https://app.example', prefix: '__Host-', signedIn: true },
])('session route selects cookie names for $origin (appUrl=$appUrl, prefix=$prefix)', async ({
  origin, appUrl, prefix, signedIn,
}) => {
  const handlers = createAuthRoutes({ apiBase: () => API, appUrl: () => appUrl });
  const res = await handlers.GET(new Request(`${origin}/api/auth/session`, {
    headers: { cookie: `${prefix}tx_session=token; ${prefix}tx_user=${encodeUser(user)}` },
  }), ctx('session'));
  expect(await res.json()).toMatchObject(signedIn ? { signedIn, token: 'token', user } : { signedIn });
});

test('secure login writes host-prefixed cookies and expires the legacy pair', async () => {
  const res = await routes.POST(
    post('https://app.example/api/auth/login', { email, password }),
    ctx('login')
  );
  const cookies = res.headers.getSetCookie();
  for (const name of ['tx_session', 'tx_user']) {
    const current = cookies.find((cookie) => cookie.startsWith(`__Host-${name}=`));
    expect(current ?? '').toContain('Path=/');
    expect(current ?? '').toContain('; Secure');
    expect(current).not.toContain('Domain=');
    expect(cookies.find((cookie) => cookie.startsWith(`${name}=`)) ?? '').toContain('Max-Age=0');
  }
});

test('secure logout revokes the host-prefixed session and expires both cookie pairs', async () => {
  const res = await routes.POST(new Request('https://app.example/api/auth/logout', {
    method: 'POST',
    headers: {
      cookie: `tx_session=legacy; tx_user=${encodeUser(user)}; __Host-tx_session=current; __Host-tx_user=${encodeUser(user)}`,
    },
  }), ctx('logout'));
  const [, init] = backend.mock.calls[0] ?? [];
  expect(headerValue(init, 'authorization')).toBe('Bearer current');
  expect(res.headers.getSetCookie()).toHaveLength(4);
  expect(res.headers.getSetCookie()).toEqual(expect.arrayContaining([
    expect.stringMatching(/^tx_session=; .*Max-Age=0.*; Secure/),
    expect.stringMatching(/^tx_user=; .*Max-Age=0.*; Secure/),
    expect.stringMatching(/^__Host-tx_session=; .*Max-Age=0.*; Secure/),
    expect.stringMatching(/^__Host-tx_user=; .*Max-Age=0.*; Secure/),
  ]));
});

test('secure logout with legacy cookies clears both pairs without a backend session', async () => {
  const res = await routes.POST(new Request('https://app.example/api/auth/logout', {
    method: 'POST',
    headers: { cookie: `tx_session=legacy; tx_user=${encodeUser(user)}` },
  }), ctx('logout'));
  expect(res.status).toBe(200);
  expect(res.headers.getSetCookie()).toHaveLength(4);
  expect(backend).not.toHaveBeenCalled();
});

test('updating a secure profile keeps the existing session cookie expiry', async () => {
  const res = await routes.POST(post(
    'https://app.example/api/auth/profile',
    { firstName: 'Grace', lastName: 'Hopper' },
    { cookie: `__Host-tx_session=current; __Host-tx_user=${encodeUser(user)}` }
  ), ctx('profile'));
  expect(res.status).toBe(200);
  expect(res.headers.getSetCookie()).toEqual([
    expect.stringMatching(/^__Host-tx_user=.+; Secure/),
  ]);
});

test('the signup route forwards the existing invite token field to the backend', async () => {
  const inviteToken = 'a'.repeat(64);
  const res = await routes.POST(
    post(url('signup'), { email, password, name, inviteToken, arbitrary: true }),
    ctx('signup')
  );
  expect(res.status).toBe(200);
  expect(backend).toHaveBeenCalledWith(
    `${API}/auth/signup`,
    expect.objectContaining({
      body: JSON.stringify({ email, password, name, inviteToken }),
    })
  );
});
