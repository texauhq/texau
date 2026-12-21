import { authProxy } from '@repo/auth/middleware';
import {
  noseconeMiddleware,
  noseconeOptions,
  noseconeOptionsWithToolbar,
} from '@repo/security/middleware';
import { type NextMiddleware, NextResponse } from 'next/server';
import { env } from './env';

const securityHeaders = noseconeMiddleware({
  ...(env.FLAGS_SECRET ? noseconeOptionsWithToolbar : noseconeOptions),
  // The OAuth form needs an Origin header. Keep paths and queries out of referrers.
  referrerPolicy: { policy: ['strict-origin'] },
});

const GUARDED_PATHS = new Set(['/select-workspace', '/invite/accept']);

export default authProxy(async (auth, request) => {
  const { pathname, search } = request.nextUrl;
  if (GUARDED_PATHS.has(pathname)) {
    const { userId } = await auth();
    if (!userId) {
      const signIn = request.nextUrl.clone();
      signIn.pathname = '/sign-in';
      signIn.search = '';
      // Keep the path and query. Clerk's returnBackUrl is an absolute URL.
      signIn.searchParams.set('redirect_url', `${pathname}${search}`);
      return NextResponse.redirect(signIn);
    }
  }
  return securityHeaders();
}) as unknown as NextMiddleware;

export const config = {
  matcher: [
    // Skip Next.js internals and all static files, unless found in search params
    '/((?!_next|[^?]*\\.(?:html?|css|js(?!on)|jpe?g|webp|png|gif|svg|ttf|woff2?|ico|csv|docx?|xlsx?|zip|webmanifest)).*)',
    // Always run for API routes
    '/(api|trpc)(.*)',
  ],
};
