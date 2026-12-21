import { useCredits } from '@/hooks/useCredits';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { V3Provider } from '@/providers/V3Provider';
import {
  cleanup,
  render,
  renderHook,
  screen,
} from '@testing-library/react';
import type {
  ReactNode,
} from 'react';
import { afterEach, expect, test, vi } from 'vitest';

import SettingsLayout from './layout';

const replace = vi.hoisted(() => vi.fn());

vi.mock('next/navigation', () => ({
  usePathname: () => '/settings/integrations',
  useRouter: () => ({ push: vi.fn(), replace }),
  useSearchParams: () => new URLSearchParams(),
}));

vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => (
    <a href={href}>{children}</a>
  ),
}));

vi.mock('react-redux', () => ({
  useSelector: () => ({ id: 'ws1', role: 'OWNER' }),
  useDispatch: () => vi.fn(),
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: {
      id: 'w1',
      name: 'Acme',
      orgId: 'o',
      memberId: 'm',
      role: 'OWNER',
    },
    isInitialized: true,
    workspaces: [],
    isSwitching: false,
    error: null,
    switchWorkspace: vi.fn(),
    clearError: () => undefined,
    clearWorkspace: () => undefined,
  }),
}));

vi.mock('@/hooks/useApiClient', () => ({
  useApiClient: () => ({
    apiClient: {
      get: (url: string) => fetch(url),
    },
    isAuthReady: true,
  }),
}));

vi.mock('@/env', () => ({
  env: {
    NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1',
    NEXT_PUBLIC_BILLING_API_URL: 'http://localhost:8080',
  },
}));

function withCapabilities(fixture: object, node: ReactNode) {
  return (
    <CapabilitiesProvider initial={fixture as never} source="backend">
      <V3Provider initial>{node}</V3Provider>
    </CapabilitiesProvider>
  );
}

function tabNames() {
  return screen.getAllByRole('link').map((link) => link.textContent);
}

afterEach(() => {
  cleanup();
  replace.mockClear();
  vi.unstubAllGlobals();
});


test('oss settings nav hides Usage and Billing', () => {
  render(
    withCapabilities(
      ossFixture,
      <SettingsLayout>
        <p>child</p>
      </SettingsLayout>
    )
  );
  expect(tabNames()).toEqual(['Integrations and keys', 'Members', 'Profile', 'Prompts']);
  expect(screen.queryByRole('link', { name: 'Billing' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Usage' })).toBeNull();
});


test('useCredits with billing off does not fetch and is not loading', () => {
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  const { result } = renderHook(() => useCredits(), {
    wrapper: ({ children }) => withCapabilities(ossFixture, children),
  });
  expect(fetchMock).not.toHaveBeenCalled();
  expect(result.current.isLoading).toBe(false);
  expect(result.current.credits).toBeNull();
});
