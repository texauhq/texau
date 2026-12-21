'use client';

import { safeReturnUrl } from '@repo/auth/local/sameOriginPath';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { InputPassword } from '@repo/design-system/components/ui/input-password';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { getInviteByToken, type InviteLookup } from '@/services/membersApi';
import { type FormEvent, useEffect, useRef, useState } from 'react';
import { Banner } from '../AuthFrame';
import { PASSWORD_HELP, useAuthFields } from './useAuthFields';
import { Field } from './SignInFlow';
import { localAuthMessage, localSignUp } from './localAuthSteps';

export function LocalSignUpFlow({
  next,
  signInHref,
}: {
  next: string;
  signInHref: string;
}) {
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const fields = useAuthFields();
  const { emailEnabled, allowSignup } = useCapabilities();
  const destination = new URL(
    safeReturnUrl(next, '/about-you'),
    'https://local.invalid'
  );
  const fromInvitation = destination.pathname === '/invite';
  const candidate = fromInvitation
    ? (destination.searchParams.get('token') ??
      destination.searchParams.get('inviteId'))
    : null;
  const token =
    candidate && /^[a-f0-9]{64}$/i.test(candidate) ? candidate : null;
  const [lookup, setLookup] = useState<{
    token: string;
    invite: InviteLookup | null;
    failed?: boolean;
  } | null>(null);
  const [attempt, setAttempt] = useState(0);
  const checked = lookup?.token === token ? lookup : null;
  const invite =
    checked?.invite?.status === 'pending' && checked.invite.token === token
      ? checked.invite
      : null;
  const canSignup = fromInvitation ? Boolean(invite) : allowSignup;

  useEffect(() => {
    if (!token) {
      return;
    }
    let live = true;
    getInviteByToken(token).then(
      (invite) => {
        if (live) setLookup({ token, invite });
      },
      () => {
        if (live) setLookup({ token, invite: null, failed: true });
      }
    );
    return () => {
      live = false;
    };
  }, [token, attempt]);
  const [problem, setProblem] = useState<{
    title: string;
    body?: string;
  } | null>(null);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canSignup || pending.current) {
      return;
    }
    setProblem(null);
    if (!fields.validate(event.currentTarget)) {
      return;
    }
    const first = firstName.trim();
    const last = lastName.trim();
    pending.current = true;
    setBusy(true);
    try {
      const result = await localSignUp({
        email: email.trim(),
        password,
        // The server takes one name and splits it at the first space.
        name: `${first} ${last}`,
        ...(invite ? { inviteToken: invite.token } : {}),
      });
      if (result.ok) {
        // With email set up, the account is usable only after the verify link is opened.
        window.location.assign(
          emailEnabled ? `/verify-email?next=${encodeURIComponent(next)}` : next
        );
        return;
      }
      setProblem(
        invite && result.status === 403 && result.code !== 'BAD_ORIGIN'
          ? {
              title: 'This invitation could not be used',
              body: 'Use the email address that received the invitation. If it still doesn’t work, ask your admin for a new invitation.',
            }
          : localAuthMessage('signup', result)
      );
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  if (token && !checked) {
    return (
      <p role="status" className="text-muted-foreground text-sm">
        Checking your invitation…
      </p>
    );
  }

  if (!canSignup) {
    const unavailableInvite = fromInvitation && !checked?.failed;
    return (
      <div className="flex flex-col gap-4">
        {checked?.failed ? (
          <Banner title="Could not check your invitation">
            Try again. If it still doesn’t work, ask your admin for a new
            invitation.
          </Banner>
        ) : fromInvitation ? (
          <Banner kind="warn" title="This invitation is unavailable">
            Ask your admin for a new invitation. If you already have an account,
            sign in.
          </Banner>
        ) : (
          <Banner kind="warn" title="Sign-ups are closed on this server">
            Ask your admin to create an account. If you already have one, sign
            in.
          </Banner>
        )}
        {checked?.failed ? (
          <Button
            type="button"
            onClick={() => {
              setLookup(null);
              setAttempt((count) => count + 1);
            }}
          >
            Try again
          </Button>
        ) : null}
        <Button asChild variant={checked?.failed ? 'outline' : 'default'}>
          <a href={unavailableInvite ? '/sign-in' : signInHref}>Sign in</a>
        </Button>
        {unavailableInvite && allowSignup ? (
          <a className="self-start text-sm underline" href="/sign-up">
            Create an account without this invitation
          </a>
        ) : null}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {problem ? <Banner title={problem.title}>{problem.body}</Banner> : null}
      <p className="text-muted-foreground text-sm">
        {invite
          ? emailEnabled
            ? `Use the email address that received the invitation. After verification, you can join ${invite.workspaceName}.`
            : `Use the email address that received the invitation. After creating your account, you can join ${invite.workspaceName}.`
          : emailEnabled
            ? 'We’ll email you a verification link before you set up your workspace.'
            : 'After creating your account, you’ll set up your workspace.'}
      </p>
      <form className="flex flex-col gap-4" noValidate onSubmit={onSubmit}>
        <div className="grid gap-4 min-[440px]:grid-cols-2">
          <Field
            id="local-su-first-name"
            label="First name"
            error={fields.error('local-su-first-name')}
          >
            <Input
              id="local-su-first-name"
              {...fields.attributes('local-su-first-name')}
              required
              autoComplete="given-name"
              value={firstName}
              onChange={(event) => setFirstName(event.target.value)}
            />
          </Field>
          <Field
            id="local-su-last-name"
            label="Last name"
            error={fields.error('local-su-last-name')}
          >
            <Input
              id="local-su-last-name"
              {...fields.attributes('local-su-last-name')}
              required
              autoComplete="family-name"
              value={lastName}
              onChange={(event) => setLastName(event.target.value)}
            />
          </Field>
        </div>
        <Field
          id="local-su-email"
          label="Email"
          error={fields.error('local-su-email')}
        >
          <Input
            id="local-su-email"
            {...fields.attributes('local-su-email')}
            required
            type="email"
            autoComplete="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
        </Field>
        <Field
          id="local-su-password"
          label="Password"
          error={fields.error('local-su-password')}
          help={PASSWORD_HELP}
        >
          <InputPassword
            id="local-su-password"
            {...fields.attributes(
              'local-su-password',
              'local-su-password-help'
            )}
            required
            minLength={8}
            toggleAriaLabel="Show password"
            autoComplete="new-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </Field>
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Creating account…' : 'Create account'}
        </Button>
      </form>
      <p className="text-muted-foreground text-sm">
        Already have an account?{' '}
        <a className="text-foreground underline" href={signInHref}>
          Sign in
        </a>
      </p>
    </div>
  );
}
