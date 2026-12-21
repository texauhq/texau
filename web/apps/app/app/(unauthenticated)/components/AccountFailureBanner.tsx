'use client';

import type { AccountFailure } from '@/lib/ensureAccount';
import { SignOutButton } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Banner } from './AuthFrame';

const TEXT: Record<
  AccountFailure,
  { title: string; body: string; action: 'sign-out' | 'retry' }
> = {
  disposable: {
    title: 'This email address cannot be used',
    body: 'Temporary addresses are not accepted. Sign out and use a work or personal address.',
    action: 'sign-out',
  },
  not_verified: {
    title: 'Verify your email first',
    body: 'Open the code we sent you, then try again.',
    action: 'retry',
  },
  already_registered: {
    title: 'This email already has an account',
    body: 'Sign out and sign in the way you did before, or contact support@texau.com.',
    action: 'sign-out',
  },
  inactive: {
    title: 'This account is not active',
    body: 'Contact TexAu support.',
    action: 'sign-out',
  },
  temporary: {
    title: 'We could not set up your account yet',
    body: 'Nothing is lost. Try again in a moment.',
    action: 'retry',
  },
};

/** Why ensureAccount failed, with the one button that helps. */
export function AccountFailureBanner({
  reason,
  onRetry,
}: {
  readonly reason: AccountFailure;
  readonly onRetry: () => void;
}) {
  const { title, body, action } = TEXT[reason];
  return (
    <Banner
      title={title}
      action={
        action === 'retry' ? (
          <Button type="button" variant="outline" size="sm" onClick={onRetry}>
            Try again
          </Button>
        ) : (
          <SignOutButton redirectUrl="/sign-in">
            <Button type="button" variant="outline" size="sm">
              Sign out
            </Button>
          </SignOutButton>
        )
      }
    >
      {body}
    </Banner>
  );
}
