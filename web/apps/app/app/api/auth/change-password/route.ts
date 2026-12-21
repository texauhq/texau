import { authProvider } from '@/lib/edition';
import { createChangePasswordHandler } from './handler';

export const dynamic = 'force-dynamic';

const handler = createChangePasswordHandler({
  apiBase: () =>
    process.env.TEXAU_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL,
  appUrl: () => process.env.NEXT_PUBLIC_APP_URL,
  trustProxy: () => process.env.TEXAU_TRUSTED_PROXY === '1',
});

export function POST(request: Request): Promise<Response> {
  if (authProvider() !== 'local') {
    return Promise.resolve(
      Response.json({ error: 'Not found' }, { status: 404 })
    );
  }
  return handler(request);
}
