import { configureStore } from '@reduxjs/toolkit';
import type { BaseQueryApi } from '@reduxjs/toolkit/query';
import { act, cleanup, render } from '@testing-library/react';
import { createElement } from 'react';
import { Provider } from 'react-redux';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { createApiClient } from '@/services/apiClient';
import type { CurrentCreditsResponse } from '@/billing/billingTypes';
import { TokenBridge } from '@/providers/TokenBridge';
import { setActiveWorkspace, workspaceSlice } from '@/store/slices/workspaceSlice';
import { apiClientBaseQuery, baseApi } from './baseApi';
import { creditsApi, useGetCreditsQuery } from './creditsApi';
import { clearTokenGetter, setTokenGetter } from './token';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

vi.mock('@/services/apiClient', () => ({
  createApiClient: vi.fn(),
}));

vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    getToken: async () => 't',
  }),
}));

const credits: CurrentCreditsResponse = {
  totalCredits: 10,
  dbUsedCredits: 1,
  redisUsed: 2,
  redisReserved: 3,
  availableCredits: 4,
  inFlightUsage: 5,
};

function workspaceState(activeWorkspaceId: string | null, orgId = 'org-1') {
  return {
    workspace: {
      activeWorkspaceId,
      isInitialized: true,
      isSwitching: false,
      error: null,
    },
    user: {
      currentUser: null,
      isLoading: false,
      error: null,
      lastFetched: null,
      workspaces: activeWorkspaceId
        ? [
            {
              id: activeWorkspaceId,
              name: 'Workspace',
              orgId,
              memberId: 'm1',
              role: 'owner',
            },
          ]
        : [],
      organizations: [],
      isAuthenticated: false,
      profileUpdateInProgress: false,
      availableWorkspaces: [],
    },
  };
}

function queryApi(state: ReturnType<typeof workspaceState>): BaseQueryApi {
  return {
    signal: new AbortController().signal,
    abort: () => undefined,
    dispatch: vi.fn(),
    getState: () => state,
    extra: undefined,
    endpoint: 'test',
    type: 'query',
  };
}

function mockClient() {
  const client = {
    get: vi.fn().mockResolvedValue({ data: { a: 1 }, status: 200 }),
    post: vi.fn().mockResolvedValue({ data: { a: 1 }, status: 200 }),
    put: vi.fn().mockResolvedValue({ data: { a: 1 }, status: 200 }),
    patch: vi.fn().mockResolvedValue({ data: { a: 1 }, status: 200 }),
    delete: vi.fn().mockResolvedValue({ data: { a: 1 }, status: 200 }),
  };
  vi.mocked(createApiClient).mockReturnValue(client);
  return client;
}

function userStub(state: { workspaces: [] } | undefined = { workspaces: [] }) {
  return state;
}

function makeStore(activeWorkspaceId: string | null) {
  const store = configureStore({
    reducer: {
      workspace: workspaceSlice.reducer,
      user: userStub,
      [baseApi.reducerPath]: baseApi.reducer,
    },
    middleware: (getDefaultMiddleware) =>
      getDefaultMiddleware({ serializableCheck: false }).concat(baseApi.middleware),
  });
  store.dispatch(setActiveWorkspace(activeWorkspaceId));
  return store;
}

function errorStatus(result: Awaited<ReturnType<typeof apiClientBaseQuery>>) {
  if (!result.error) {
    throw new Error('expected an error result');
  }
  return result.error;
}

beforeEach(() => {
  clearTokenGetter();
  vi.mocked(createApiClient).mockReset();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  clearTokenGetter();
});

it('returns data on success', async () => {
  setTokenGetter(async () => 't');
  mockClient();
  const res = await apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  expect(res).toEqual({ data: { a: 1 } });
});

it('maps a thrown error to ApiError', async () => {
  setTokenGetter(async () => 't');
  const client = mockClient();
  client.get.mockRejectedValue({ status: 403, message: 'no', code: 'role_forbidden' });
  const res = await apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  expect(res).toEqual({
    error: { status: 403, message: 'no', code: 'role_forbidden' },
  });
});

it('omits code when the thrown error has none', async () => {
  setTokenGetter(async () => 't');
  const client = mockClient();
  client.get.mockRejectedValue({ status: 500, message: 'boom' });
  const res = await apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  expect(res).toEqual({ error: { status: 500, message: 'boom' } });
});

