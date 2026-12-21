'use client';

import * as authClient from '@repo/auth/client';

// The hosted client module does not export these names. tsc and a hosted
// build check that module. The oss build aliases this specifier to the local
// adapter, which does export them.
type LocalAuthClient = {
  localSignIn: (input: {
    email: string;
    password: string;
  }) => Promise<LocalAuthResult>;
  localSignUp: typeof import('@repo/auth/local/client').localSignUp;
};

const localAuth = authClient as unknown as LocalAuthClient;

export type LocalAuthResult =
  | { ok: true }
  | { ok: false; status: number; code?: string; message?: string };

type LocalAuthFailure = Extract<LocalAuthResult, { ok: false }>;

export function localSignIn(input: {
  email: string;
  password: string;
}): Promise<LocalAuthResult> {
  return localAuth.localSignIn(input);
}

export function localSignUp(
  input: Parameters<LocalAuthClient['localSignUp']>[0]
): Promise<LocalAuthResult> {
  return localAuth.localSignUp(input);
}

export function localAuthMessage(
  kind: 'signin' | 'signup',
  result: LocalAuthFailure
): { title: string; body?: string } {
  if (result.code === 'BAD_ORIGIN') {
    return {
      title: 'This page is not the address this server was built for.',
      body: 'The proxy must pass the original Host, or the image must be built with that address.',
    };
  }
  if (kind === 'signup' && result.status === 403 && result.code !== 'BAD_ORIGIN') {
    return {
      title: 'Sign-ups are closed on this server',
      body: 'Ask the person who runs it to create your account.',
    };
  }
  if (kind === 'signin' && result.status === 401) {
    return {
      title:
        'That email and password do not match an account on this server.',
    };
  }
  if (kind === 'signup' && result.status === 409) {
    return {
      title: 'An account already uses this email. Sign in instead.',
    };
  }
  if (result.status === 429) {
    return { title: 'Too many tries. Wait a minute, then try again.' };
  }
  if (result.status === 400) {
    return { title: result.message ?? 'Check the details, then try again.' };
  }
  if (result.status === 0 || result.status >= 500) {
    return { title: 'Could not reach the server. Try again.' };
  }
  return { title: result.message ?? 'Something went wrong. Try again.' };
}

/** Forgot, reset and verify: POST to the local auth route. Returns the error text, or null on success. */
export async function postLocalAuth(
  action: 'forgot' | 'reset' | 'verify',
  body: Record<string, string>
): Promise<string | null> {
  try {
    const res = await fetch(`/api/auth/${action}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    });
    if (res.ok) {
      return null;
    }
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    return data.error || 'Something went wrong. Try again.';
  } catch {
    return 'Could not reach the server.';
  }
}
