import { hasJsonContentType, originAllowed, outboundHeaders } from '@repo/auth/local/routes';
import {
  SESSION_COOKIE,
  USER_COOKIE,
  cookieGetter,
  cookieOptions,
  encodeUser,
  isSecureRequest,
  jwtExpiry,
  readSession,
  sessionCookieNames,
} from '@repo/auth/local/session';
import { NextResponse } from 'next/server';

type FetchImpl = typeof fetch;

const SEVEN_DAYS_MS = 7 * 86_400_000;

function json(body: Record<string, unknown>, status: number): NextResponse {
  return NextResponse.json(body, { status });
}

function field(body: unknown, key: string): string {
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    return '';
  }
  const value = (body as Record<string, unknown>)[key];
  return typeof value === 'string' ? value : '';
}

function expiryOf(raw: unknown, token: string): number {
  if (typeof raw === 'number' && Number.isFinite(raw)) {
    return Math.abs(raw) < 1e12 ? raw * 1000 : raw;
  }
  if (typeof raw === 'string') {
    const parsed = Date.parse(raw);
    if (!Number.isNaN(parsed)) {
      return parsed;
    }
  }
  return jwtExpiry(token) ?? Date.now() + SEVEN_DAYS_MS;
}

/**
 * Forwards a password change to the backend with the signed-in user's token.
 * The backend revokes every earlier token, so a returned token replaces the
 * session cookies and the current session carries on.
 */
export function createChangePasswordHandler(opts: {
  apiBase: () => string | undefined;
  appUrl?: () => string | undefined;
  trustProxy?: () => boolean;
  fetchImpl?: FetchImpl;
}): (request: Request) => Promise<NextResponse> {
  const fetchImpl = opts.fetchImpl ?? fetch;

  return async (request) => {
    const appUrl = opts.appUrl?.();
    if (!originAllowed(request, appUrl)) {
      return json({ error: 'Forbidden' }, 403);
    }
    if (!hasJsonContentType(request)) {
      return json({ error: 'Expected application/json' }, 415);
    }
    const secure = isSecureRequest(request, appUrl);
    const session = readSession(cookieGetter(request.headers.get('cookie')), secure);
    if (!session) {
      return json({ error: 'Signed out' }, 401);
    }
    const base = opts.apiBase();
    if (!base) {
      return json({ error: 'Could not reach the server.' }, 502);
    }
    const body: unknown = await request.json().catch(() => null);
    let response: Response;
    try {
      response = await fetchImpl(`${base.replace(/\/$/, '')}/auth/change-password`, {
        method: 'POST',
        headers: outboundHeaders(request, opts.trustProxy?.() ?? false, {
          'content-type': 'application/json',
          authorization: `Bearer ${session.token}`,
        }),
        body: JSON.stringify({
          currentPassword: field(body, 'currentPassword'),
          newPassword: field(body, 'newPassword'),
        }),
      });
    } catch {
      return json({ error: 'Could not reach the server.' }, 502);
    }
    const parsed: unknown = await response.json().catch(() => null);
    const raw =
      parsed && typeof parsed === 'object' && !Array.isArray(parsed)
        ? (parsed as Record<string, unknown>)
        : {};
    if (!response.ok) {
      const message = raw.error ?? raw.message;
      return json(
        {
          error: typeof message === 'string' && message ? message : 'Request failed',
          ...(typeof raw.code === 'string' ? { code: raw.code } : {}),
        },
        response.status
      );
    }
    // An older backend returns no token and keeps the old one valid.
    const replaced = typeof raw.token === 'string' && raw.token !== '';
    const result = json({ ok: true, sessionReplaced: replaced }, 200);
    if (typeof raw.token === 'string' && replaced) {
      const options = cookieOptions(expiryOf(raw.expiresAt, raw.token), secure);
      const names = sessionCookieNames(secure);
      result.cookies.set(names.session, raw.token, options);
      result.cookies.set(names.user, encodeUser(session.user), options);
      if (secure) {
        const clear = { ...cookieOptions(0, true), maxAge: 0 };
        result.cookies.set(SESSION_COOKIE, '', clear);
        result.cookies.set(USER_COOKIE, '', clear);
      }
    }
    return result;
  };
}