it('returns status 401 without a token', async () => {
  setTokenGetter(async () => null);
  mockClient();
  const res = await apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  if (!res.error) {
    throw new Error('expected an error result');
  }
  expect(res.error.status).toBe(401);
  expect(res).toEqual({
    error: { status: 401, message: 'No authentication token available' },
  });
  expect(createApiClient).not.toHaveBeenCalled();

  setTokenGetter(async () => '');
  const empty = await apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  expect(empty).toEqual({
    error: { status: 401, message: 'No authentication token available' },
  });
  expect(createApiClient).not.toHaveBeenCalled();
});

it('sends the active workspace id', async () => {
  setTokenGetter(async () => 't');
  mockClient();
  await apiClientBaseQuery({ url: '/anything' }, queryApi(workspaceState('w1', 'org-1')), {});
  expect(createApiClient).toHaveBeenCalledWith(
    't',
    expect.objectContaining({ workspaceId: 'w1' })
  );
  expect(createApiClient).toHaveBeenCalledWith(
    't',
    expect.objectContaining({
      workspaceId: 'w1',
      organisationId: 'org-1',
      baseUrl: process.env.NEXT_PUBLIC_API_URL,
    })
  );
});

it('passes the raw body to post, put, and patch', async () => {
  setTokenGetter(async () => 't');
  const client = mockClient();
  const body = { n: 1 };
  const api = queryApi(workspaceState('w1'));
  await apiClientBaseQuery({ url: '/p', method: 'POST', body }, api, {});
  await apiClientBaseQuery({ url: '/u', method: 'PUT', body }, api, {});
  await apiClientBaseQuery({ url: '/a', method: 'PATCH', body }, api, {});
  expect(client.post).toHaveBeenCalledWith('/p', body);
  expect(client.put).toHaveBeenCalledWith('/u', body);
  expect(client.patch).toHaveBeenCalledWith('/a', body);
});

it('does not fetch billing in oss when the billing URL is unset', async () => {
  setTokenGetter(async () => 't');
  mockClient();
  const previousEdition = process.env.NEXT_PUBLIC_TEXAU_EDITION;
  const previousBilling = process.env.NEXT_PUBLIC_BILLING_API_URL;
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  delete process.env.NEXT_PUBLIC_BILLING_API_URL;
  try {
    const res = await apiClientBaseQuery(
      { url: '/billing/credits/current/w1', service: 'billing' },
      queryApi(workspaceState('w1')),
      {}
    );
    expect(res).toEqual({
      error: { status: 0, message: 'Billing is not configured' },
    });
    expect(createApiClient).not.toHaveBeenCalled();
  } finally {
    if (previousEdition === undefined) {
      delete process.env.NEXT_PUBLIC_TEXAU_EDITION;
    } else {
      process.env.NEXT_PUBLIC_TEXAU_EDITION = previousEdition;
    }
    if (previousBilling === undefined) {
      delete process.env.NEXT_PUBLIC_BILLING_API_URL;
    } else {
      process.env.NEXT_PUBLIC_BILLING_API_URL = previousBilling;
    }
  }
});

it('uses the billing base url or the local fallback', async () => {
  setTokenGetter(async () => 't');
  mockClient();
  const previous = process.env.NEXT_PUBLIC_BILLING_API_URL;
  const api = queryApi(workspaceState('w1'));
  try {
    delete process.env.NEXT_PUBLIC_BILLING_API_URL;
    await apiClientBaseQuery({ url: '/billing/x', service: 'billing' }, api, {});
    expect(createApiClient).toHaveBeenCalledWith(
      't',
      expect.objectContaining({ baseUrl: 'http://localhost:3001' })
    );

    process.env.NEXT_PUBLIC_BILLING_API_URL = '';
    await apiClientBaseQuery({ url: '/billing/x', service: 'billing' }, api, {});
    expect(createApiClient).toHaveBeenLastCalledWith(
      't',
      expect.objectContaining({ baseUrl: 'http://localhost:3001' })
    );

    process.env.NEXT_PUBLIC_BILLING_API_URL = 'http://billing.example';
    await apiClientBaseQuery({ url: '/billing/x', service: 'billing' }, api, {});
    expect(createApiClient).toHaveBeenLastCalledWith(
      't',
      expect.objectContaining({ baseUrl: 'http://billing.example' })
    );
  } finally {
    if (previous === undefined) {
      delete process.env.NEXT_PUBLIC_BILLING_API_URL;
    } else {
      process.env.NEXT_PUBLIC_BILLING_API_URL = previous;
    }
  }
});

