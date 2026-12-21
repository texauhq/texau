'use client';

import {
  type ReactElement,
  type ReactNode,
  cloneElement,
  createContext,
  isValidElement,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import type { AuthUser } from '../adapter';
import { sameOriginPath } from './sameOriginPath';
import { type LocalUser, toLocalUser } from './user';

export type { AuthUser } from '../adapter';
export type LocalAuthResult =
  | { ok: true }
  | { ok: false; status: number; code?: string; message?: string };

const REFRESH_WINDOW_MS = 60_000;

type SessionState = {
  isLoaded: boolean;
  isSignedIn: boolean;
  token: string | null;
  expiresAt: number | null;
  user: LocalUser | null;
};

type AuthContextValue = SessionState & {
  getToken: () => Promise<string | null>;
  signOut: (opts?: { redirectUrl?: string }) => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

const SIGNED_OUT: SessionState = {
  isLoaded: true,
  isSignedIn: false,
  token: null,
  expiresAt: null,
  user: null,
};

function asUser(
  value: unknown
): { id: string; email: string; name: string } | null {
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

function parseSession(raw: unknown): SessionState {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    return SIGNED_OUT;
  }
  const body = raw as Record<string, unknown>;
  if (body.signedIn !== true) {
    return SIGNED_OUT;
  }
  const record = asUser(body.user);
  const token =
    typeof body.token === 'string' && body.token ? body.token : null;
  if (!record || !token) {
    return SIGNED_OUT;
  }
  const expiresAt =
    typeof body.expiresAt === 'number' && Number.isFinite(body.expiresAt)
      ? body.expiresAt
      : null;
  return {
    isLoaded: true,
    isSignedIn: true,
    token,
    expiresAt,
    user: toLocalUser(record),
  };
}

function useAuthContext(hook: string): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) {
    throw new Error(`${hook} must be used within LocalAuthProvider`);
  }
  return value;
}

function safeAssignPath(raw: string | undefined): string {
  // safeNext rejects /sign-in, which is the correct destination after logout.
  // This only blocks an off-site or protocol-relative redirect.
  return sameOriginPath(raw, '/sign-in');
}

export function LocalAuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<SessionState>({
    isLoaded: false,
    isSignedIn: false,
    token: null,
    expiresAt: null,
    user: null,
  });
  const stateRef = useRef(state);
  stateRef.current = state;
  const inflight = useRef<Promise<SessionState> | null>(null);

  const refresh = useCallback((): Promise<SessionState> => {
    if (inflight.current) {
      return inflight.current;
    }
    const pending = (async (): Promise<SessionState> => {
      let next = SIGNED_OUT;
      try {
        const response = await fetch('/api/auth/session', {
          credentials: 'same-origin',
          cache: 'no-store',
        });
        next = response.ok ? parseSession(await response.json()) : SIGNED_OUT;
      } catch {
        next = SIGNED_OUT;
      }
      stateRef.current = next;
      setState(next);
      return next;
    })().finally(() => {
      inflight.current = null;
    });
    inflight.current = pending;
    return pending;
  }, []);

  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;

  useEffect(() => {
    refresh().catch(() => undefined);
  }, [refresh]);

  const getToken = useMemo(() => {
    return async () => {
      const current = stateRef.current;
      if (
        current.token &&
        current.expiresAt !== null &&
        current.expiresAt - Date.now() > REFRESH_WINDOW_MS
      ) {
        return current.token;
      }
      const next = await refreshRef.current();
      return next.token;
    };
  }, []);

  const signOut = useCallback(async (opts?: { redirectUrl?: string }) => {
    try {
      await fetch('/api/auth/logout', {
        method: 'POST',
        credentials: 'same-origin',
      });
    } finally {
      window.location.assign(safeAssignPath(opts?.redirectUrl));
    }
  }, []);

  const updateUser = useCallback(
    async (input: { firstName?: string; lastName?: string }) => {
      const response = await fetch('/api/auth/profile', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(input),
      });
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        const message =
          typeof body?.error === 'string'
            ? body.error
            : 'Failed to update profile.';
        // Same shape as a Clerk error, so the profile page reads it unchanged.
        throw Object.assign(new Error(message), {
          errors: [{ longMessage: message }],
        });
      }
      await refresh();
    },
    [refresh]
  );

  const value = useMemo<AuthContextValue>(
    () => ({
      ...state,
      user: state.user ? { ...state.user, update: updateUser } : null,
      getToken,
      signOut,
    }),
    [state, getToken, signOut, updateUser]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): {
  isLoaded: boolean;
  isSignedIn: boolean | undefined;
  userId: string | null;
  sessionId: null;
  getToken: () => Promise<string | null>;
  signOut: (opts?: { redirectUrl?: string }) => Promise<void>;
} {
  const ctx = useAuthContext('useAuth');
  return {
    isLoaded: ctx.isLoaded,
    isSignedIn: ctx.isLoaded ? ctx.isSignedIn : undefined,
    userId: ctx.isSignedIn ? (ctx.user?.id ?? null) : null,
    sessionId: null,
    getToken: ctx.getToken,
    signOut: ctx.signOut,
  };
}

