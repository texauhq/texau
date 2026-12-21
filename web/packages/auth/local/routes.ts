import {
  type LocalUserRecord,
  SESSION_COOKIE,
  USER_COOKIE,
  cookieGetter,
  cookieOptions,
  encodeUser,
  isSecureRequest,
  jwtExpiry,
  readSession,
  sessionCookieNames,
} from './session';
import { forwardedFor } from './peer';
import { sameOriginPath } from './sameOriginPath';

const SEVEN_DAYS_MS = 7 * 86_400_000;

type FetchImpl = typeof fetch;

type RouteCtx = { params: Promise<{ action: string }> };

type RouteHandlers = {
  POST(request: Request, ctx: RouteCtx): Promise<Response>;
  GET(request: Request, ctx: RouteCtx): Promise<Response>;
};

function notFound(): Response {
  return Response.json({ error: 'Not found' }, { status: 404 });
}

function unreachable(): Response {
  return Response.json(
    { error: 'Could not reach the server.' },
    { status: 502 }
  );
}

function firstHost(value: string | null): string | null {
  if (!value) {
    return null;
  }
  const first = value.split(',')[0]?.trim().toLowerCase();
  return first || null;
}

export function originAllowed(request: Request, appUrl: string | undefined): boolean {
  if (request.headers.get('sec-fetch-site')?.toLowerCase() === 'cross-site') {
    return false;
  }
  const origin = request.headers.get('origin');
  if (origin === null) {
    return true;
  }
  try {
    const parsed = new URL(origin);
    if (parsed.origin !== origin || (parsed.protocol !== 'http:' && parsed.protocol !== 'https:')) {
      return false;
    }
    if (isSecureRequest(request, appUrl) && parsed.protocol !== 'https:') {
      return false;
    }
    return appUrl
      ? parsed.origin === new URL(appUrl).origin
      : parsed.host === firstHost(request.headers.get('host'));
  } catch {
    return false;
  }
}

export function hasJsonContentType(request: Request): boolean {
  const [mediaType] = request.headers.get('content-type')?.split(';', 1) ?? [];
  return mediaType?.trim().toLowerCase() === 'application/json';
}

export function outboundHeaders(
  request: Request,
  trustProxy: boolean,
  extra?: Record<string, string>
): Record<string, string> {
  const headers: Record<string, string> = {
    accept: 'application/json',
    ...extra,
  };
  const chain = forwardedFor(request, trustProxy);
  if (chain) {
    headers['x-forwarded-for'] = chain;
  }
  return headers;
}

function serializeCookie(
  name: string,
  value: string,
  opts: ReturnType<typeof cookieOptions>
): string {
  const parts = [
    `${name}=${encodeURIComponent(value)}`,
    `Path=${opts.path}`,
    `Expires=${opts.expires.toUTCString()}`,
    opts.httpOnly ? 'HttpOnly' : '',
    opts.secure ? 'Secure' : '',
    `SameSite=${opts.sameSite}`,
  ];
  return parts.filter(Boolean).join('; ');
}

function clearCookie(name: string, secure: boolean): string {
  const secureAttr = secure ? '; Secure' : '';
  return `${name}=; Path=/; Max-Age=0; HttpOnly${secureAttr}`;
}

function clearSessionCookies(response: Response, secure: boolean): void {
  for (const name of Object.values(sessionCookieNames(false))) {
    response.headers.append('set-cookie', clearCookie(name, secure));
  }
  for (const name of Object.values(sessionCookieNames(true))) {
    response.headers.append('set-cookie', clearCookie(name, true));
  }
}

function setSessionCookies(
  response: Response,
  token: string,
  user: LocalUserRecord,
  expiresAt: number,
  secure: boolean
): void {
  const opts = cookieOptions(expiresAt, secure);
  const names = sessionCookieNames(secure);
  response.headers.append('set-cookie', serializeCookie(names.session, token, opts));
  response.headers.append('set-cookie', serializeCookie(names.user, encodeUser(user), opts));
  if (secure) {
    response.headers.append('set-cookie', clearCookie(SESSION_COOKIE, true));
    response.headers.append('set-cookie', clearCookie(USER_COOKIE, true));
  }
}

const NUMERIC_EPOCH = /^-?\d+(\.\d+)?$/;

function normaliseExpiresAt(value: unknown): number | null {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return value;
  }
  if (typeof value !== 'string') {
    return null;
  }
  const trimmed = value.trim();
  if (!trimmed) {
    return null;
  }
  if (NUMERIC_EPOCH.test(trimmed)) {
    const numeric = Number(trimmed);
    return Number.isFinite(numeric) ? numeric : null;
  }
  const parsed = Date.parse(trimmed);
  return Number.isNaN(parsed) ? null : parsed;
}

