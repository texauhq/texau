import { afterEach, expect, test, vi } from 'vitest';
// Installed on the app. This package does not depend on Testing Library.
import {
  cleanup,
  render,
  screen,
} from '../../../apps/app/node_modules/@testing-library/react';

const knock = vi.hoisted(() => ({
  KnockProvider: vi.fn(() => null),
  KnockFeedProvider: vi.fn(() => null),
}));

vi.mock('@knocklabs/react', () => knock);

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  knock.KnockProvider.mockClear();
});

test('renders children and does not mount Knock without keys', async () => {
  delete process.env.NEXT_PUBLIC_KNOCK_API_KEY;
  delete process.env.NEXT_PUBLIC_KNOCK_FEED_CHANNEL_ID;
  vi.resetModules();
  const { NotificationsProvider } = await import('./provider');
  render(
    <NotificationsProvider userId="user_1">
      <p>child</p>
    </NotificationsProvider>
  );
  expect(screen.getByText('child')).toBeTruthy();
  expect(knock.KnockProvider).not.toHaveBeenCalled();
});
