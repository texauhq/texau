import { NextResponse } from 'next/server';
import { z } from 'zod';

import { env } from '@/env';
import { isHosted } from '@/lib/edition';

export const dynamic = 'force-dynamic';

const leadSchema = z.object({
  firstName: z.string().trim().min(1).max(100),
  lastName: z.string().trim().min(1).max(100),
  email: z.string().trim().email().max(254),
  intent: z.enum(['gtm', 'api', 'desktop']),
});

function neutralizeFormula(value: string): string {
  return /^[=+\-@\t\r]/.test(value) ? `'${value}` : value;
}

export const POST = async (request: Request) => {
  if (!isHosted()) return new Response('Not found', { status: 404 });

  const webhookUrl = env.GOOGLE_SHEETS_WEBHOOK_URL;
  if (!webhookUrl) {
    return NextResponse.json(
      { error: 'Lead capture is not configured' },
      { status: 503 }
    );
  }

  let body: unknown;
  try {
    body = await request.json();
  } catch {
    return NextResponse.json(
      { error: 'Invalid JSON payload' },
      { status: 400 }
    );
  }

  const parsed = leadSchema.safeParse(body);
  if (!parsed.success) {
    return NextResponse.json(
      { error: 'Invalid lead payload' },
      { status: 400 }
    );
  }

  let response: Response;
  try {
    response = await fetch(webhookUrl, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        timestamp: new Date().toISOString(),
        firstName: neutralizeFormula(parsed.data.firstName),
        lastName: neutralizeFormula(parsed.data.lastName),
        email: neutralizeFormula(parsed.data.email),
        intent: parsed.data.intent,
      }),
      signal: AbortSignal.timeout(10_000),
    });
  } catch (error) {
    const isTimeout =
      error instanceof Error &&
      (error.name === 'TimeoutError' || error.name === 'AbortError');
    return NextResponse.json(
      { error: isTimeout ? 'Lead capture timed out' : 'Failed to record lead' },
      { status: isTimeout ? 504 : 502 }
    );
  }

  if (!response.ok) {
    return NextResponse.json(
      { error: 'Failed to record lead' },
      { status: 502 }
    );
  }

  return NextResponse.json({ ok: true });
};
