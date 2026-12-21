import { ossSessionAccepted } from '@/app/api/http-test/session';

export type SessionGate = 'form' | 'redirect' | 'clear';

// A cookie the backend rejects must not redirect into the app. Clear it and
// show the form. No cookie means the form. An accepted token may redirect.
export async function localSessionGate(opts: {
  userId: string | null;
  token: string | null;
  apiBase: string | undefined;
  fetchImpl?: typeof fetch;
}): Promise<SessionGate> {
  if (!opts.userId) {
    return 'form';
  }
  const accepted = await ossSessionAccepted({
    token: opts.token,
    apiBase: opts.apiBase,
    fetchImpl: opts.fetchImpl,
  });
  return accepted ? 'redirect' : 'clear';
}

export function sessionClearHref(returnTo: string): string {
  return `/api/auth/clear?next=${encodeURIComponent(returnTo)}`;
}
