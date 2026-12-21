import { afterEach, expect, test, vi } from 'vitest';

vi.mock('../env', () => ({
  env: { NEXT_PUBLIC_API_URL: 'http://api.test/api/v1' },
}));

import { createApiClient } from './apiClient';
import { resetLocalSessionExpiry } from './sessionExpiry';

const savedEdition = process.env.NEXT_PUBLIC_TEXAU_EDITION;
const savedApi = process.env.NEXT_PUBLIC_API_URL;

afterEach(() => {
  resetLocalSessionExpiry();
  vi.unstubAllGlobals();
  if (savedEdition === undefined) {
    delete process.env.NEXT_PUBLIC_TEXAU_EDITION;
  } else {
    process.env.NEXT_PUBLIC_TEXAU_EDITION = savedEdition;
  }
  if (savedApi === undefined) {
    delete process.env.NEXT_PUBLIC_API_URL;
  } else {
    process.env.NEXT_PUBLIC_API_URL = savedApi;
  }
});

test('an oss core 401 logs out and goes to sign-in', async () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  process.env.NEXT_PUBLIC_API_URL = 'http://api.test/api/v1';
  const assign = vi.fn();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign },
  });
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const target = String(input);
    if (target === '/api/auth/logout') {
      return new Response('{}', { status: 200 });
    }
    return new Response('{}', { status: 401 });
  });
  vi.stubGlobal('fetch', fetchMock);
  const client = createApiClient('tok', {
    baseUrl: 'http://api.test/api/v1',
  });
  await expect(client.get('/users/me')).rejects.toMatchObject({ status: 401 });
  expect(fetchMock).toHaveBeenCalledWith(
    '/api/auth/logout',
    expect.objectContaining({ method: 'POST', credentials: 'same-origin' })
  );
  expect(assign).toHaveBeenCalledWith('/sign-in');
});

test('a billing 401 does not log the user out', async () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  process.env.NEXT_PUBLIC_API_URL = 'http://api.test/api/v1';
  const assign = vi.fn();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign },
  });
  const fetchMock = vi.fn(async () => new Response('{}', { status: 401 }));
  vi.stubGlobal('fetch', fetchMock);
  const client = createApiClient('tok', {
    baseUrl: 'http://localhost:3001',
  });
  await expect(client.get('/billing/credits')).rejects.toMatchObject({
    status: 401,
  });
  expect(assign).not.toHaveBeenCalled();
  expect(fetchMock).not.toHaveBeenCalledWith(
    '/api/auth/logout',
    expect.anything()
  );
});

test('hosted does not log out on a core 401', async () => {
  delete process.env.NEXT_PUBLIC_TEXAU_EDITION;
  process.env.NEXT_PUBLIC_API_URL = 'http://api.test/api/v1';
  const assign = vi.fn();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign },
  });
  vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 401 })));
  const client = createApiClient('tok', {
    baseUrl: 'http://api.test/api/v1',
  });
  await expect(client.get('/users/me')).rejects.toMatchObject({ status: 401 });
  expect(assign).not.toHaveBeenCalled();
});
