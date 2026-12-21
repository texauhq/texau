'use client';

import { safeReturnUrl } from '@repo/auth/local/sameOriginPath';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { InputPassword } from '@repo/design-system/components/ui/input-password';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { type FormEvent, useRef, useState } from 'react';
import { Banner } from '../AuthFrame';
import { useAuthFields } from './useAuthFields';
import { Field } from './SignInFlow';
import { localAuthMessage, localSignIn } from './localAuthSteps';

export function LocalSignInFlow({
  next,
  signUpHref,
}: {
  next: string;
  signUpHref: string;
}) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const fields = useAuthFields();
  const { emailEnabled, allowSignup } = useCapabilities();
  const [problem, setProblem] = useState<{
    title: string;
    body?: string;
  } | null>(null);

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
      const result = await localSignIn({ email: email.trim(), password });
      if (result.ok) {
        window.location.assign(safeReturnUrl(next, '/landing'));
        return;
      }
      setProblem(localAuthMessage('signin', result));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col gap-4">
      {problem ? <Banner title={problem.title}>{problem.body}</Banner> : null}
      <form className="flex flex-col gap-4" noValidate onSubmit={onSubmit}>
        <Field
          id="local-si-email"
          label="Email"
          error={fields.error('local-si-email')}
        >
          <Input
            id="local-si-email"
            {...fields.attributes('local-si-email')}
            required
            type="email"
            autoComplete="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
        </Field>
        <Field
          id="local-si-password"
          label="Password"
          error={fields.error('local-si-password')}
        >
          <InputPassword
            id="local-si-password"
            {...fields.attributes('local-si-password')}
            required
            toggleAriaLabel="Show password"
            autoComplete="current-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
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
      </form>
      {emailEnabled ? (
        <a
          className="text-foreground text-sm underline"
          href="/forgot-password"
        >
          Forgot password?
        </a>
      ) : (
        <p className="text-muted-foreground text-sm">
          Forgot your password? Contact your admin.
        </p>
      )}
      {allowSignup ? (
        <p className="text-muted-foreground text-sm">
          New to TexAu?{' '}
          <a className="text-foreground underline" href={signUpHref}>
            Create an account
          </a>
        </p>
      ) : null}
    </div>
  );
}
