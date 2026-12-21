import { afterEach, expect, test, vi } from 'vitest';
// Installed on the app. This package does not depend on Testing Library.
import {
  cleanup,
  render,
  screen,
} from '../../apps/app/node_modules/@testing-library/react';

const { init } = vi.hoisted(() => ({ init: vi.fn() }));

vi.mock('@vercel/analytics/react', async () => {
  const { createElement } = await import('react');
  return {
    Analytics: () => createElement('div', null, 'vercel-analytics'),
  };
});

vi.mock('posthog-js', () => ({
  default: { init },
}));

vi.mock('posthog-js/react', () => ({
  PostHogProvider: ({ children }: { children: unknown }) => children,
  usePostHog: () => null,
}));

vi.mock('./google', async () => {
  const { createElement } = await import('react');
  return {
    GoogleAnalytics: ({ gaId }: { gaId: string }) =>
      createElement('div', null, `ga:${gaId}`),
  };
});

function clearAnalyticsEnv() {
  delete process.env.NEXT_PUBLIC_POSTHOG_KEY;
  delete process.env.NEXT_PUBLIC_POSTHOG_HOST;
  delete process.env.NEXT_PUBLIC_GA_MEASUREMENT_ID;
}

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  init.mockClear();
});

test('oss skips Vercel Analytics and does not init PostHog without a key', async () => {
  clearAnalyticsEnv();
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  vi.resetModules();
  const { AnalyticsProvider } = await import('./index');
  render(
    <AnalyticsProvider>
      <p>child</p>
    </AnalyticsProvider>
  );
  expect(screen.queryByText('vercel-analytics')).toBeNull();
  expect(init).not.toHaveBeenCalled();
});

test('hosted renders Vercel Analytics', async () => {
  clearAnalyticsEnv();
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  vi.resetModules();
  const { AnalyticsProvider } = await import('./index');
  render(
    <AnalyticsProvider>
      <p>child</p>
    </AnalyticsProvider>
  );
  expect(screen.getByText('vercel-analytics')).toBeTruthy();
});

test('oss does not render Google Analytics even when the measurement id is set', async () => {
  clearAnalyticsEnv();
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  vi.stubEnv('NEXT_PUBLIC_GA_MEASUREMENT_ID', 'G-TEST123');
  vi.resetModules();
  const { AnalyticsProvider } = await import('./index');
  render(
    <AnalyticsProvider>
      <p>child</p>
    </AnalyticsProvider>
  );
  expect(screen.queryByText('ga:G-TEST123')).toBeNull();
});

test('hosted renders Google Analytics when the measurement id is set', async () => {
  clearAnalyticsEnv();
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  vi.stubEnv('NEXT_PUBLIC_GA_MEASUREMENT_ID', 'G-TEST123');
  vi.resetModules();
  const { AnalyticsProvider } = await import('./index');
  render(
    <AnalyticsProvider>
      <p>child</p>
    </AnalyticsProvider>
  );
  expect(screen.getByText('ga:G-TEST123')).toBeTruthy();
});

test('unset edition still renders Google Analytics when the measurement id is set', async () => {
  clearAnalyticsEnv();
  vi.stubEnv('NEXT_PUBLIC_GA_MEASUREMENT_ID', 'G-TEST123');
  vi.resetModules();
  const { AnalyticsProvider } = await import('./index');
  render(
    <AnalyticsProvider>
      <p>child</p>
    </AnalyticsProvider>
  );
  expect(screen.getByText('ga:G-TEST123')).toBeTruthy();
});
