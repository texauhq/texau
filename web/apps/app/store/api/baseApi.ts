import { createApi, type BaseQueryFn } from '@reduxjs/toolkit/query/react';
import { createApiClient, type ApiClient } from '@/services/apiClient';
import {
  selectActiveWorkspaceId,
  selectActiveWorkspaceOrganizationId,
} from '@/store/selectors';
import type { RootState } from '@/store/types';
import { getToken } from './token';

export type ApiArgs = {
  url: string;
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  headers?: HeadersInit;
  service?: 'core' | 'billing';
};

export type ApiError = {
  status: number;
  message: string;
  code?: string;
};

const BILLING_API_FALLBACK = 'http://localhost:3001';

function baseUrlFor(service: ApiArgs['service']): string | undefined {
  if (service === 'billing') {
    const configured = process.env.NEXT_PUBLIC_BILLING_API_URL;
    if (configured) {
      return configured;
    }
    // Oss has no billing service. The localhost fallback would send the
    // session JWT to whatever is listening on the visitor's port 3001.
    if (process.env.NEXT_PUBLIC_TEXAU_EDITION === 'oss') {
      return undefined;
    }
    return BILLING_API_FALLBACK;
  }
  return process.env.NEXT_PUBLIC_API_URL;
}

function isNumericStatus(
  value: unknown
): value is { status: number; message?: unknown; code?: unknown } {
  return (
    typeof value === 'object' &&
    value !== null &&
    'status' in value &&
    typeof value.status === 'number'
  );
}

function toApiError(thrown: unknown): ApiError {
  if (isNumericStatus(thrown)) {
    const error: ApiError = {
      status: thrown.status,
      message: typeof thrown.message === 'string' ? thrown.message : 'Request failed',
    };
    if (typeof thrown.code === 'string') {
      error.code = thrown.code;
    }
    return error;
  }

  if (thrown instanceof Error) {
    return { status: 0, message: thrown.message };
  }

  return { status: 0, message: 'Request failed' };
}

async function request(
  client: ApiClient,
  method: NonNullable<ApiArgs['method']>,
  url: string,
  body: unknown,
  headers?: HeadersInit
) {
  switch (method) {
    case 'POST':
      return headers
        ? client.post(url, body, { headers })
        : client.post(url, body);
    case 'PUT':
      return headers ? client.put(url, body, { headers }) : client.put(url, body);
    case 'PATCH':
      return headers
        ? client.patch(url, body, { headers })
        : client.patch(url, body);
    case 'DELETE':
      return headers ? client.delete(url, { headers }) : client.delete(url);
    default:
      return headers ? client.get(url, { headers }) : client.get(url);
  }
}

export const apiClientBaseQuery: BaseQueryFn<ApiArgs, unknown, ApiError> = async (
  args,
  api
) => {
  let token: string | null;
  try {
    token = await getToken();
  } catch (thrown) {
    return { error: toApiError(thrown) };
  }
  if (!token) {
    return {
      error: { status: 401, message: 'No authentication token available' },
    };
  }

  const state = api.getState() as RootState;
  const workspaceId = selectActiveWorkspaceId(state);
  const organisationId = selectActiveWorkspaceOrganizationId(state);
  const baseUrl = baseUrlFor(args.service);
  if (args.service === 'billing' && !baseUrl) {
    return { error: { status: 0, message: 'Billing is not configured' } };
  }
  const client = createApiClient(token, {
    baseUrl,
    workspaceId: workspaceId ?? undefined,
    organisationId: organisationId ?? undefined,
  });

  try {
    const response = await request(
      client,
      args.method ?? 'GET',
      args.url,
      args.body,
      args.headers
    );
    return { data: response.data };
  } catch (thrown) {
    return { error: toApiError(thrown) };
  }
};

export const baseApi = createApi({
  reducerPath: 'texauApi',
  baseQuery: apiClientBaseQuery,
  tagTypes: ['Credits', 'Pricing', 'Run', 'Trash'],
  endpoints: () => ({}),
});
