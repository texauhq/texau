import { AuthFrame } from '../../components/AuthFrame';
import { LocalSignInFlow } from '../../components/auth/LocalSignInFlow';
import { SignInFlow } from '../../components/auth/SignInFlow';
import { authProvider } from '@/lib/edition';
import { localSessionGate, sessionClearHref } from '@/lib/localSessionGate';
import { requestHost, safeNext, sameHostPath } from '@/lib/safeNext';
import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import { auth } from '@repo/auth/server';
import { createMetadata } from '@repo/seo/metadata';
import type { Metadata } from 'next';
import dynamic from 'next/dynamic';
import { cookies, headers } from 'next/headers';
import { redirect } from 'next/navigation';

const title = 'Welcome back';
const description = 'Enter your details to sign in.';
const SignIn = dynamic(() =>
  import('@repo/auth/components/sign-in').then((mod) => mod.SignIn)
);

export const metadata: Metadata = createMetadata({ title, description });

type SignInPageProps = {
  searchParams: Promise<{ redirect_url?: string | string[] }>;
};

const SignInPage = async ({ searchParams }: SignInPageProps) => {
  const [params, headerList, jar] = await Promise.all([
    searchParams,
    headers(),
    cookies(),
  ]);
  const raw = Array.isArray(params.redirect_url)
    ? params.redirect_url[0]
    : params.redirect_url;
  const path = sameHostPath(raw, requestHost(headerList));
  const v3 = isV3({
    flag: jar.get(V3_COOKIE)?.value,
    force: jar.get(V3_FORCE_COOKIE)?.value,
  });
  // v3: /landing applies the workspace rules after sign-in (auth.js landing).
  const asked = safeNext(path, '');
  const next = v3
    ? `/landing${asked ? `?next=${encodeURIComponent(asked)}` : ''}`
    : safeNext(path);
  const signUpNext = v3 ? asked || '/about-you' : next;
  const signUpHref = `/sign-up${asked ? `?redirect_url=${encodeURIComponent(asked)}` : ''}`;
  const session = await auth();
  if (authProvider() === 'local') {
    const gate = await localSessionGate({
      userId: session.userId,
      token: await session.getToken(),
      apiBase:
        process.env.TEXAU_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL,
    });
    if (gate === 'redirect') {
      redirect(next);
    }
    if (gate === 'clear') {
      redirect(sessionClearHref(`/sign-in${asked ? `?redirect_url=${encodeURIComponent(asked)}` : ''}`));
    }
  } else if (session.userId) {
    redirect(next);
  }

  if (authProvider() === 'local') {
    return (
      <AuthFrame
        title="Sign in"
        sub="Use the account you made on this server."
      >
        <LocalSignInFlow next={next} signUpHref={signUpHref} />
      </AuthFrame>
    );
  }

  if (v3) {
    return (
      <AuthFrame
        title="Sign in"
        sub="Sign in with Google or enter your work email."
      >
        <SignInFlow
          next={next}
          signUpNext={signUpNext}
          signUpHref={signUpHref}
        />
      </AuthFrame>
    );
  }

  return (
    <main id="main-content" tabIndex={-1} className="flex justify-center items-center min-h-screen p-4 w-full">
      <SignIn forceRedirectUrl={next} signUpForceRedirectUrl={signUpNext} />
    </main>
  );
};

export default SignInPage;