it('loads current credits from the billing service', async () => {
  setTokenGetter(async () => 't');
  const client = mockClient();
  client.get.mockResolvedValue({ data: credits, status: 200 });
  const previous = process.env.NEXT_PUBLIC_BILLING_API_URL;
  delete process.env.NEXT_PUBLIC_BILLING_API_URL;
  const store = makeStore('w1');
  try {
    const subscription = store.dispatch(creditsApi.endpoints.getCredits.initiate('w1'));
    const result = await subscription;
    subscription.unsubscribe();
    expect(result.data).toEqual(credits);
    expect(client.get).toHaveBeenCalledWith('/billing/credits/current/w1');
    expect(createApiClient).toHaveBeenCalledWith(
      't',
      expect.objectContaining({ baseUrl: 'http://localhost:3001' })
    );
    expect(typeof useGetCreditsQuery).toBe('function');
  } finally {
    if (previous === undefined) {
      delete process.env.NEXT_PUBLIC_BILLING_API_URL;
    } else {
      process.env.NEXT_PUBLIC_BILLING_API_URL = previous;
    }
  }
});

it('waits for the token getter', async () => {
  const client = mockClient();
  const pending = apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  expect(createApiClient).not.toHaveBeenCalled();
  setTokenGetter(async () => 't');
  const res = await pending;
  expect(res).toEqual({ data: { a: 1 } });
  expect(client.get).toHaveBeenCalledWith('/anything');
});

it('returns 401 when the token getter does not arrive within 5s', async () => {
  vi.useFakeTimers();
  mockClient();
  const pending = apiClientBaseQuery(
    { url: '/anything' },
    queryApi(workspaceState('w1')),
    {}
  );
  await vi.advanceTimersByTimeAsync(4999);
  expect(createApiClient).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(1);
  const res = await pending;
  expect(errorStatus(res).status).toBe(401);
  expect(res).toEqual({
    error: { status: 401, message: 'No authentication token available' },
  });
  expect(createApiClient).not.toHaveBeenCalled();
});

it('resets the cache on a workspace switch', async () => {
  const store = makeStore('w1');
  store.dispatch(creditsApi.util.upsertQueryData('getCredits', 'w1', credits));
  expect(store.getState().texauApi.queries).not.toEqual({});

  render(createElement(Provider, { store, children: createElement(TokenBridge) }));
  expect(store.getState().texauApi.queries).not.toEqual({});

  await act(async () => {
    store.dispatch(setActiveWorkspace('w2'));
  });
  expect(store.getState().texauApi.queries).toEqual({});
});

it('resets the cache when the workspace id becomes null', async () => {
  const store = makeStore('w1');
  store.dispatch(creditsApi.util.upsertQueryData('getCredits', 'w1', credits));
  render(createElement(Provider, { store, children: createElement(TokenBridge) }));
  expect(store.getState().texauApi.queries).not.toEqual({});

  await act(async () => {
    store.dispatch(setActiveWorkspace(null));
  });
  expect(store.getState().texauApi.queries).toEqual({});
});


it('forwards Idempotency-Key header to client.post', async () => {
  setTokenGetter(async () => 't');
  const client = mockClient();
  client.post.mockResolvedValue({ data: [{ jobId: 'job_1' }], status: 201 });

  const res = await apiClientBaseQuery(
    {
      url: '/tables/tb_1/run',
      method: 'POST',
      body: { targetType: 'table' },
      headers: { 'Idempotency-Key': 'idem-abc-123' },
    },
    queryApi(workspaceState('w1')),
    {}
  );

  expect(res).toEqual({ data: [{ jobId: 'job_1' }] });
  expect(client.post).toHaveBeenCalledWith(
    '/tables/tb_1/run',
    { targetType: 'table' },
    { headers: { 'Idempotency-Key': 'idem-abc-123' } }
  );
});

it('omits options argument when headers are not provided on POST', async () => {
  setTokenGetter(async () => 't');
  const client = mockClient();
  client.post.mockResolvedValue({ data: { ok: true }, status: 200 });

  await apiClientBaseQuery(
    {
      url: '/tables/tb_1/run',
      method: 'POST',
      body: { targetType: 'table' },
    },
    queryApi(workspaceState('w1')),
    {}
  );

  expect(client.post).toHaveBeenCalledWith('/tables/tb_1/run', {
    targetType: 'table',
  });
});
