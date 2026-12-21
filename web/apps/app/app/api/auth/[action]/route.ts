import { authProvider } from '@/lib/edition';
import { createAuthRoutes } from '@repo/auth/local/routes';

export const dynamic = 'force-dynamic';

const localRoutes = createAuthRoutes({
  apiBase: () =>
    process.env.TEXAU_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL,
  appUrl: () => process.env.NEXT_PUBLIC_APP_URL,
  // Set only when a proxy in front of Next overwrites X-Forwarded-For.
  // Unset, the route forwards the socket peer address instead.
  trustProxy: () => process.env.TEXAU_TRUSTED_PROXY === '1',
});

function notFound(): Response {
  return Response.json({ error: 'Not found' }, { status: 404 });
}

export function POST(
  request: Request,
  ctx: { params: Promise<{ action: string }> }
): Promise<Response> {
  if (authProvider() !== 'local') {
    return Promise.resolve(notFound());
  }
  return localRoutes.POST(request, ctx);
}

export function GET(
  request: Request,
  ctx: { params: Promise<{ action: string }> }
): Promise<Response> {
  if (authProvider() !== 'local') {
    return Promise.resolve(notFound());
  }
  return localRoutes.GET(request, ctx);
}
