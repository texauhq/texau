import { safeReturnUrl } from '@repo/auth/local/sameOriginPath';

const FALLBACK = '/workbooks';

// Decode once, then reject off-site, control-character and backslash paths and the auth pages.
// Pass '' as fallback to learn whether raw itself is safe.
export function safeNext(
  raw: string | null | undefined,
  fallback = FALLBACK
): string {
  if (raw == null || raw === '') {
    return fallback;
  }
  let value: string;
  try {
    value = decodeURIComponent(raw);
  } catch {
    return fallback;
  }
  return safeReturnUrl(value, fallback);
}

// Clerk stores redirect_url as an absolute URL. Another host stays absolute so safeNext rejects it.
export function sameHostPath(
  raw: string | null | undefined,
  host: string | null
): string | null | undefined {
  if (raw == null || host == null || host === '') {
    return raw;
  }
  if (!raw.startsWith('http://') && !raw.startsWith('https://')) {
    return raw;
  }
  try {
    const url = new URL(raw);
    if (url.host !== host) {
      return raw;
    }
    return `${url.pathname}${url.search}${url.hash}`;
  } catch {
    return raw;
  }
}

export function requestHost(headerList: {
  get(name: string): string | null;
}): string | null {
  const raw =
    headerList.get('x-forwarded-host') ?? headerList.get('host') ?? '';
  const host = raw.split(',')[0]?.trim() ?? '';
  return host === '' ? null : host;
}