// Below 10^12 is epoch seconds (a millisecond timestamp is past that until
// year 33658). An unparsable or out-of-range value falls back to the JWT.
function expiresAtMs(value: unknown): number | null {
  const normalised = normaliseExpiresAt(value);
  if (normalised === null) {
    return null;
  }
  const ms = Math.abs(normalised) < 1e12 ? normalised * 1000 : normalised;
  if (Number.isNaN(new Date(ms).getTime())) {
    return null;
  }
  return ms;
}

function asUser(value: unknown): LocalUserRecord | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return null;
  }
  const user = value as Record<string, unknown>;
  if (
    typeof user.id !== 'string' ||
    typeof user.email !== 'string' ||
    typeof user.name !== 'string'
  ) {
    return null;
  }
  return { id: user.id, email: user.email, name: user.name };
}

async function readJson(request: Request): Promise<Record<string, unknown>> {
  try {
    const parsed: unknown = await request.json();
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>;
    }
  } catch {
    // The backend reports a bad body. Don't 500 on it.
  }
  return {};
}

function textField(body: Record<string, unknown>, key: string): string {
  const value = body[key];
  return typeof value === 'string' ? value : '';
}

async function errorBody(
  response: Response
): Promise<{ error: string; code?: string }> {
  let parsed: unknown = null;
  try {
    parsed = await response.json();
  } catch {
    parsed = null;
  }
  const raw =
    parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : {};
  const message = raw.error ?? raw.message;
  const error =
    typeof message === 'string' && message ? message : 'Request failed';
  if (typeof raw.code === 'string') {
    return { error, code: raw.code };
  }
  return { error };
}

const EMAIL_ACTION_FIELDS = {
  forgot: ['email'],
  reset: ['token', 'password'],
  verify: ['token'],
} as const;
type EmailAction = keyof typeof EMAIL_ACTION_FIELDS;

