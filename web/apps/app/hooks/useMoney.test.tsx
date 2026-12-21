import { configureStore } from '@reduxjs/toolkit';
import {
  cleanup,
  renderHook,
  waitFor,
} from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { Provider } from 'react-redux';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { LEGACY_PRICING } from '@/lib/money';
import billingReducer from '@/billing/billingSlice';
import { createApiClient } from '@/services/apiClient';
import { baseApi } from '@/store/api/baseApi';
import { clearTokenGetter, setTokenGetter } from '@/store/api/token';
import {
  initializeWorkspace,
  workspaceSlice,
} from '@/store/slices/workspaceSlice';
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
  role: 'owner',
};

const creditsBody = {
  totalCredits: 10,
  dbUsedCredits: 1,
  redisUsed: 2,
  redisReserved: 3,
  availableCredits: 4,
  inFlightUsage: 5,
};

type QueryEntry = {
  endpointName?: string;
  status?: string;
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

function pricingEntry(store: ReturnType<typeof makeStore>) {
  const queries = store.getState().texauApi.queries as Record<
    string,
    QueryEntry
  >;
  return Object.values(queries).find(
    (query) => query?.endpointName === 'getPricing'
  );
}

function mockClient() {
  const client = {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
    delete: vi.fn(),
  };
  vi.mocked(createApiClient).mockReturnValue(client);
  return client;
}

function renderMoney(store: ReturnType<typeof makeStore>) {
  return renderHook(() => useMoney(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(Provider, { store, children }),
  });
}

beforeEach(() => {
  clearTokenGetter();
  setTokenGetter(async () => 't');
  vi.mocked(createApiClient).mockReset();
});

afterEach(() => {
  cleanup();
  clearTokenGetter();
});

test('during the load, pricing deep-equals legacy pricing', async () => {
  const client = mockClient();
  client.get.mockImplementation(
    () =>
      new Promise(() => {
        /* stay pending */
      })
  );
  const store = makeStore();
  const { result } = renderMoney(store);

  await waitFor(() => {
    expect(pricingEntry(store)?.status).toBe('pending');
  });
  expect(client.get).toHaveBeenCalledWith('/workspaces/w1/pricing');
  expect(result.current.pricing).toEqual(LEGACY_PRICING);
});

test('after a status 500, pricing deep-equals legacy pricing', async () => {
  const client = mockClient();
  client.get.mockImplementation(async (url: string) => {
    if (url === '/workspaces/w1/pricing') {
      throw { status: 500, message: 'boom' };
    }
    return { data: creditsBody, status: 200 };
  });
  const store = makeStore();
  const { result } = renderMoney(store);

  await waitFor(() => {
    expect(pricingEntry(store)?.status).toBe('rejected');
  });
  expect(result.current.pricing).toEqual(LEGACY_PRICING);
});


test('billing off skips the credits query', async () => {
  const client = mockClient();
  client.get.mockResolvedValue({ data: LEGACY_PRICING, status: 200 });
  const store = makeStore();
  renderHook(() => useMoney(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(
        Provider,
        { store },
        createElement(CapabilitiesProvider, {
          initial: ossFixture,
          source: 'backend',
          children,
        })
      ),
  });
  await waitFor(() => {
    expect(client.get).toHaveBeenCalledWith('/workspaces/w1/pricing');
  });
  const urls = client.get.mock.calls.map((call) => String(call[0]));
  expect(urls.some((url) => url.includes('/billing/'))).toBe(false);
});

