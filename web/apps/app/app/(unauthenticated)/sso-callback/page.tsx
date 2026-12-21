import { authProvider } from '@/lib/edition';
import { AuthenticateWithRedirectCallback } from '@repo/auth/client';
import { redirect } from 'next/navigation';
import { ssoDestinations } from '../components/auth/authSteps';

type SsoCallbackProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

// Google returns here. Clerk finishes the sign-in, or moves a new person to sign-up, then redirects.
export default async function SsoCallbackPage({
  searchParams,
}: SsoCallbackProps) {
  if (authProvider() === 'local') {
    redirect('/sign-in');
  }
  const params = await searchParams;
  const query = new URLSearchParams();
  for (const key of ['in', 'up']) {
    const value = params[key];
    if (typeof value === 'string') {
      query.set(key, value);
    }
  }
  const to = ssoDestinations(query);
  return (
    <div className="flex min-h-screen items-center justify-center text-muted-foreground text-sm">
      <p>Signing you in…</p>
      <AuthenticateWithRedirectCallback
        signInForceRedirectUrl={to.signIn}
        signUpForceRedirectUrl={to.signUp}
        signInUrl="/sign-in"
        signUpUrl="/sign-up"
        continueSignUpUrl="/sign-up"
        firstFactorUrl="/sign-in"
        secondFactorUrl="/sign-in"
        resetPasswordUrl="/sign-in"
        verifyEmailAddressUrl="/sign-up"
      />
    </div>
  );
}
