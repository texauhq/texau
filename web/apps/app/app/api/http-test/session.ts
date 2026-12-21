import { configUrl } from '@/lib/capabilities';

// The oss session cookie is not a credential. A server-side fetch is allowed
// only after the backend accepts the bearer token.

type FetchImpl = typeof fetch;

type SessionOptions = {
  token: string | null;
  apiBase: string | undefined;
  fetchImpl?: FetchImpl;
};

async function fetchCurrentUser(opts: SessionOptions): Promise<Response | null> {
  if (!opts.token || !opts.apiBase) {
    return null;
  }
  const root = opts.apiBase.replace(/\/$/, '');
  try {
    const target = new URL(`${root}/users/me`).href;
    return await (opts.fetchImpl ?? fetch)(target, {
      method: 'GET',
      headers: {
        accept: 'application/json',
        authorization: `Bearer ${opts.token}`,
      },
      redirect: 'manual',
      signal: AbortSignal.timeout(10_000),
    });
  } catch {
    return null;
  }
}

export async function ossSessionAccepted(opts: SessionOptions): Promise<boolean> {
  const response = await fetchCurrentUser(opts);
  return response?.ok === true;
}

export async function ossHttpTestSessionStatus(opts: SessionOptions): Promise<200 | 401 | 403> {
  const response = await fetchCurrentUser(opts);
  if (!response?.ok) {
    return 401;
  }

  const user: { data?: { emailVerified?: unknown }; emailVerified?: unknown } | null =
    await response.json().catch(() => null);
  if (!user || typeof user !== 'object' || Array.isArray(user)) {
    return 401;
  }
  if (user.data?.emailVerified !== false && user.emailVerified !== false) {
    return 200;
  }

  // The backend only requires verification when email delivery is configured.
  // Allow an unverified user only when the backend explicitly reports it off.
  const url = configUrl(opts.apiBase);
  if (!url) {
    return 403;
  }
  try {
    const config = await (opts.fetchImpl ?? fetch)(url, {
      headers: { accept: 'application/json' },
      redirect: 'manual',
      signal: AbortSignal.timeout(3000),
    });
    if (config.ok && (await config.json())?.emailEnabled === false) {
      return 200;
    }
  } catch {
    // Treat unknown configuration as requiring verification.
  }
  return 403;
}
