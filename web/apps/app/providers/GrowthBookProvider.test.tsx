import { configureStore } from '@reduxjs/toolkit';
import { cleanup, render, screen } from '@testing-library/react';
import { Provider } from 'react-redux';
import { afterEach, expect, test, vi } from 'vitest';

vi.mock('@repo/auth/client', () => ({
  useUser: () => ({ user: null }),
}));

vi.mock('@/store/selectors', () => ({
  selectCurrentUser: () => null,
  selectActiveWorkspaceId: () => null,
  selectActiveWorkspaceOrganizationId: () => null,
}));

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

test('does not fetch when GrowthBook env is unset', async () => {
  delete process.env.NEXT_PUBLIC_GROWTHBOOK_API_HOST;
  delete process.env.NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY;
  // Node 26 warns if GrowthBook's module init reads the experimental global.
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: () => null,
      setItem: () => undefined,
      removeItem: () => undefined,
      clear: () => undefined,
      key: () => null,
      length: 0,
    },
  });
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  vi.spyOn(console, 'warn').mockImplementation(() => {});
  vi.resetModules();
  const { GrowthBookProvider } = await import('./GrowthBookProvider');
  const store = configureStore({
    reducer: { unused: (state: Record<string, never> = {}) => state },
  });
  render(
    <Provider store={store}>
      <GrowthBookProvider>
        <p>child</p>
      </GrowthBookProvider>
    </Provider>
  );
  expect(screen.getByText('child')).toBeTruthy();
  expect(fetchMock).not.toHaveBeenCalled();
});
