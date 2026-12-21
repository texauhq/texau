import { lookup } from 'node:dns/promises';
import { auth } from '@repo/auth/server';
import { log } from '@repo/observability/log';
import { NextResponse } from 'next/server';
import { authProvider } from '@/lib/edition';
import {
  type PinnedResponse,
  type ResolvedAddress,
  pinnedRequest,
  vettedAddresses,
} from './guard';
import { ossHttpTestSessionStatus } from './session';

interface TestHttpRequest {
  url: string;
  method: string;
  headers?: Record<string, string>;
  body?: string;
}

interface TestHttpResponse {
  status: number;
  body: unknown;
}

const ALLOWED_METHODS = new Set([
  'GET',
  'POST',
  'PUT',
  'PATCH',
  'DELETE',
]);
const REQUEST_TIMEOUT_MS = 15_000;
const MAX_RESPONSE_BYTES = 5 * 1024 * 1024; // 5MB

function unauthorized(): NextResponse {
  return NextResponse.json({ error: 'Unauthorized' }, { status: 401 });
}

// Hosted Clerk already verified the session. Oss must not treat the unsigned
// tx_user cookie as permission to fetch a caller-supplied URL.
async function authorize(): Promise<NextResponse | null> {
  const { userId, getToken } = await auth();
  if (authProvider() === 'clerk') {
    return userId ? null : unauthorized();
  }
  const token = userId ? await getToken() : null;
  const status = await ossHttpTestSessionStatus({
    token,
    apiBase:
      process.env.TEXAU_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL,
  });
  if (status === 403) {
    return NextResponse.json({ error: 'Email verification required' }, { status });
  }
  return status === 200 ? null : unauthorized();
}

function failure(result: PinnedResponse): NextResponse {
  if (result.ok) {
    return NextResponse.json(
      { error: 'Failed to execute HTTP test request' },
      { status: 500 }
    );
  }
  if (result.reason === 'timeout') {
    return NextResponse.json(
      { error: 'Request to target URL timed out' },
      { status: 504 }
    );
  }
  if (result.reason === 'redirect') {
    return NextResponse.json(
      { error: 'Redirects are not followed by the test API' },
      { status: 502 }
    );
  }
  if (result.reason === 'too-large') {
    return NextResponse.json(
      { error: 'Response body exceeds maximum allowed size' },
      { status: 502 }
    );
  }
  return NextResponse.json(
    { error: 'Failed to execute HTTP test request' },
    { status: 500 }
  );
}

export const POST = async (request: Request): Promise<NextResponse> => {
  try {
    // Oss operators can turn the proxy off. Hosted ignores the switch.
    if (authProvider() !== 'clerk' && process.env.TEXAU_HTTP_TEST === '0') {
      return NextResponse.json({ error: 'Not found' }, { status: 404 });
    }

    const rejected = await authorize();
    if (rejected) {
      return rejected;
    }

    const body = (await request.json()) as TestHttpRequest;
    const { url, method, headers = {}, body: requestBody } = body;

    if (!url || !method) {
      return NextResponse.json(
        { error: 'Missing required fields: url and method' },
        { status: 400 }
      );
    }

    const upperMethod = method.toUpperCase();
    if (!ALLOWED_METHODS.has(upperMethod)) {
      return NextResponse.json(
        { error: `Method ${upperMethod} is not allowed` },
        { status: 400 }
      );
    }

    let records: ResolvedAddress[];
    try {
      const parsed = new URL(url);
      if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
        return NextResponse.json(
          { error: 'Only http and https URLs are allowed' },
          { status: 400 }
        );
      }
      records = await vettedAddresses(parsed.hostname, async (hostname) => {
        const found = await lookup(hostname, { all: true });
        return found.map((record) => ({
          address: record.address,
          family: record.family,
        }));
      });
    } catch (error) {
      return NextResponse.json(
        { error: error instanceof Error ? error.message : 'Invalid URL' },
        { status: 400 }
      );
    }

    let res: PinnedResponse;
    try {
      res = await pinnedRequest({
        url,
        method: upperMethod,
        headers,
        body: requestBody,
        records,
        timeoutMs: REQUEST_TIMEOUT_MS,
        maxBytes: MAX_RESPONSE_BYTES,
      });
    } catch (error) {
      if (error instanceof Error && error.name === 'TimeoutError') {
        return NextResponse.json(
          { error: 'Request to target URL timed out' },
          { status: 504 }
        );
      }
      throw error;
    }

    if (!res.ok) {
      return failure(res);
    }

    let responseBody: unknown;
    try {
      responseBody = res.contentType.includes('application/json')
        ? JSON.parse(res.body)
        : res.body;
    } catch {
      responseBody = null;
    }

    const testResponse: TestHttpResponse = {
      status: res.status,
      body: responseBody,
    };

    return NextResponse.json(testResponse);
  } catch (error) {
    log.error('HTTP test request failed', { error });
    return NextResponse.json(
      { error: 'Failed to execute HTTP test request' },
      { status: 500 }
    );
  }
};