export function createAuthRoutes(opts: {
  apiBase: () => string | undefined;
  fetchImpl?: FetchImpl;
  appUrl?: () => string | undefined;
  trustProxy?: () => boolean;
}): RouteHandlers {
  const fetchImpl = opts.fetchImpl ?? fetch;
  const appUrl = opts.appUrl ?? (() => undefined);
  const trustProxy = opts.trustProxy ?? (() => false);

  function postBackend(
    request: Request,
    path: 'login' | 'signup' | 'logout' | EmailAction,
    init: { body?: string; authorization?: string }
  ): Promise<Response> | null {
    const base = opts.apiBase();
    if (!base) {
      return null;
    }
    const headers = outboundHeaders(request, trustProxy(), {
      ...(init.body ? { 'content-type': 'application/json' } : {}),
      ...(init.authorization ? { authorization: init.authorization } : {}),
    });
    return fetchImpl(`${base}/auth/${path}`, {
      method: 'POST',
      headers,
      body: init.body,
    });
  }

  async function sessionFromBackend(
    response: Response,
    request: Request
  ): Promise<Response> {
    let parsed: unknown = null;
    try {
      parsed = await response.json();
    } catch {
      parsed = null;
    }
    const raw =
      parsed && typeof parsed === 'object' && !Array.isArray(parsed)
        ? (parsed as Record<string, unknown>)
        : null;
    const token = raw && typeof raw.token === 'string' ? raw.token : '';
    const user = raw ? asUser(raw.user) : null;
    if (!token || !user) {
      return Response.json({ error: 'Request failed' }, { status: 502 });
    }
    const expiresAt =
      expiresAtMs(raw?.expiresAt) ??
      jwtExpiry(token) ??
      Date.now() + SEVEN_DAYS_MS;
    const res = Response.json({ user });
    setSessionCookies(res, token, user, expiresAt, isSecureRequest(request, appUrl()));
    return res;
  }

  async function credential(
    request: Request,
    action: 'login' | 'signup'
  ): Promise<Response> {
    const body = await readJson(request);
    const inviteToken = textField(body, 'inviteToken');
    const payload =
      action === 'signup'
        ? {
            email: textField(body, 'email'),
            password: textField(body, 'password'),
            name: textField(body, 'name'),
            ...(inviteToken ? { inviteToken } : {}),
          }
        : {
            email: textField(body, 'email'),
            password: textField(body, 'password'),
          };
    let response: Response;
    try {
      const reached = await postBackend(request, action, {
        body: JSON.stringify(payload),
      });
      if (!reached) {
        return unreachable();
      }
      response = reached;
    } catch {
      return unreachable();
    }
    if (!response.ok) {
      const failure = await errorBody(response);
      return Response.json(failure, { status: response.status });
    }
    return sessionFromBackend(response, request);
  }

  // Forgot, reset and verify set no cookies: pass the fields through and the answer back.
  async function emailAction(
    request: Request,
    action: EmailAction
  ): Promise<Response> {
    const body = await readJson(request);
    const payload = Object.fromEntries(
      EMAIL_ACTION_FIELDS[action].map((key) => [key, textField(body, key)])
    );
    try {
      const response = await postBackend(request, action, {
        body: JSON.stringify(payload),
      });
      if (!response) {
        return unreachable();
      }
      if (!response.ok) {
        return Response.json(await errorBody(response), {
          status: response.status,
        });
      }
      return Response.json({ ok: true });
    } catch {
      return unreachable();
    }
  }

  async function logout(request: Request): Promise<Response> {
    const secure = isSecureRequest(request, appUrl());
    const session = readSession(cookieGetter(request.headers.get('cookie')), secure);
    if (session) {
      try {
        await postBackend(request, 'logout', {
          authorization: `Bearer ${session.token}`,
        });
      } catch {
        // Clearing the cookies is the logout. A dead backend must not trap the user.
      }
    }
    const res = Response.json({ ok: true });
    clearSessionCookies(res, secure);
    return res;
  }

  // The user cookie holds the display name, so a name change rewrites it.
  async function profile(request: Request): Promise<Response> {
    const secure = isSecureRequest(request, appUrl());
    const session = readSession(cookieGetter(request.headers.get('cookie')), secure);
    if (!session) {
      return Response.json({ error: 'Signed out' }, { status: 401 });
    }
    const base = opts.apiBase();
    if (!base) {
      return unreachable();
    }
    const body = await readJson(request);
    const firstName = textField(body, 'firstName').trim();
    const lastName = textField(body, 'lastName').trim();
    if (!firstName || !lastName) {
      return Response.json(
        { error: 'First and last name are both required.' },
        { status: 400 }
      );
    }
    let response: Response;
    try {
      response = await fetchImpl(`${base}/users/me`, {
        method: 'PUT',
        headers: outboundHeaders(request, trustProxy(), {
          'content-type': 'application/json',
          authorization: `Bearer ${session.token}`,
        }),
        body: JSON.stringify({ firstName, lastName }),
      });
    } catch {
      return unreachable();
    }
    if (!response.ok) {
      return Response.json(await errorBody(response), {
        status: response.status,
      });
    }
    const user = { ...session.user, name: `${firstName} ${lastName}` };
    const res = Response.json({ user });
    const names = sessionCookieNames(secure);
    res.headers.append(
      'set-cookie',
      serializeCookie(names.user, encodeUser(user), cookieOptions(session.expiresAt, secure))
    );
    return res;
  }

  function sessionResponse(request: Request): Response {
    const secure = isSecureRequest(request, appUrl());
    const session = readSession(cookieGetter(request.headers.get('cookie')), secure);
    const headers = { 'cache-control': 'private, no-store' };
    if (!session) {
      return Response.json({ signedIn: false }, { headers });
    }
    return Response.json(
      {
        signedIn: true,
        token: session.token,
        expiresAt: session.expiresAt,
        user: session.user,
      },
      { headers }
    );
  }

  function safeClearNext(raw: string | null): string {
    return sameOriginPath(raw, '/sign-in');
  }

  function clearSession(request: Request): Response {
    const secFetchSite = request.headers.get('sec-fetch-site')?.toLowerCase();
    if (secFetchSite === 'cross-site' || secFetchSite === 'same-site') {
      return new Response('Forbidden', { status: 403 });
    }
    const next = safeClearNext(new URL(request.url).searchParams.get('next'));
    const secure = isSecureRequest(request, appUrl());
    const res = new Response(null, {
      status: 303,
      headers: { location: next },
    });
    clearSessionCookies(res, secure);
    return res;
  }

  return {
    async POST(request, ctx) {
      if (!originAllowed(request, appUrl())) {
        return Response.json(
          { error: 'Bad origin', code: 'BAD_ORIGIN' },
          { status: 403 }
        );
      }
      const { action } = await ctx.params;
      if (action === 'logout') {
        return logout(request);
      }
      const email = Object.hasOwn(EMAIL_ACTION_FIELDS, action);
      if (action !== 'login' && action !== 'signup' && action !== 'profile' && !email) {
        return notFound();
      }
      if (!hasJsonContentType(request)) {
        return Response.json({ error: 'Expected application/json' }, { status: 415 });
      }
      if (action === 'login' || action === 'signup') {
        return credential(request, action);
      }
      if (action === 'profile') {
        return profile(request);
      }
      return emailAction(request, action as EmailAction);
    },
    async GET(request, ctx) {
      const { action } = await ctx.params;
      if (action === 'session') {
        return sessionResponse(request);
      }
      if (action === 'clear') {
        return clearSession(request);
      }
      return notFound();
    },
  };
}
