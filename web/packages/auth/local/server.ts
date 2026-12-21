import 'server-only';

import { headers } from 'next/headers';
import { redirect } from 'next/navigation';
import type { AuthUser } from '../adapter';
import { RETURN_URL_HEADER } from './middleware';
import { safeReturnUrl } from './sameOriginPath';
import { type LocalSession, cookieGetter, isSecureRequest, readSession } from './session';
import { type LocalUser, toLocalUser } from './user';

export type { AuthUser } from '../adapter';
export { authProxy } from './middleware';

async function loadSession(): Promise<LocalSession | null> {
  const headerList = await headers();
  const secure = isSecureRequest({ headers: headerList }, process.env.NEXT_PUBLIC_APP_URL);
  return readSession(cookieGetter(headerList.get('cookie')), secure);
}

async function readReturnUrl(): Promise<string | null> {
  try {
    const headerList = await headers();
    return headerList.get(RETURN_URL_HEADER);
  } catch {
    return null;
  }
}

export async function auth(): Promise<{
  userId: string | null;
  sessionId: null;
  getToken: () => Promise<string | null>;
  redirectToSignIn: (opts?: { returnBackUrl?: string }) => never;
}> {
  const [session, headerReturnUrl] = await Promise.all([
    loadSession(),
    readReturnUrl(),
  ]);
  return {
    userId: session?.user.id ?? null,
    sessionId: null,
    getToken: async () => session?.token ?? null,
    redirectToSignIn(opts?: { returnBackUrl?: string }): never {
      const candidate =
        opts?.returnBackUrl !== undefined
          ? opts.returnBackUrl
          : headerReturnUrl;
      const target = safeReturnUrl(candidate);
      if (target) {
        redirect(`/sign-in?redirect_url=${encodeURIComponent(target)}`);
      }
      redirect('/sign-in');
    },
  };
}

export async function currentUser(): Promise<LocalUser | null> {
  const session = await loadSession();
  if (!session) {
    return null;
  }
  return toLocalUser(session.user);
}

export async function getAuthUser(): Promise<AuthUser | null> {
  const session = await loadSession();
  if (!session) {
    return null;
  }
  const user = toLocalUser(session.user);
  return {
    id: user.id,
    email: user.primaryEmailAddress.emailAddress,
    firstName: user.firstName,
    lastName: user.lastName,
    imageUrl: null,
  };
}

export async function getServerToken(): Promise<string | null> {
  const session = await loadSession();
  return session?.token ?? null;
}
