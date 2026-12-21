import { cleanup, render } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';

const analytics = vi.hoisted(() => ({
  capture: vi.fn(),
  identify: vi.fn(),
}));

vi.mock('@repo/analytics/posthog/client', () => ({
  useAnalytics: () => analytics,
}));

vi.mock('@repo/auth/client', () => ({
  useUser: () => ({
    user: {
      id: 'user_1',
      emailAddresses: [{ emailAddress: 'ada@example.com' }],
      firstName: 'Ada',
      lastName: 'Lovelace',
      createdAt: new Date('2020-01-01T00:00:00.000Z'),
      imageUrl: 'https://img.example/a.png',
      phoneNumbers: [{ phoneNumber: '+15555550100' }],
    },
  }),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/workbooks',
  useSearchParams: () => new URLSearchParams(''),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  analytics.capture.mockClear();
  analytics.identify.mockClear();
});

test('does not capture or identify when the PostHog key is unset', async () => {
  delete process.env.NEXT_PUBLIC_POSTHOG_KEY;
  vi.resetModules();
  const { PostHogIdentifier } = await import('./posthog-identifier');
  render(<PostHogIdentifier />);
  expect(analytics.capture).not.toHaveBeenCalled();
  expect(analytics.identify).not.toHaveBeenCalled();
});
