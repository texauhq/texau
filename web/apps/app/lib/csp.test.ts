import { expect, test, vi } from 'vitest';
import { buildCsp } from './csp';

// base64 of "clerk.acme.io$"
const clerkKey = 'pk_live_Y2xlcmsuYWNtZS5pbyQ';

function directive(csp: string, name: string): string {
  const found = csp.split('; ').find((entry) => entry.startsWith(`${name} `));
  return found ?? '';
}

test('hosted CSP takes API, billing and rich API origins from the env', () => {
  const csp = buildCsp({
    edition: 'hosted',
    apiUrl: 'https://api.acme.io/api/v1',
    billingApiUrl: 'https://billing.acme.io/v1',
    richApiUrl: 'https://rich.acme.io',
  });
  const connect = directive(csp, 'connect-src');
  expect(connect).toContain(' https://api.acme.io');
  expect(connect).toContain(' https://billing.acme.io');
  expect(connect).toContain(' https://rich.acme.io');
  expect(connect).toContain('*.clerk.com');
  expect(connect).toContain('localhost:*');
});

test('hosted CSP names no TexAu host', () => {
  const csp = buildCsp({
    edition: 'hosted',
    apiUrl: 'https://api.acme.io/api/v1',
  });
  expect(csp).not.toMatch(/texau/i);
});

test('hosted CSP adds the Clerk FAPI host from the publishable key', () => {
  const csp = buildCsp({ edition: 'hosted', clerkPublishableKey: clerkKey });
  for (const name of ['script-src', 'connect-src', 'frame-src', 'form-action']) {
    expect(directive(csp, name)).toContain(' clerk.acme.io');
  }
  expect(directive(csp, 'img-src')).not.toContain('clerk.acme.io');
});

test('hosted CSP ignores a malformed publishable key and an invalid API URL', () => {
  const csp = buildCsp({
    edition: 'hosted',
    apiUrl: 'not a url',
    clerkPublishableKey: 'pk_test_!!!',
  });
  expect(csp).not.toMatch(/not a url|!!!/);
  expect(csp).toContain("default-src 'self'");
});

test('hosted CSP ignores extra asset origins', () => {
  const csp = buildCsp({
    edition: 'hosted',
    assetsUrl: 'https://cdn.acme.io/assets',
    legacyAssetsUrl: 'https://legacy.acme.io/v2',
    storageUrl: 'https://files.example.com/bucket',
  });
  expect(csp).not.toMatch(/cdn\.acme\.io|legacy\.acme\.io|files\.example\.com/);
});

test('oss CSP allows the API origin and no TexAu or Clerk hosts', () => {
  const csp = buildCsp({
    edition: 'oss',
    apiUrl: 'http://192.168.1.10:8080/api/v1',
  });
  expect(csp).toContain("connect-src 'self' http://192.168.1.10:8080");
  expect(csp).not.toMatch(
    /clerk|chatwoot|texau|googletagmanager|vercel|cloudflare|google-analytics/
  );
  expect(csp).toMatch(/form-action 'self' http:\/\/192\.168\.1\.10:8080$/);
});

test('oss CSP tolerates a missing API URL', () => {
  expect(() => buildCsp({ edition: 'oss' })).not.toThrow();
});

test('oss CSP adds a configured legacy asset host and omits an unset one', () => {
  const set = buildCsp({
    edition: 'oss',
    legacyAssetsUrl: 'https://legacy.acme.io/v2',
  });
  expect(set).toMatch(/img-src [^;]* https:\/\/legacy\.acme\.io/);
  expect(set).toMatch(/connect-src [^;]* https:\/\/legacy\.acme\.io/);
  const unset = buildCsp({ edition: 'oss' });
  expect(unset).not.toMatch(/legacy\.acme\.io/);
});

test('oss CSP adds assets and storage origins to img-src and connect-src', () => {
  const csp = buildCsp({
    edition: 'oss',
    apiUrl: 'http://192.168.1.10:8080/api/v1',
    assetsUrl: 'http://192.168.1.10:9000/assets',
    storageUrl: 'https://files.example.com/bucket',
  });
  expect(csp).toMatch(/img-src [^;]* http:\/\/192\.168\.1\.10:9000/);
  expect(csp).toMatch(/img-src [^;]* https:\/\/files\.example\.com/);
  expect(csp).toMatch(/connect-src [^;]* http:\/\/192\.168\.1\.10:9000/);
  expect(csp).toMatch(/connect-src [^;]* https:\/\/files\.example\.com/);
  expect(csp).not.toMatch(/clerk|texau|vercel/);
});

test('oss CSP omits an invalid API or assets URL', () => {
  const csp = buildCsp({
    edition: 'oss',
    apiUrl: 'not a url',
    assetsUrl: 'also not a url',
  });
  expect(csp).not.toMatch(/not a url/);
  expect(csp).toMatch(/connect-src 'self'/);
  expect(csp).not.toMatch(/posthog|amazonaws|localhost:\*/);
});

test('oss CSP drops amazonaws and localhost, and adds optional hosts only when set', () => {
  const plain = buildCsp({ edition: 'oss' });
  expect(plain).not.toMatch(/amazonaws|localhost:\*|posthog|sentry\.io|growthbook/);
  const set = buildCsp({
    edition: 'oss',
    posthog: true,
    sentry: true,
    growthbook: true,
  });
  expect(set).toMatch(/connect-src [^;]* \*\.posthog\.com/);
  expect(set).toMatch(/connect-src [^;]* \*\.sentry\.io/);
  expect(set).toMatch(/connect-src [^;]* cdn\.growthbook\.io/);
  expect(set).not.toMatch(/amazonaws|localhost:\*/);
});

test('both hosted and oss CSP disallow framing via frame-ancestors', () => {
  const hosted = buildCsp({ edition: 'hosted' });
  const oss = buildCsp({ edition: 'oss' });
  expect(directive(hosted, 'frame-ancestors')).toBe("frame-ancestors 'none'");
  expect(directive(oss, 'frame-ancestors')).toBe("frame-ancestors 'none'");
});

test('hosted CSP omits localhost:* from connect-src in production', () => {
  vi.stubEnv('NODE_ENV', 'production');
  try {
    const csp = buildCsp({
      edition: 'hosted',
      apiUrl: 'https://api.acme.io/api/v1',
    });
    const connect = directive(csp, 'connect-src');
    expect(connect).toContain(' https://api.acme.io');
    expect(connect).not.toContain('localhost:*');
  } finally {
    vi.unstubAllEnvs();
  }
});

test('both editions let the OAuth start form post to the API origin', () => {
  for (const edition of ['hosted', 'oss'] as const) {
    const csp = buildCsp({ edition, apiUrl: 'https://api.acme.io/api/v1' });
    expect(directive(csp, 'form-action')).toContain(' https://api.acme.io');
  }
});
