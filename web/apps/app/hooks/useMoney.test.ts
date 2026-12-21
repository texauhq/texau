import ossFixture from '@/lib/__fixtures__/config.oss.json';
import type { Capabilities } from '@/lib/capabilities';
import { LEGACY_PRICING } from '@/lib/money';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import billingReducer from '@/billing/billingSlice';
import { createApiClient } from '@/services/apiClient';
import { baseApi } from '@/store/api/baseApi';
import { clearTokenGetter, setTokenGetter } from '@/store/api/token';
import {
  initializeWorkspace,
  workspaceSlice,
} from '@/store/slices/workspaceSlice';
import { configureStore } from '@reduxjs/toolkit';
import { cleanup, renderHook, waitFor } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { Provider } from 'react-redux';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { useMoney } from './useMoney';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

vi.mock('@/services/apiClient', () => ({
  createApiClient: vi.fn(),
}));

const workspaceRecord = {
  id: 'w1',
  name: 'Workspace',
  orgId: 'org-1',
  memberId: 'm1',
  role: 'OWNER',
};

const creditsBody = {
  totalCredits: 10,
  dbUsedCredits: 1,
  redisUsed: 2,
  redisReserved: 3,
  availableCredits: 0,
  inFlightUsage: 5,
};

function userReducer(
  state = {
    currentUser: null,
    isLoading: false,
    error: null,
    lastFetched: null,
    workspaces: [workspaceRecord],
    organizations: [],
    isAuthenticated: true,
    profileUpdateInProgress: false,
    availableWorkspaces: [],
  }
) {
  return state;
}

function makeStore() {
  const store = configureStore({
    reducer: {
      workspace: workspaceSlice.reducer,
      user: userReducer,
      billing: billingReducer,
      [baseApi.reducerPath]: baseApi.reducer,
    },
    middleware: (getDefaultMiddleware) =>
      getDefaultMiddleware({ serializableCheck: false }).concat(
        baseApi.middleware
      ),
  });
  store.dispatch(initializeWorkspace('w1'));
  return store;
}

function renderMoney(store: ReturnType<typeof makeStore>, capabilities: Capabilities) {
  return renderHook(() => useMoney(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(
        Provider,
        { store, children: undefined },
        createElement(CapabilitiesProvider, {
          initial: capabilities,
          source: 'backend',
          children,
        })
      ),
  });
}

beforeEach(() => {
  clearTokenGetter();
  setTokenGetter(async () => 't');
  vi.mocked(createApiClient).mockReset();
  const client = {
    get: vi.fn(async (url: string) => {
      if (url === '/workspaces/w1/pricing') {
        return { data: LEGACY_PRICING, status: 200 };
      }
      return { data: creditsBody, status: 200 };
    }),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  };
  vi.mocked(createApiClient).mockReturnValue(client as never);
});

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  clearTokenGetter();
});

test('oss provider: money copy drops credits and does not fetch a balance', async () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  const store = makeStore();
  const { result } = renderMoney(store, ossFixture as never);

  await waitFor(() => {
    expect(result.current.moneyLine).toBe('Each provider bills its own key.');
  });
  expect(result.current.left).toBeNull();
  expect(result.current.spendCheck(5)).toEqual({ ok: true });
  expect(result.current.costLines({
    credits: 5,
    lookups: [{ provider: 'Example', credits: 5 }],
    aiUsd: 0.02,
  })).toEqual([
    'Runs on your Example key. Provider charges go to that key.',
    'About $0.02 on your AI key.',
  ]);
  const client = vi.mocked(createApiClient).mock.results[0]?.value as {
    get: { mock: { calls: unknown[][] } };
  };
  const urls = client.get.mock.calls.map((call) => String(call[0]));
  expect(urls.some((url) => url.includes('/billing/'))).toBe(false);
});

