// No Next imports: middleware (edge) and route handlers both call this.
// The frontend never verifies the JWT. The backend is the authority on every API call.

export const SESSION_COOKIE = 'tx_session';
export const USER_COOKIE = 'tx_user';

function urlProtocol(url: string | undefined): string | undefined {
  try {
    return url ? new URL(url).protocol : undefined;
  } catch {
    return undefined;
  }
}

export function isSecureRequest(
  request: { url?: string; headers: Pick<Headers, 'get'> },
  appUrl: string | undefined
): boolean {
  const requestProtocol = urlProtocol(request.url);
  const appProtocol = urlProtocol(appUrl);
  if (requestProtocol === 'https:' || appProtocol === 'https:') {
    return true;
  }
  // Next.js uses forwarded HTTPS when constructing request URLs. Honor it
  // in server components too, where headers() does not expose the URL.
  const hops = request.headers.get('x-forwarded-proto')
    ?.split(',')
    .map((part) => part.trim().toLowerCase())
    .filter(Boolean) ?? [];
  if (hops.includes('https')) {
    return true;
  }
  // Require evidence of HTTP before accepting legacy cookies.
  return requestProtocol !== 'http:' && appProtocol !== 'http:' && !hops.includes('http');
}

export function sessionCookieNames(secure: boolean) {
  const prefix = secure ? '__Host-' : '';
  return { session: prefix + SESSION_COOKIE, user: prefix + USER_COOKIE };
}

export function cookieGetter(header: string | null): (name: string) => string | undefined {
  const jar = new Map<string, string>();
  for (const part of header?.split(';') ?? []) {
    const at = part.indexOf('=');
    if (at === -1) {
      continue;
    }
    const name = part.slice(0, at).trim();
    if (jar.has(name)) {
      continue;
    }
    try {
      jar.set(name, decodeURIComponent(part.slice(at + 1).trim()));
    } catch {
      // Ignore malformed cookie values.
    }
  }
  return (name) => jar.get(name);
}

const SEVEN_DAYS_MS = 7 * 86_400_000;

export type LocalUserRecord = {
  id: string;
  email: string;
  name: string;
};

export type LocalSession = {
  token: string;
  user: LocalUserRecord;
  expiresAt: number;
};

export type CookieOptions = {
  httpOnly: true;
  sameSite: 'lax';
  secure: boolean;
  path: '/';
  expires: Date;
};

const BASE64_PADDING = /=+$/;

function encodeBase64Url(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let binary = '';
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary)
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replace(BASE64_PADDING, '');
}

function decodeBase64Url(value: string): string {
  const base64 = value.replaceAll('-', '+').replaceAll('_', '/');
  const pad = (4 - (base64.length % 4)) % 4;
  const binary = atob(base64 + '='.repeat(pad));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return new TextDecoder().decode(bytes);
}

export function encodeUser(user: LocalUserRecord): string {
  return encodeBase64Url(
    JSON.stringify({ id: user.id, email: user.email, name: user.name })
  );
}

export function decodeUser(value: string | undefined): LocalUserRecord | null {
  if (!value) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(decodeBase64Url(value));
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return null;
    }
    const record = parsed as Record<string, unknown>;
    if (
      typeof record.id !== 'string' ||
      typeof record.email !== 'string' ||
      typeof record.name !== 'string'
    ) {
      return null;
    }
    return { id: record.id, email: record.email, name: record.name };
  } catch {
    return null;
  }
}

export function jwtExpiry(token: string): number | null {
  const parts = token.split('.');
  if (parts.length !== 3 || !parts[1]) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(decodeBase64Url(parts[1]));
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return null;
    }
    const exp = (parsed as { exp?: unknown }).exp;
    if (typeof exp !== 'number' || !Number.isFinite(exp)) {
      return null;
    }
    return exp * 1000;
  } catch {
    return null;
  }
}

export function readSession(
  get: (name: string) => string | undefined,
  secure: boolean,
  now = Date.now()
): LocalSession | null {
  const names = sessionCookieNames(secure);
  const token = get(names.session);
  const user = decodeUser(get(names.user));
  if (!token || !user) {
    return null;
  }
  const exp = jwtExpiry(token);
  if (exp !== null && exp <= now) {
    return null;
  }
  return {
    token,
    user,
    expiresAt: exp ?? now + SEVEN_DAYS_MS,
  };
}

export function cookieOptions(
  expiresAt: number,
  secure: boolean
): CookieOptions {
  return {
    httpOnly: true,
    sameSite: 'lax',
    secure,
    path: '/',
    expires: new Date(expiresAt),
  };
}
