import { afterEach, expect, test, vi } from 'vitest';

const logtail = vi.hoisted(() => ({ source: 'logtail' }));

vi.mock('@logtail/next', () => ({
  log: logtail,
}));

afterEach(() => {
  vi.unstubAllEnvs();
});

test('isSentryEnabled is false with no DSN', async () => {
  delete process.env.NEXT_PUBLIC_SENTRY_DSN;
  delete process.env.NEXT_PUBLIC_SENTRY_ENABLED;
  vi.resetModules();
  const { isSentryEnabled } = await import('./keys');
  expect(isSentryEnabled()).toBe(false);
});

test('isSentryEnabled is false when enabled without a DSN', async () => {
  delete process.env.NEXT_PUBLIC_SENTRY_DSN;
  vi.stubEnv('NEXT_PUBLIC_SENTRY_ENABLED', 'true');
  vi.resetModules();
  const { isSentryEnabled } = await import('./keys');
  expect(isSentryEnabled()).toBe(false);
});

test('oss production without BetterStack tokens uses console', async () => {
  vi.stubEnv('NODE_ENV', 'production');
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  delete process.env.NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN;
  delete process.env.BETTERSTACK_API_KEY;
  vi.resetModules();
  const { log } = await import('./log');
  expect(log).toBe(console);
});

test('oss production with BETTERSTACK_API_KEY uses logtail', async () => {
  vi.stubEnv('NODE_ENV', 'production');
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  delete process.env.NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN;
  vi.stubEnv('BETTERSTACK_API_KEY', 'bs_test');
  vi.resetModules();
  const { log } = await import('./log');
  const mocked = await import('@logtail/next');
  expect(log).toBe(mocked.log);
});
