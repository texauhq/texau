import { renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { useSchedulersApi } from './schedulersApi';

const apiClient = vi.hoisted(() => ({ get: vi.fn() }));

vi.mock('@/hooks/useApiClient', () => ({
  useApiClient: () => ({ apiClient, isAuthReady: true }),
}));
vi.mock('@/utils/workspace', () => ({ getWorkspaceFromStorage: () => 'ws-1' }));

test('table schedules are filtered by the server, not from the first page', async () => {
  const rows = [{ id: 's1', tableInstanceId: 't-9' }];
  apiClient.get.mockResolvedValue({ data: { data: rows } });
  const { result } = renderHook(() => useSchedulersApi());

  expect(await result.current.getSchedulesByTableId('t-9')).toEqual(rows);
  expect(apiClient.get).toHaveBeenCalledWith('/workspaces/ws-1/schedules?page=1&limit=100&tableInstanceId=t-9');
});

test('reads the workspace minimum from the core subscription status route', async () => {
  const { result } = renderHook(() => useSchedulersApi());
  apiClient.get.mockResolvedValueOnce({ data: { entitlements: { minIntervalSeconds: 901 } } });
  expect(await result.current.getMinimumIntervalMinutes('workspace-with-override')).toBe(16);
  expect(apiClient.get).toHaveBeenLastCalledWith('/billing/subscriptions/status/workspace-with-override', { skipToast: true });

  apiClient.get.mockResolvedValueOnce({ data: { entitlements: {} } });
  await expect(result.current.getMinimumIntervalMinutes('workspace-without-limit')).rejects.toThrow('unavailable');
});
