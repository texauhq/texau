import { AuthFrame, MONEY } from '../../components/AuthFrame';
import { LocalSignUpFlow } from '../../components/auth/LocalSignUpFlow';
import { SignUpFlow } from '../../components/auth/SignUpFlow';
import { authProvider, isHosted } from '@/lib/edition';
import { localSessionGate, sessionClearHref } from '@/lib/localSessionGate';
import { requestHost, safeNext, sameHostPath } from '@/lib/safeNext';
import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import { auth } from '@repo/auth/server';
import { createMetadata } from '@repo/seo/metadata';
import type { Metadata } from 'next';
import dynamic from 'next/dynamic';
import { cookies, headers } from 'next/headers';
import { redirect } from 'next/navigation';

const title = 'Create an account';
const description = 'Enter your details to get started.';
const SignUp = dynamic(() =>
  import('@repo/auth/components/sign-up').then((mod) => mod.SignUp)
);

export const metadata: Metadata = createMetadata({ title, description });

type SignUpPageProps = {
  searchParams: Promise<{ redirect_url?: string | string[] }>;
};

const SignUpPage = async ({ searchParams }: SignUpPageProps) => {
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
  // v3: a new account starts at /about-you unless a safe next was asked for (auth.js sign-up).
  const next = v3 ? safeNext(path, '/about-you') : safeNext(path);
  const asked = safeNext(path, '');
  const signInHref = `/sign-in${asked ? `?redirect_url=${encodeURIComponent(asked)}` : ''}`;
  const session = await auth();
  if (authProvider() === 'local') {
    const gate = await localSessionGate({
      userId: session.userId,
      token: await session.getToken(),
      apiBase:
        process.env.TEXAU_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL,
    });
    if (gate === 'redirect') {
      redirect(safeNext(path));
    }
    if (gate === 'clear') {
      const returnTo = `/sign-up${asked ? `?redirect_url=${encodeURIComponent(asked)}` : ''}`;
      redirect(sessionClearHref(returnTo));
    }
  } else if (session.userId) {
    redirect(safeNext(path));
  }

  if (authProvider() === 'local') {
    return (
      <AuthFrame
        title="Create an account"
        sub="You need a RichAPI key to enrich rows. Your provider bills the key owner."
      >
        <LocalSignUpFlow next={next} signInHref={signInHref} />
      </AuthFrame>
    );
  }

  if (v3) {
    return (
      <AuthFrame
        title="Create an account"
        sub={
          isHosted()
            ? MONEY
            : 'You need a RichAPI key to enrich rows. Your provider bills the key owner.'
        }
      >
        <SignUpFlow
          next={next}
          signInNext={`/landing${asked ? `?next=${encodeURIComponent(asked)}` : ''}`}
          signInHref={signInHref}
        />
      </AuthFrame>
    );
  }

  return (
    <main id="main-content" tabIndex={-1} className="flex justify-center items-center min-h-screen p-4 w-full">
      <SignUp forceRedirectUrl={next} />
    </main>
  );
};

export default SignUpPage;
