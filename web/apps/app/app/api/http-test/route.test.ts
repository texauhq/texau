// @vitest-environment node
import { afterEach, expect, test, vi } from 'vitest';
import { POST } from './route';

vi.mock('@repo/auth/server', () => ({
  auth: async () => ({ userId: 'u1', getToken: async () => 'test-session' }),
}));
vi.mock('@repo/observability/log', () => ({ log: { error: vi.fn() } }));
vi.mock('@/lib/edition', () => ({ authProvider: () => 'local' }));

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

test.each([
  [false, true, 403],
  [false, false, 400],
  [true, true, 400],
] as const)('HTTP-test authorization uses verification %s with email enabled %s', async (emailVerified, emailEnabled, status) => {
  vi.stubEnv('TEXAU_API_INTERNAL_URL', 'http://backend.test/api/v1');
  vi.stubEnv('TEXAU_HTTP_TEST', '1');
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    if (url.endsWith('/config')) {
      return Response.json({ emailEnabled });
    }
    return Response.json({ message: 'ok', data: { id: 'u1', emailVerified } });
  }));
  const res = await POST(new Request('http://app.test/api/http-test', {
    method: 'POST',
    body: '{}',
  }));
  expect(res.status).toBe(status);
});
