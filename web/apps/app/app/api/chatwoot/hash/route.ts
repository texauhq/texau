import { currentUser } from '@repo/auth/server';
import { createHmac } from 'crypto';
import { NextResponse } from 'next/server';

import { env } from '@/env';
import { isHosted } from '@/lib/edition';

export const dynamic = 'force-dynamic';

export const GET = async () => {
  if (!isHosted()) return new Response('Not found', { status: 404 });

  const user = await currentUser();

  if (!user) {
    return new Response('Unauthorized', {
      status: 401,
      headers: {
        'Cache-Control': 'private, no-store',
      },
    });
  }

  const secret = env.CHATWOOT_HMAC_SECRET;
  if (!secret) {
    return NextResponse.json(
      { error: 'Chatwoot HMAC not configured' },
      {
        status: 503,
        headers: {
          'Cache-Control': 'private, no-store',
        },
      }
    );
  }

  const hash = createHmac('sha256', secret).update(user.id).digest('hex');

  return NextResponse.json(
    { hash },
    {
      headers: {
        'Cache-Control': 'private, no-store',
      },
    }
  );
};