export function useUser(): {
  isLoaded: boolean;
  isSignedIn: boolean | undefined;
  user: LocalUser | null;
} {
  const ctx = useAuthContext('useUser');
  return {
    isLoaded: ctx.isLoaded,
    isSignedIn: ctx.isLoaded ? ctx.isSignedIn : undefined,
    user: ctx.isLoaded && ctx.isSignedIn ? ctx.user : null,
  };
}

export function useSession(): {
  isLoaded: true;
  isSignedIn: boolean;
  session: null;
} {
  const ctx = useAuthContext('useSession');
  return { isLoaded: true, isSignedIn: ctx.isSignedIn, session: null };
}

export function useStableAuth(): {
  getToken: () => Promise<string | null>;
  isAuthReady: boolean;
  isSignedIn: boolean;
} {
  const ctx = useAuthContext('useStableAuth');
  return {
    getToken: ctx.getToken,
    isAuthReady: ctx.isLoaded && ctx.isSignedIn,
    isSignedIn: ctx.isSignedIn,
  };
}

export function useAuthUser(): { user: AuthUser | null; isLoaded: boolean } {
  const { user, isLoaded } = useUser();
  if (!isLoaded) {
    return { user: null, isLoaded: false };
  }
  if (!user) {
    return { user: null, isLoaded: true };
  }
  return {
    isLoaded: true,
    user: {
      id: user.id,
      email: user.primaryEmailAddress.emailAddress,
      firstName: user.firstName,
      lastName: user.lastName,
      imageUrl: user.imageUrl ? user.imageUrl : null,
    },
  };
}

export function useGetToken(): () => Promise<string | null> {
  const { getToken, isSignedIn } = useAuth();
  return async () => {
    if (!isSignedIn) {
      return null;
    }
    const token = await getToken();
    return token ?? null;
  };
}

export function useSignOut(): () => Promise<void> {
  const { signOut } = useAuth();
  return async () => {
    await signOut();
  };
}

export function useAuthClient(): {
  signOut: (opts?: { redirectUrl?: string }) => Promise<void>;
} {
  const { signOut } = useAuth();
  return { signOut };
}

export function SignOutButton({
  children,
  redirectUrl = '/sign-in',
}: {
  children?: ReactNode;
  redirectUrl?: string;
}) {
  const { signOut } = useAuth();
  const onClick = () => {
    signOut({ redirectUrl }).catch(() => undefined);
  };
  if (isValidElement(children)) {
    return cloneElement(children as ReactElement<{ onClick?: () => void }>, {
      onClick,
    });
  }
  return (
    <button type="button" onClick={onClick}>
      {children ?? 'Sign out'}
    </button>
  );
}

async function readFailure(
  response: Response
): Promise<{ code?: string; message?: string }> {
  try {
    const parsed: unknown = await response.json();
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {};
    }
    const raw = parsed as Record<string, unknown>;
    const fields: { code?: string; message?: string } = {};
    if (typeof raw.error === 'string' && raw.error) {
      fields.message = raw.error;
    }
    if (typeof raw.code === 'string' && raw.code) {
      fields.code = raw.code;
    }
    return fields;
  } catch {
    return {};
  }
}

async function postAuth(
  path: 'login' | 'signup',
  body: Record<string, string>
): Promise<LocalAuthResult> {
  let response: Response;
  try {
    response = await fetch(`/api/auth/${path}`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        accept: 'application/json',
        'content-type': 'application/json',
      },
      body: JSON.stringify(body),
    });
  } catch {
    return { ok: false, status: 0 };
  }
  if (response.ok) {
    return { ok: true };
  }
  return {
    ok: false,
    status: response.status,
    ...(await readFailure(response)),
  };
}

export function localSignIn(input: {
  email: string;
  password: string;
}): Promise<LocalAuthResult> {
  return postAuth('login', { email: input.email, password: input.password });
}

export function localSignUp(input: {
  email: string;
  password: string;
  name: string;
  inviteToken?: string;
}): Promise<LocalAuthResult> {
  const { email, password, name, inviteToken } = input;
  return postAuth('signup', {
    email,
    password,
    name,
    ...(inviteToken ? { inviteToken } : {}),
  });
}

export function useSignIn(): {
  isLoaded: false;
  signIn: undefined;
  signUp: undefined;
  setActive: undefined;
} {
  return {
    isLoaded: false,
    signIn: undefined,
    signUp: undefined,
    setActive: undefined,
  };
}

export function useSignUp(): {
  isLoaded: false;
  signIn: undefined;
  signUp: undefined;
  setActive: undefined;
} {
  return {
    isLoaded: false,
    signIn: undefined,
    signUp: undefined,
    setActive: undefined,
  };
}

// Local auth has no Clerk instance. SignUpFlow reads Clerk settings through optional chaining.
export function useClerk(): Record<string, never> {
  return {};
}

export function useReverification<T>(fn: T): T {
  return fn;
}

export function AuthenticateWithRedirectCallback(
  _props?: Record<string, unknown>
) {
  useEffect(() => {
    window.location.replace('/sign-in');
  }, []);
  return null;
}

export function isClerkAPIResponseError(_error?: unknown): boolean {
  return false;
}

export function isReverificationCancelledError(_error?: unknown): boolean {
  return false;
}

export { SignIn } from './components/sign-in';
export { SignUp } from './components/sign-up';
