'use client';

import { useClerk, useSignUp } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import { Input } from '@repo/design-system/components/ui/input';
import { InputPassword } from '@repo/design-system/components/ui/input-password';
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
import { PASSWORD_HELP, useAuthFields } from './useAuthFields';
import { LegalConsentText } from './LegalConsentText';
import { CodeField, Field } from './SignInFlow';
import { authErrorMessage, ssoCallbackUrl } from './authSteps';

type SignUpResource = NonNullable<ReturnType<typeof useSignUp>['signUp']>;
type Step = { kind: 'form' } | { kind: 'code' } | { kind: 'details' };

/** The fields this form can collect after verification. */
const DETAIL_FIELDS = new Set(['first_name', 'last_name', 'legal_accepted']);

export function SignUpFlow({
  next,
  signInNext,
  signInHref,
}: {
  /** Where a new account goes. */
  next: string;
  /** Where an existing account found through Google goes. */
  signInNext: string;
  signInHref: string;
}) {
  const { isLoaded, signUp, setActive } = useSignUp();
  // Instances with passwords off (hosted production) sign up with the email
  // code alone. Clerk exposes its settings only through this untyped getter.
  const clerk = useClerk() as {
    __unstable__environment?: {
      userSettings?: { attributes?: { password?: { enabled?: boolean } } };
    };
  };
  const passwordOn =
    clerk.__unstable__environment?.userSettings?.attributes?.password
      ?.enabled ?? true;
  const router = useRouter();
  const [step, setStep] = useState<Step>({ kind: 'form' });
  const [email, setEmail] = useState('');
  const [editingEmail, setEditingEmail] = useState(false);
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [legal, setLegal] = useState(false);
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
      setProblem(authErrorMessage(error));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  async function advance(resource: SignUpResource) {
    if (resource.status === 'complete') {
      await setActive?.({ session: resource.createdSessionId });
      router.push(next);
      return;
    }
    if (resource.unverifiedFields.includes('email_address')) {
      setStep({ kind: 'code' });
      return;
    }
    const unsupported = resource.missingFields.filter(
      (field) => !DETAIL_FIELDS.has(field)
    );
    if (unsupported.length > 0) {
      setProblem(
        `This sign-up needs details this page cannot collect yet (${unsupported.join(', ')}).`
      );
      return;
    }
    setStep({ kind: 'details' });
  }

  // Google can send a new account back here to add missing details, or a half-finished sign-up can be resumed.
  // biome-ignore lint/correctness/useExhaustiveDependencies: resume once, when Clerk is ready
  useEffect(() => {
    if (!isLoaded || !signUp?.id || signUp.status !== 'missing_requirements') {
      return;
    }
    setEmail(signUp.emailAddress ?? '');
    setFirstName(signUp.firstName ?? '');
    setLastName(signUp.lastName ?? '');
    run(() => advance(signUp));
  }, [isLoaded]);

  if (!isLoaded || !signUp) {
    return <p className="text-muted-foreground text-sm">Loading…</p>;
  }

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
  if (step.kind === 'form') {
    body = (
      <>
        <GoogleButton
          label="Sign up with Google"
          busy={busy}
          onClick={() =>
            run(() =>
              signUp.authenticateWithRedirect({
                strategy: 'oauth_google',
                redirectUrl: ssoCallbackUrl(signInNext, next),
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
            const created = await signUp.create(
              passwordOn
                ? { emailAddress: value, password }
                : { emailAddress: value }
            );
            if (created.unverifiedFields.includes('email_address')) {
              await created.prepareEmailAddressVerification({
                strategy: 'email_code',
              });
            }
            setCode('');
            await advance(created);
          })}
        >
          <Field
            id="su-email"
            label="Work email"
            error={fields.error('su-email')}
          >
            <Input
              id="su-email"
              {...fields.attributes('su-email')}
              required
              type="email"
              autoComplete="email"
              autoFocus={editingEmail}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          {passwordOn && (
            <Field
              id="su-password"
              label="Password"
              error={fields.error('su-password')}
              help={PASSWORD_HELP}
            >
              <InputPassword
                id="su-password"
                {...fields.attributes('su-password', 'su-password-help')}
                required
                minLength={8}
                toggleAriaLabel="Show password"
                autoComplete="new-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </Field>
          )}
          <p className="text-muted-foreground text-sm">
            We’ll send a verification code to this address.
          </p>
          {/* Clerk bot protection renders its check here when it is on. */}
          <div id="clerk-captcha" />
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
      </>
    );
  } else if (step.kind === 'code') {
    body = (
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={submit(async () => {
          const value = code.trim();
          await advance(
            await signUp.attemptEmailAddressVerification({ code: value })
          );
        })}
      >
        <p className="text-sm">
          We emailed a code to{' '}
          <span className="font-medium">{email.trim()}</span>. It can take a
          minute to arrive.
        </p>
        <CodeField
          id="su-code"
          fields={fields}
          label="Verification code"
          value={code}
          onChange={setCode}
        />
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Checking…' : 'Verify email'}
        </Button>
        <div className="flex flex-wrap justify-between gap-2 text-sm">
          <Button
            type="button"
            variant="link"
            className="h-auto p-0"
            disabled={busy}
            onClick={() =>
              run(async () => {
                await signUp.prepareEmailAddressVerification({
                  strategy: 'email_code',
                });
                setCode('');
                setNotice(`Sent a new code to ${email.trim()}.`);
              })
            }
          >
            Send a new code
          </Button>
          <Button
            type="button"
            variant="link"
            className="h-auto p-0"
            disabled={busy}
            onClick={() => {
              setProblem(null);
              setNotice(null);
              fields.setIssue(null);
              setEditingEmail(true);
              setStep({ kind: 'form' });
            }}
          >
            Use a different email
          </Button>
        </div>
      </form>
    );
  } else {
    const missing = new Set(signUp.missingFields);
    body = (
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={submit(async (form) => {
          const consent = form.querySelector<HTMLElement>('#su-legal');
          if (consent && !legal) {
            fields.setIssue({
              field: consent,
              message: 'Accept the terms to continue.',
            });
            return;
          }
          await advance(
            await signUp.update({
              ...(missing.has('first_name')
                ? { firstName: firstName.trim() }
                : {}),
              ...(missing.has('last_name')
                ? { lastName: lastName.trim() }
                : {}),
              ...(missing.has('legal_accepted') ? { legalAccepted: true } : {}),
            })
          );
        })}
      >
        <p className="text-sm">One more step to finish your account.</p>
        {missing.has('first_name') ? (
          <Field
            id="su-first"
            label="First name"
            error={fields.error('su-first')}
          >
            <Input
              id="su-first"
              {...fields.attributes('su-first')}
              required
              autoComplete="given-name"
              autoFocus
              value={firstName}
              onChange={(e) => setFirstName(e.target.value)}
            />
          </Field>
        ) : null}
        {missing.has('last_name') ? (
          <Field id="su-last" label="Last name" error={fields.error('su-last')}>
            <Input
              id="su-last"
              {...fields.attributes('su-last')}
              required
              autoComplete="family-name"
              autoFocus={!missing.has('first_name')}
              value={lastName}
              onChange={(e) => setLastName(e.target.value)}
            />
          </Field>
        ) : null}
        {missing.has('legal_accepted') ? (
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor="su-legal"
              className="flex items-start gap-2 text-sm"
            >
              <Checkbox
                id="su-legal"
                {...fields.attributes('su-legal')}
                autoFocus={
                  !missing.has('first_name') && !missing.has('last_name')
                }
                checked={legal}
                onCheckedChange={(value) => {
                  fields.setIssue(null);
                  setLegal(value === true);
                }}
              />
              <LegalConsentText
                termsUrl={process.env.NEXT_PUBLIC_TERMS_URL}
                privacyUrl={process.env.NEXT_PUBLIC_PRIVACY_URL}
              />
            </label>
            {fields.error('su-legal') ? (
              <p
                id="su-legal-error"
                role="alert"
                className="text-destructive text-sm"
              >
                {fields.error('su-legal')}
              </p>
            ) : null}
          </div>
        ) : null}
        <Button type="submit" disabled={busy} aria-busy={busy}>
          {busy ? 'Saving…' : 'Finish'}
        </Button>
      </form>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      {problem ? (
        <Banner title="Could not create the account">{problem}</Banner>
      ) : null}
      {notice ? <Banner kind="ok" title={notice} /> : null}
      {body}
    </div>
  );
}
