import { renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { isOAuthFlowAuthType, submitOAuthStart, useIntegrationsApi } from './integrationsApi';

const apiClient = vi.hoisted(() => ({
  post: vi.fn(),
  get: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}));

vi.mock('@/hooks/useApiClient', () => ({
  useApiClient: () => ({ apiClient, isAuthReady: true }),
}));
vi.mock('@/utils/workspace', () => ({ getWorkspaceFromStorage: () => 'ws-1' }));

test('initiateOauth sends credentials so the state cookie is stored', async () => {
  apiClient.post.mockResolvedValue({ data: { authorizationUrl: 'https://p.example/auth', state: 's', provider: 'p' } });
  const { result } = renderHook(() => useIntegrationsApi());
  await result.current.initiateOauth({ packageId: 'pkg-1' } as never);
  expect(apiClient.post).toHaveBeenCalledWith(
    '/workspaces/ws-1/integrations/oauth/initiate',
    { packageId: 'pkg-1' },
    { credentials: 'include' }
  );
});

test('other calls do not opt in to credentials', async () => {
  apiClient.get.mockResolvedValue({ data: {} });
  const { result } = renderHook(() => useIntegrationsApi());
  await result.current.getProviders();
  expect(apiClient.get).toHaveBeenCalledWith('/workspaces/ws-1/integrations/providers');
});

test('add and replace key skip the global error toast; the form shows its own error', async () => {
  apiClient.post.mockResolvedValue({ data: {} });
  apiClient.put.mockResolvedValue({ data: {} });
  const { result } = renderHook(() => useIntegrationsApi());
  await result.current.addApiKey({ packageId: 'p', credentials: { api_key: 'k' } } as never);
  await result.current.replaceApiKey('c1', 'k');
  expect(apiClient.post).toHaveBeenLastCalledWith(
    '/workspaces/ws-1/integrations/connect/api-key',
    expect.anything(),
    { skipToast: true }
  );
  expect(apiClient.put).toHaveBeenCalledWith(expect.any(String), expect.anything(), { skipToast: true });
});

test('isOAuthFlowAuthType recognizes both oauth2 and composio providers', () => {
  expect(isOAuthFlowAuthType('oauth2')).toBe(true);
  expect(isOAuthFlowAuthType('composio')).toBe(true);
  expect(isOAuthFlowAuthType('COMPOSIO')).toBe(true);
  expect(isOAuthFlowAuthType('api_key')).toBe(false);
  expect(isOAuthFlowAuthType(undefined)).toBe(false);
});

test('initiateOauth handles Composio Connect Link redirect flow', async () => {
  apiClient.post.mockResolvedValue({
    data: {
      authorizationUrl: 'https://backend.composio.dev/connect/link-123',
      state: 'composio-state',
      provider: 'SalesforcePackage',
    },
  });
  const { result } = renderHook(() => useIntegrationsApi());
  const res = await result.current.initiateOauth({ packageId: 'pkg-salesforce' });
  expect(res.authorizationUrl).toBe('https://backend.composio.dev/connect/link-123');
  expect(apiClient.post).toHaveBeenLastCalledWith(
    '/workspaces/ws-1/integrations/oauth/initiate',
    { packageId: 'pkg-salesforce' },
    { credentials: 'include' }
  );
});

test('testConnection and removeIntegration work for saved connections including Composio', async () => {
  apiClient.post.mockResolvedValue({ data: { ok: true, balance: null, charged: false } });
  apiClient.delete.mockResolvedValue({ data: { message: 'Disconnected' } });
  const { result } = renderHook(() => useIntegrationsApi());

  const testRes = await result.current.testConnection('conn-composio-1');
  expect(testRes.ok).toBe(true);
  expect(apiClient.post).toHaveBeenLastCalledWith(
    '/integrations/test',
    { connectionId: 'conn-composio-1', workspaceId: 'ws-1' },
    { skipToast: true }
  );

  const removeRes = await result.current.removeIntegration('conn-composio-1');
  expect(removeRes.message).toBe('Disconnected');
  expect(apiClient.delete).toHaveBeenLastCalledWith(
    '/workspaces/ws-1/integrations/connections/conn-composio-1'
  );
});

test('submitOAuthStart posts state and token to the backend start step in the OAuth tab', () => {
  const submit = vi.spyOn(HTMLFormElement.prototype, 'submit').mockImplementation(function (this: HTMLFormElement) {
    expect(this.method).toBe('post');
    expect(this.action).toBe('https://api.example/api/v1/integrations/oauth/start');
    expect(this.target).toBe('texau-oauth');
    const data = Object.fromEntries(new FormData(this).entries());
    expect(data).toEqual({ state: 's-1', token: 't-1' });
  });
  submitOAuthStart('https://api.example/api/v1', 's-1', 't-1');
  expect(submit).toHaveBeenCalledOnce();
  expect(document.querySelector('form')).toBeNull();
  submit.mockRestore();
});
