const PLACEHOLDER_ORIGIN = 'http://same-origin.invalid';
const MAX_DECODE_ROUNDS = 3;

function hasForbiddenChar(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code <= 0x20 || code === 0x7f || code === 0x5c) {
      return true;
    }
  }
  return false;
}

// Percent-decoded values are only checked up to the query or hash: an encoded
// space in a query string is ordinary, but one in the path is not.
function isSameOriginPath(value: string, pathOnly: boolean): boolean {
  const checked = pathOnly ? (value.split(/[?#]/, 1)[0] ?? '') : value;
  if (
    !value.startsWith('/') ||
    value.startsWith('//') ||
    hasForbiddenChar(checked)
  ) {
    return false;
  }
  try {
    return new URL(value, PLACEHOLDER_ORIGIN).origin === PLACEHOLDER_ORIGIN;
  } catch {
    return false;
  }
}

function isAuthRoute(value: string): boolean {
  const path = value.split(/[?#]/, 1)[0] ?? '';
  return (
    path === '/sign-in' ||
    path === '/sign-up' ||
    path.startsWith('/sign-in/') ||
    path.startsWith('/sign-up/')
  );
}

/**
 * Returns `pathname + search + hash` for a same-origin path, or `fallback`.
 *
 * Rejects control characters, whitespace and backslashes (browsers strip or
 * rewrite them, turning `/\t/evil.example` into `//evil.example`), and checks
 * the value again after each percent-decoding round so a double-encoded
 * payload cannot slip through a consumer that decodes once more.
 */
export function sameOriginPath(
  raw: string | null | undefined,
  fallback: string
): string {
  if (!raw) {
    return fallback;
  }
  let current = raw;
  for (let round = 0; round <= MAX_DECODE_ROUNDS; round += 1) {
    if (!isSameOriginPath(current, round > 0)) {
      return fallback;
    }
    let decoded: string;
    try {
      decoded = decodeURIComponent(current);
    } catch {
      break;
    }
    if (decoded === current) {
      break;
    }
    current = decoded;
  }
  const url = new URL(raw, PLACEHOLDER_ORIGIN);
  if (url.pathname.startsWith('//') || url.pathname.startsWith('/\\')) {
    return fallback;
  }
  return `${url.pathname}${url.search}${url.hash}`;
}

/**
 * Returns a safe same-origin relative path for post-auth redirects, or
 * `fallback` when the value is unsafe or targets an auth route (`/sign-in`,
 * `/sign-up`).
 */
export function safeReturnUrl(
  raw: string | null | undefined,
  fallback = ''
): string {
  const path = sameOriginPath(raw, '');
  if (!path || isAuthRoute(path)) {
    return fallback;
  }
  return path;
}
