import type { NextRequest } from 'next/server';
import { sameOriginPath } from './sameOriginPath';
import { cookieGetter, isSecureRequest, readSession } from './session';

export const RETURN_URL_HEADER = 'x-texau-return-url';

const OVERRIDE_HEADERS = 'x-middleware-override-headers';
const REQUEST_HEADER_PREFIX = 'x-middleware-request-';

function attachReturnUrlHeader(
  response: Response,
  request: NextRequest,
  returnUrl: string
): void {
  if (response.headers.get('x-middleware-next') !== '1') {
    return;
  }
  const existing = response.headers.get(OVERRIDE_HEADERS);
  const keys = new Set<string>(
    existing
      ? existing
          .split(',')
          .map((key) => key.trim().toLowerCase())
          .filter(Boolean)
      : [...request.headers.keys()]
  );
  if (!existing) {
    request.headers.forEach((value, key) => {
      response.headers.set(`${REQUEST_HEADER_PREFIX}${key}`, value);
    });
  }
  keys.add(RETURN_URL_HEADER);
  response.headers.set(OVERRIDE_HEADERS, [...keys].join(','));
  response.headers.set(`${REQUEST_HEADER_PREFIX}${RETURN_URL_HEADER}`, returnUrl);
}

export function authProxy(
  handler: (
    auth: () => Promise<{ userId: string | null }>,
    request: NextRequest
  ) => Response | Promise<Response>
): (request: NextRequest) => Promise<Response> {
  return async (request) => {
    const auth = async () => {
      const secure = isSecureRequest(request, process.env.NEXT_PUBLIC_APP_URL);
      const session = readSession(cookieGetter(request.headers.get('cookie')), secure);
      return { userId: session?.user.id ?? null };
    };
    const response = await handler(auth, request);
    const returnUrl = sameOriginPath(
      `${request.nextUrl.pathname}${request.nextUrl.search}`,
      ''
    );
    attachReturnUrlHeader(response, request, returnUrl);
    return response;
  };
}
