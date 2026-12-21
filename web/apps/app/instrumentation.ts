import { initializeSentry } from '@repo/observability/instrumentation';

// Same as before: Sentry starts when this module loads. register used to be
// that call's return value, which is void, so Next never invoked it.
initializeSentry();

export async function register(): Promise<void> {
  // Hosted does not install this. The auth routes are 404 there, and the
  // stamp must not touch hosted request headers.
  if (
    process.env.NEXT_RUNTIME === 'nodejs' &&
    process.env.NEXT_PUBLIC_TEXAU_EDITION === 'oss'
  ) {
    const { installPeerStamp } = await import('@repo/auth/local/peer');
    installPeerStamp();
  }
}
