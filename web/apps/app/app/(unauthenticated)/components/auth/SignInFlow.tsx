'use client';

import { useSignIn } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { InputPassword } from '@repo/design-system/components/ui/input-password';
import { Label } from '@repo/design-system/components/ui/label';
import { useRouter } from 'next/navigation';
import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from 'react';
import { Banner } from '../AuthFrame';
import { GoogleButton, OrDivider } from './GoogleButton';
import { type AuthFields, PASSWORD_HELP, useAuthFields } from './useAuthFields';
import {
  authErrorCode,
  authErrorMessage,
  firstFactorOptions,
  preferredSecondFactor,
  ssoCallbackUrl,
} from './authSteps';

type SignInResource = NonNullable<ReturnType<typeof useSignIn>['signIn']>;
type SecondStrategy = 'totp' | 'phone_code' | 'email_code' | 'backup_code';

type Step =
  | { kind: 'email' }
  | { kind: 'password' }
  | { kind: 'code' }
  | { kind: 'second'; strategy: SecondStrategy; sentTo?: string }
  | { kind: 'reset-code' }
  | { kind: 'new-password' };

const SECOND_COPY: Record<
  SecondStrategy,
  { label: string; help: (to?: string) => string }
> = {
  totp: {
    label: 'Authenticator code',
    help: () => 'Enter the 6-digit code from your authenticator app.',
  },
  phone_code: {
    label: 'Text message code',
    help: (to) => `We texted a code to ${to ?? 'your phone'}.`,
  },
  email_code: {
    label: 'Email code',
    help: (to) => `We emailed a code to ${to ?? 'you'}.`,
  },
  backup_code: {
    label: 'Backup code',
    help: () =>
      'Enter one of the backup codes you saved when you set up two-step verification.',
  },
};

