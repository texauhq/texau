'use client';

import { SignOutButton, useAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { InputPassword } from '@repo/design-system/components/ui/input-password';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import {
  type FormEvent,
  useCallback,
  useEffect,
  useRef,
  useState,
} from 'react';
import { Banner } from '../AuthFrame';
import { Field } from './SignInFlow';
import { PASSWORD_HELP, useAuthFields } from './useAuthFields';
import { postLocalAuth } from './localAuthSteps';

function useSubmit(run: () => Promise<string | null>) {
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const fields = useAuthFields();
  const [problem, setProblem] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending.current) {
      return;
    }
    setProblem(null);
    if (!fields.validate(event.currentTarget)) {
      return;
    }
    pending.current = true;
    setBusy(true);
    try {
      const error = await run();
      if (error) {
        setProblem(error);
      } else {
        setDone(true);
      }
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  return { busy, problem, done, onSubmit, fields, edit: () => setDone(false) };
}

const backToSignIn = (
  <a className="text-foreground text-sm underline" href="/sign-in">
    Back to sign in
  </a>
);

function EmailUnavailable() {
  return (
    <div className="flex flex-col gap-4">
      <Banner kind="warn" title="Email is unavailable on this server">
        Contact your admin for help accessing your account.
      </Banner>
      {backToSignIn}
    </div>
  );
}

export function ForgotPasswordFlow() {
  const { emailEnabled } = useCapabilities();
  const [email, setEmail] = useState('');
  const [editingEmail, setEditingEmail] = useState(false);
  const { busy, problem, done, onSubmit, fields, edit } = useSubmit(() =>
    postLocalAuth('forgot', { email: email.trim() })
  );
  if (!emailEnabled) {
    return <EmailUnavailable />;
  }
  if (done) {
    return (
      <div className="flex flex-col gap-4">
        <Banner kind="ok" title="Check your email">
          If an account uses {email.trim()}, a reset link is on its way. It
          expires in 30 minutes.
        </Banner>
        <Button
          type="button"
          variant="outline"
          autoFocus
          onClick={() => {
            setEditingEmail(true);
            edit();
          }}
        >
          Use a different email
        </Button>
        {backToSignIn}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {problem ? <Banner title={problem} /> : null}
      <p className="text-muted-foreground text-sm">
        We’ll email you a link to set a new password.
      </p>
      <form className="flex flex-col gap-4" noValidate onSubmit={onSubmit}>
        <Field
          id="forgot-email"
          label="Email"
          error={fields.error('forgot-email')}
        >
          <Input
            id="forgot-email"
            {...fields.attributes('forgot-email')}
            required
            type="email"
            autoComplete="email"
            autoFocus={editingEmail}
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
        </Field>
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Sending link…' : 'Send reset link'}
        </Button>
      </form>
      {backToSignIn}
    </div>
  );
}

export function ResetPasswordFlow({ token }: { token: string }) {
  const { emailEnabled } = useCapabilities();
  const [password, setPassword] = useState('');
  const { busy, problem, done, onSubmit, fields } = useSubmit(() =>
    postLocalAuth('reset', { token, password })
  );
  if (!emailEnabled) {
    return <EmailUnavailable />;
  }
  if (!token) {
    return (
      <div className="flex flex-col gap-4">
        <Banner title="This link is incomplete">
          Open the link from the email again, or ask for a new one.
        </Banner>
        <a
          className="text-foreground text-sm underline"
          href="/forgot-password"
        >
          Send a new link
        </a>
      </div>
    );
  }
  if (done) {
    return (
      <div className="flex flex-col gap-4">
        <Banner kind="ok" title="Password changed">
          Sign in with your new password. Other devices were signed out.
        </Banner>
        <Button asChild>
          <a href="/sign-in">Sign in</a>
        </Button>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {problem ? (
        <Banner
          title={problem}
          action={
            <a className="shrink-0 underline" href="/forgot-password">
              New link
            </a>
          }
        />
      ) : null}
      <form className="flex flex-col gap-4" noValidate onSubmit={onSubmit}>
        <Field
          id="reset-password"
          label="New password"
          error={fields.error('reset-password')}
          help={PASSWORD_HELP}
        >
          <InputPassword
            id="reset-password"
            {...fields.attributes('reset-password', 'reset-password-help')}
            required
            minLength={8}
            toggleAriaLabel="Show password"
            autoComplete="new-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </Field>
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Setting password…' : 'Set password'}
        </Button>
      </form>
    </div>
  );
}

type Me = {
  id: string;
  email: string;
  isOnboarded?: boolean;
  emailVerified?: boolean;
};

// The auth provider can cache a bearer token after another tab changes the session.
async function readSession(signal?: AbortSignal) {
  const response = await fetch('/api/auth/session', {
    credentials: 'same-origin',
    cache: 'no-store',
    signal,
  });
  if (!response.ok) {
    throw new Error('Could not check the session');
  }
  const session: { signedIn?: boolean; user?: { id: string }; token?: string } =
    await response.json();
  return session.signedIn && session.user?.id && session.token
    ? { userId: session.user.id, token: session.token }
    : null;
}

function verificationRequest(
  path: string,
  token: string,
  method: 'GET' | 'POST',
  signal?: AbortSignal
) {
  return fetch(`${process.env.NEXT_PUBLIC_API_URL}${path}`, {
    method,
    headers: { authorization: `Bearer ${token}` },
    cache: 'no-store',
    signal,
  });
}

async function loadMe(token: string, signal?: AbortSignal): Promise<Me | null> {
  const response = await verificationRequest('/users/me', token, 'GET', signal);
  if (response.status === 401 || response.status === 403) {
    return null;
  }
  if (!response.ok) {
    throw new Error('Could not check verification');
  }
  return ((await response.json()) as { data: Me }).data;
}

// next comes from sign-up (already made safe by the page). Without it, a new user still has
// About you and naming the workspace ahead; /landing would skip both.
function afterVerify(me: Me | null, next: string): string {
  if (!me) {
    return `/sign-in${next ? `?redirect_url=${encodeURIComponent(next)}` : ''}`;
  }
  return next || (me.isOnboarded ? '/landing' : '/about-you');
}

/** With a token: verify it. Without one: the "check your email" step after sign-up. */
export function VerifyEmailFlow({
  token,
  next,
}: { token: string; next: string }) {
  const { emailEnabled } = useCapabilities();
  if (!emailEnabled) {
    return <EmailUnavailable />;
  }
  return token ? (
    <VerifyToken token={token} next={next} />
  ) : (
    <CheckYourEmail next={next} />
  );
}

function VerifyToken({ token, next }: { token: string; next: string }) {
  const [state, setState] = useState<'checking' | 'ok' | string>('checking');
  const { isLoaded } = useAuth();
  const [continuing, setContinuing] = useState(false);
  const [continueError, setContinueError] = useState(false);
  // Strict mode runs effects twice; the token works once.
  const sent = useRef(false);
  useEffect(() => {
    if (sent.current) {
      return;
    }
    sent.current = true;
    postLocalAuth('verify', { token }).then((error) => setState(error ?? 'ok'));
  }, [token]);

  if (state === 'checking') {
    return <p className="text-muted-foreground text-sm">Checking the link…</p>;
  }
  if (state !== 'ok') {
    return (
      <div className="flex flex-col gap-4">
        <Banner title={state}>Sign in to get a new link.</Banner>
        <Button asChild>
          <a
            href={`/verify-email${next ? `?next=${encodeURIComponent(next)}` : ''}`}
          >
            Get a new link
          </a>
        </Button>
      </div>
    );
  }
  async function continueHere() {
    setContinuing(true);
    setContinueError(false);
    try {
      const session = await readSession();
      const me = session ? await loadMe(session.token) : null;
      window.location.assign(afterVerify(me, next));
    } catch {
      setContinueError(true);
      setContinuing(false);
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <Banner kind="ok" title="Email verified">
        Return to the original Check your email tab to continue where you left
        off. If you opened the link on another device or closed that tab,
        continue here.
      </Banner>
      {continueError ? (
        <Banner title="Could not continue">Try again in a moment.</Banner>
      ) : null}
      <Button
        disabled={!isLoaded || continuing}
        aria-busy={continuing}
        onClick={continueHere}
      >
        Continue here
      </Button>
    </div>
  );
}

function CheckYourEmail({ next }: { next: string }) {
  const { isLoaded, userId } = useAuth();
  if (!isLoaded) {
    return <p className="text-muted-foreground text-sm">Loading…</p>;
  }
  return <VerificationWait next={next} userId={userId ?? null} />;
}

function VerificationWait({
  next,
  userId,
}: { next: string; userId: string | null }) {
  const [account] = useState(userId);
  const [sessionEnded, setSessionEnded] = useState(false);
  const [me, setMe] = useState<Me | null | undefined>(undefined);
  const [note, setNote] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController | null>(null);

  const run = useCallback(
    async (action: 'check' | 'manual' | 'resend') => {
      if (!account || userId !== account || sessionEnded || request.current) {
        return;
      }
      const controller = new AbortController();
      const { signal } = controller;
      request.current = controller;
      setBusy(true);
      if (action !== 'check') {
        setNote(null);
      }
      try {
        const session = await readSession(signal);
        if (signal.aborted) {
          return;
        }
        if (session?.userId !== account) {
          setSessionEnded(true);
          return;
        }
        if (action === 'resend') {
          const response = await verificationRequest(
            '/auth/verify/resend',
            session.token,
            'POST',
            signal
          );
          if (!signal.aborted) {
            setNote(
              response.ok
                ? 'Sent a new verification link.'
                : 'Could not send the email. Try again in a minute.'
            );
          }
          return;
        }

        const fresh = await loadMe(session.token, signal);
        if (signal.aborted) {
          return;
        }
        if (fresh && fresh.id !== account) {
          setSessionEnded(true);
          return;
        }
        if (fresh?.emailVerified) {
          // The cookie can change while the backend request is in flight.
          const current = await readSession(signal);
          if (!signal.aborted) {
            if (current?.userId === account) {
              window.location.assign(afterVerify(fresh, next));
            } else {
              setSessionEnded(true);
            }
          }
          return;
        }
        setMe(fresh);
        if (action === 'manual') {
          setNote(
            'Not verified yet. Open the link in the email, then try again.'
          );
        }
      } catch {
        if (!signal.aborted) {
          setNote(
            action === 'resend'
              ? 'Could not send the email. Try again in a minute.'
              : 'Could not check verification. Try again.'
          );
        }
      } finally {
        if (request.current === controller) {
          request.current = null;
          setBusy(false);
        }
      }
    },
    [account, next, sessionEnded, userId]
  );

  useEffect(() => {
    void run('check');
    function recheck() {
      if (document.visibilityState === 'visible') {
        void run('check');
      }
    }
    window.addEventListener('focus', recheck);
    document.addEventListener('visibilitychange', recheck);
    return () => {
      window.removeEventListener('focus', recheck);
      document.removeEventListener('visibilitychange', recheck);
      request.current?.abort();
      request.current = null;
    };
  }, [run]);

  if (sessionEnded || userId !== account) {
    return (
      <div className="flex flex-col gap-4">
        <Banner kind="warn" title="Your session changed">
          Sign in with the account you were verifying.
        </Banner>
        <div className="flex flex-wrap gap-3">
          <SignOutButton redirectUrl="/sign-in">
            <Button>Sign out to switch accounts</Button>
          </SignOutButton>
          <Button asChild variant="outline">
            <a href="/sign-in">Sign in</a>
          </Button>
        </div>
      </div>
    );
  }
  if (!userId || me === null) {
    return (
      <Button asChild>
        <a href={afterVerify(null, next)}>Sign in</a>
      </Button>
    );
  }
  if (me === undefined && !note) {
    return <p className="text-muted-foreground text-sm">Loading…</p>;
  }

  return (
    <div className="flex flex-col gap-4">
      {me ? (
        <p className="text-sm">
          We sent a link to <strong>{me.email}</strong>. Open it, then return to
          this Check your email tab to continue. We’ll check automatically. The
          link expires in 24 hours.
        </p>
      ) : null}
      {note ? <Banner kind="warn" title={note} /> : null}
      <Button disabled={busy} onClick={() => run('manual')}>
        I've verified my email
      </Button>
      <div className="flex items-center gap-4 text-sm">
        {me ? (
          <Button
            variant="link"
            className="h-auto p-0"
            disabled={busy}
            onClick={() => run('resend')}
          >
            Resend link
          </Button>
        ) : null}
        <SignOutButton>
          <Button variant="link" className="h-auto p-0">
            Sign out
          </Button>
        </SignOutButton>
      </div>
    </div>
  );
}
