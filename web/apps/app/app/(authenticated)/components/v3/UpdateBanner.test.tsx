import { resetUpdateStatusCache } from '@/hooks/useUpdateStatus';
import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { type UpdateStatus } from '@/lib/updates';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { UpdateBanner } from './UpdateBanner';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const DISMISSED_KEY = 'texau:update-dismissed';
const RELEASE_URL = 'https://github.com/example/self-host/releases/tag/v0.2.3';

const userState = vi.hoisted(() => ({
  user: { isPlatformAdmin: true } as { isPlatformAdmin?: boolean } | null,
}));
const getUpdateStatus = vi.hoisted(() => vi.fn());

vi.mock('react-redux', () => ({
  useSelector: () => userState.user,
}));
vi.mock('@/store/selectors', () => ({ selectCurrentUser: () => null }));
vi.mock('@/services/adminApi', () => ({
  useAdminApi: () => ({ getUpdateStatus, isAuthReady: true }),
}));

function status(overrides: Partial<UpdateStatus> = {}): UpdateStatus {
  return {
    current: '0.2.0',
    latest: '0.2.3',
    updateAvailable: true,
    security: false,
    releaseUrl: RELEASE_URL,
    checkedAt: '2026-12-01T00:00:00Z',
    enabled: true,
    ...overrides,
  };
}

function withCapabilities(fixture: object, node: ReactNode) {
  return (
    <CapabilitiesProvider initial={fixture as never} source="backend">
      {node}
    </CapabilitiesProvider>
  );
}

async function renderBanner(fixture: object = ossFixture) {
  const view = render(withCapabilities(fixture, <UpdateBanner />));
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
  return view;
}

// Node's own experimental localStorage shadows jsdom's; use a plain map.
function installStorage() {
  const map = new Map<string, string>();
  const storage = {
    getItem: (key: string) => map.get(key) ?? null,
    setItem: (key: string, value: string) => void map.set(key, value),
    removeItem: (key: string) => void map.delete(key),
    clear: () => map.clear(),
  };
  for (const target of [globalThis, window]) {
    Object.defineProperty(target, 'localStorage', {
      configurable: true,
      value: storage,
    });
  }
}

beforeEach(() => {
  installStorage();
  userState.user = { isPlatformAdmin: true };
  getUpdateStatus.mockReset();
  resetUpdateStatusCache();
});

afterEach(cleanup);

test('shows nothing for a non-admin', async () => {
  userState.user = { isPlatformAdmin: false };
  getUpdateStatus.mockResolvedValue(status());
  await renderBanner();
  expect(getUpdateStatus).not.toHaveBeenCalled();
  expect(screen.queryByRole('status')).toBeNull();
});

test('shows nothing while the user is not loaded', async () => {
  userState.user = null;
  getUpdateStatus.mockResolvedValue(status());
  await renderBanner();
  expect(getUpdateStatus).not.toHaveBeenCalled();
  expect(screen.queryByRole('status')).toBeNull();
});

test('shows nothing in the hosted edition', async () => {
  getUpdateStatus.mockResolvedValue(status());
  await renderBanner(hostedFixture);
  expect(getUpdateStatus).not.toHaveBeenCalled();
  expect(screen.queryByRole('status')).toBeNull();
});

test('shows nothing when updateAvailable is false', async () => {
  getUpdateStatus.mockResolvedValue(status({ updateAvailable: false }));
  await renderBanner();
  expect(getUpdateStatus).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole('status')).toBeNull();
});

test('shows nothing when the request fails', async () => {
  getUpdateStatus.mockRejectedValue(new Error('403'));
  await renderBanner();
  expect(getUpdateStatus).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole('status')).toBeNull();
});

test('shows the update message with both links', async () => {
  getUpdateStatus.mockResolvedValue(status());
  await renderBanner();
  expect(
    screen.getByText('TexAu 0.2.3 is available. You are on 0.2.0.')
  ).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Release notes' }).getAttribute('href')).toBe(
    RELEASE_URL
  );
  expect(screen.getByRole('link', { name: 'How to upgrade' }).getAttribute('href')).toBe(
    'https://github.com/example/self-host/blob/v0.2.3/docs/public/self-hosting.md#upgrading'
  );
  expect(screen.getByRole('button', { name: 'Dismiss' })).toBeTruthy();
});

test('drops the release notes link for a non-GitHub url', async () => {
  getUpdateStatus.mockResolvedValue(
    status({ releaseUrl: 'https://evil.example/releases/v0.2.3' })
  );
  await renderBanner();
  expect(screen.queryByRole('link', { name: 'Release notes' })).toBeNull();
  expect(screen.getByText(/docs\/public\/self-hosting.md/)).toBeTruthy();
});

test.each([
  'https://github.com.evil.example/x',
  'https://github.com@evil.example/x',
  'http://github.com/x',
  'javascript:alert(1)',
  'https://github.com/example/project/issues',
  'https://github.com/example/project/releases/tag/../malicious',
])('no release notes link for %s', async (releaseUrl) => {
  getUpdateStatus.mockResolvedValue(status({ releaseUrl }));
  await renderBanner();
  expect(getUpdateStatus).toHaveBeenCalledTimes(1);
  expect(screen.getByRole('status')).toBeTruthy();
  expect(screen.queryByRole('link', { name: 'Release notes' })).toBeNull();
});

test('release notes link for the real repository url', async () => {
  getUpdateStatus.mockResolvedValue(status());
  await renderBanner();
  expect(
    screen.getByRole('link', { name: 'Release notes' }).getAttribute('href')
  ).toBe(RELEASE_URL);
});

test('shows the security variant without a dismiss button', async () => {
  getUpdateStatus.mockResolvedValue(status({ security: true }));
  await renderBanner();
  expect(
    screen.getByText(
      'Security update: TexAu 0.2.3 is available. You are on 0.2.0.'
    )
  ).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Dismiss' })).toBeNull();
});

test('a dismissed security update still shows', async () => {
  window.localStorage.setItem(DISMISSED_KEY, '0.2.3');
  getUpdateStatus.mockResolvedValue(status({ security: true }));
  await renderBanner();
  expect(screen.getByRole('status')).toBeTruthy();
});

test('hides after Dismiss and stays hidden for that version after remount', async () => {
  getUpdateStatus.mockResolvedValue(status());
  const first = await renderBanner();
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }));
  expect(screen.queryByRole('status')).toBeNull();
  expect(window.localStorage.getItem(DISMISSED_KEY)).toBe('0.2.3');
  first.unmount();

  resetUpdateStatusCache();
  await renderBanner();
  await waitFor(() => expect(getUpdateStatus).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole('status')).toBeNull();
});

test('shows again when a newer version than the dismissed one appears', async () => {
  window.localStorage.setItem(DISMISSED_KEY, '0.2.3');
  getUpdateStatus.mockResolvedValue(status({ latest: '0.2.4' }));
  await renderBanner();
  expect(
    screen.getByText('TexAu 0.2.4 is available. You are on 0.2.0.')
  ).toBeTruthy();
});

test('tag-style versions render without the v prefix', async () => {
  getUpdateStatus.mockResolvedValue(
    status({ current: 'v0.2.0', latest: 'v0.2.3' })
  );
  await renderBanner();
  expect(
    screen.getByText('TexAu 0.2.3 is available. You are on 0.2.0.')
  ).toBeTruthy();
});