export function SignInFlow({
  next,
  signUpNext,
  signUpHref,
}: {
  /** Where a finished sign-in goes. */
  next: string;
  /** Where a new account made through Google goes. */
  signUpNext: string;
  signUpHref: string;
}) {
  const { isLoaded, signIn, setActive } = useSignIn();
  const router = useRouter();
  const [step, setStep] = useState<Step>({ kind: 'email' });
  const [email, setEmail] = useState('');
  const [editingEmail, setEditingEmail] = useState(false);
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const fields = useAuthFields();
  const [notice, setNotice] = useState<string | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  async function run(task: () => Promise<void>) {
    if (pending.current) {
      return;
    }
    pending.current = true;
    setBusy(true);
    setProblem(null);
    setNotice(null);
    try {
      await task();
    } catch (error) {
      if (authErrorCode(error) === 'session_exists') {
        router.push(next);
        return;
      }
      setProblem(authErrorMessage(error));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  async function startSecondFactor(
    resource: SignInResource,
    only?: SecondStrategy
  ) {
    const factors = resource.supportedSecondFactors ?? [];
    const factor = only
      ? factors.find((f) => f.strategy === only)
      : preferredSecondFactor(factors);
    if (!factor) {
      setProblem(
        'Two-step verification is on, but no method this page supports is set up.'
      );
      return;
    }
    const strategy = factor.strategy as SecondStrategy;
    if (strategy === 'phone_code') {
      await resource.prepareSecondFactor({
        strategy,
        phoneNumberId:
          'phoneNumberId' in factor ? factor.phoneNumberId : undefined,
      });
    } else if (strategy === 'email_code') {
      await resource.prepareSecondFactor({
        strategy,
        emailAddressId:
          'emailAddressId' in factor ? factor.emailAddressId : undefined,
      });
    }
    setCode('');
    setStep({
      kind: 'second',
      strategy,
      sentTo: 'safeIdentifier' in factor ? factor.safeIdentifier : undefined,
    });
  }

  async function sendEmailCode(resource: SignInResource) {
    const factor = firstFactorOptions(resource.supportedFirstFactors).emailCode;
    if (!factor?.emailAddressId) {
      setProblem('This account cannot get a sign-in code by email.');
      return;
    }
    await resource.prepareFirstFactor({
      strategy: 'email_code',
      emailAddressId: factor.emailAddressId,
    });
    setCode('');
    setStep({ kind: 'code' });
  }

  // One place decides the next screen from Clerk's status.
  async function advance(resource: SignInResource) {
    switch (resource.status) {
      case 'complete':
        await setActive?.({ session: resource.createdSessionId });
        router.push(next);
        return;
      case 'needs_first_factor': {
        const options = firstFactorOptions(resource.supportedFirstFactors);
        if (options.password) {
          setStep({ kind: 'password' });
        } else if (options.emailCode) {
          await sendEmailCode(resource);
        } else {
          setProblem(
            'This account signs in a way this page does not support. Try Continue with Google.'
          );
        }
        return;
      }
      case 'needs_second_factor':
        await startSecondFactor(resource);
        return;
      case 'needs_new_password':
        setPassword('');
        setStep({ kind: 'new-password' });
        return;
      default:
        setProblem('Sign-in did not finish. Start again.');
        setStep({ kind: 'email' });
    }
  }

  // Clerk can send people back here mid sign-in, for example Google followed by two-step verification.
  // biome-ignore lint/correctness/useExhaustiveDependencies: resume once, when Clerk is ready
  useEffect(() => {
    if (!isLoaded || !signIn?.id) {
      return;
    }
    if (
      signIn.status === 'needs_second_factor' ||
      signIn.status === 'needs_new_password'
    ) {
      run(() => advance(signIn));
    }
  }, [isLoaded]);

  if (!isLoaded || !signIn) {
    return <p className="text-muted-foreground text-sm">Loading…</p>;
  }

  const options = firstFactorOptions(signIn.supportedFirstFactors);
  const differentEmail = (
    <Button
      type="button"
      variant="link"
      className="h-auto self-start p-0 text-sm"
      disabled={busy}
      onClick={() => {
        setProblem(null);
        setNotice(null);
        fields.setIssue(null);
        setPassword('');
        setCode('');
        setEditingEmail(true);
        setStep({ kind: 'email' });
      }}
    >
      Use a different email
    </Button>
  );

  const submit =
    (task: (form: HTMLFormElement) => Promise<void>) =>
    (event: FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      if (pending.current) {
        return;
      }
      const form = event.currentTarget;
      setProblem(null);
      setNotice(null);
      if (fields.validate(form)) {
        run(() => task(form));
      }
    };

  let body: ReactNode;
  if (step.kind === 'email') {
    body = (
      <>
        <GoogleButton
          label="Continue with Google"
          busy={busy}
          onClick={() =>
            run(() =>
              signIn.authenticateWithRedirect({
                strategy: 'oauth_google',
                redirectUrl: ssoCallbackUrl(next, signUpNext),
                redirectUrlComplete: next,
              })
            )
          }
        />
        <OrDivider />
        <form
          className="flex flex-col gap-4"
          noValidate
          onSubmit={submit(async () => {
            const value = email.trim();
            await advance(await signIn.create({ identifier: value }));
          })}
        >
          <Field
            id="si-email"
            label="Work email"
            error={fields.error('si-email')}
          >
            <Input
              id="si-email"
              {...fields.attributes('si-email')}
              required
              type="email"
              autoComplete="email"
              autoFocus={editingEmail}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <Button type="submit" disabled={busy} aria-busy={busy}>
            {busy ? 'Checking…' : 'Continue with email'}
          </Button>
        </form>
        <p className="text-muted-foreground text-sm">
          New to TexAu?{' '}
          <a className="text-foreground underline" href={signUpHref}>
            Create an account
          </a>
        </p>
      </>
    );
  } else if (step.kind === 'password') {
    body = (
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={submit(async () => {
          await advance(
            await signIn.attemptFirstFactor({ strategy: 'password', password })
          );
        })}
      >
        <SignedInAs email={email} action={differentEmail} />
        <Field
          id="si-password"
          label="Password"
          error={fields.error('si-password')}
        >
          <InputPassword
            id="si-password"
            {...fields.attributes('si-password')}
            required
            toggleAriaLabel="Show password"
            autoComplete="current-password"
            autoFocus
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        <Button
          type="submit"
          variant="secondary"
          className="hover:bg-[color-mix(in_srgb,var(--secondary)_88%,black)]"
          disabled={busy}
          aria-busy={busy}
        >
          {busy ? 'Signing in…' : 'Sign in'}
        </Button>
        <div className="flex flex-wrap justify-between gap-2 text-sm">
          {options.emailCode ? (
            <Button
              type="button"
              variant="link"
              className="h-auto p-0"
              disabled={busy}
              onClick={() => run(() => sendEmailCode(signIn))}
            >
              Email me a code instead
            </Button>
          ) : null}
          {options.reset ? (
            <Button
              type="button"
              variant="link"
              className="h-auto p-0"
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await signIn.create({
                    strategy: 'reset_password_email_code',
                    identifier: email.trim(),
                  });
                  setCode('');
                  setStep({ kind: 'reset-code' });
                })
              }
            >
              Forgot password?
            </Button>
          ) : null}
        </div>
      </form>
    );
  } else if (step.kind === 'code' || step.kind === 'reset-code') {
    const reset = step.kind === 'reset-code';
    body = (
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={submit(async () => {
          const value = code.trim();
          await advance(
            await signIn.attemptFirstFactor({
              strategy: reset ? 'reset_password_email_code' : 'email_code',
              code: value,
            })
          );
        })}
      >
        <SignedInAs email={email} action={differentEmail} />
        <p className="text-sm">
          {reset
            ? 'We emailed a code to reset your password.'
            : 'We emailed you a sign-in code.'}{' '}
          It can take a minute to arrive.
        </p>
        <CodeField
          id="si-code"
          label="Code"
          value={code}
          onChange={setCode}
          fields={fields}
        />
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Checking…' : 'Continue'}
        </Button>
        <Button
          type="button"
          variant="link"
          className="h-auto self-start p-0 text-sm"
          disabled={busy}
          onClick={() =>
            run(async () => {
              if (reset) {
                await signIn.create({
                  strategy: 'reset_password_email_code',
                  identifier: email.trim(),
                });
              } else {
                await sendEmailCode(signIn);
              }
              setCode('');
              setNotice(`Sent a new code to ${email.trim()}.`);
            })
          }
        >
          Send a new code
        </Button>
      </form>
    );
  } else if (step.kind === 'second') {
    const copy = SECOND_COPY[step.strategy];
    const hasBackup = (signIn.supportedSecondFactors ?? []).some(
      (f) => f.strategy === 'backup_code'
    );
    body = (
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={submit(async () => {
          const value = code.trim();
          await advance(
            await signIn.attemptSecondFactor({
              strategy: step.strategy,
              code: value,
            })
          );
        })}
      >
        <p className="font-medium text-sm">Two-step verification</p>
        <p className="text-sm">{copy.help(step.sentTo)}</p>
        <CodeField
          id="si-2fa"
          key={step.strategy}
          fields={fields}
          label={copy.label}
          value={code}
          onChange={setCode}
          numeric={step.strategy !== 'backup_code'}
        />
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Checking…' : 'Verify'}
        </Button>
        <div className="flex flex-wrap justify-between gap-2 text-sm">
          {step.strategy === 'phone_code' || step.strategy === 'email_code' ? (
            <Button
              type="button"
              variant="link"
              className="h-auto p-0"
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await startSecondFactor(signIn, step.strategy);
                  setNotice('Sent a new verification code.');
                })
              }
            >
              Send a new code
            </Button>
          ) : null}
          {hasBackup && step.strategy !== 'backup_code' ? (
            <Button
              type="button"
              variant="link"
              className="h-auto p-0"
              disabled={busy}
              onClick={() => {
                setCode('');
                setProblem(null);
                setNotice(null);
                fields.setIssue(null);
                setStep({ kind: 'second', strategy: 'backup_code' });
              }}
            >
              Use a backup code
            </Button>
          ) : null}
        </div>
      </form>
    );
  } else {
    body = (
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={submit(async () => {
          await advance(
            await signIn.resetPassword({
              password,
              signOutOfOtherSessions: true,
            })
          );
        })}
      >
        <p className="text-sm">
          Choose a new password. Other devices are signed out.
        </p>
        <Field
          id="si-new"
          label="New password"
          error={fields.error('si-new')}
          help={PASSWORD_HELP}
        >
          <InputPassword
            id="si-new"
            {...fields.attributes('si-new', 'si-new-help')}
            required
            minLength={8}
            toggleAriaLabel="Show password"
            autoComplete="new-password"
            autoFocus
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Saving…' : 'Save and sign in'}
        </Button>
      </form>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {problem ? <Banner title="Could not sign in">{problem}</Banner> : null}
      {notice ? <Banner kind="ok" title={notice} /> : null}
      {body}
    </div>
  );
}

export function Field({
  id,
  label,
  children,
  error,
  help,
}: {
  id: string;
  label: string;
  children: ReactNode;
  error?: string;
  help?: string;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {help && !error ? (
        <p id={`${id}-help`} className="text-muted-foreground text-xs">
          {help}
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-error`} role="alert" className="text-destructive text-sm">
          {error}
        </p>
      ) : null}
    </div>
  );
}

export function CodeField({
  id,
  label,
  value,
  onChange,
  numeric = true,
  fields,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  numeric?: boolean;
  fields: AuthFields;
}) {
  return (
    <Field id={id} label={label} error={fields.error(id)}>
      <Input
        id={id}
        {...fields.attributes(id)}
        required
        autoFocus
        autoComplete="one-time-code"
        inputMode={numeric ? 'numeric' : 'text'}
        spellCheck={false}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

function SignedInAs({ email, action }: { email: string; action: ReactNode }) {
  return (
    <div className="flex flex-col gap-1 text-sm">
      <span className="text-muted-foreground">
        Signing in as <span className="text-foreground">{email.trim()}</span>
      </span>
      {action}
    </div>
  );
}
