import { renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { useCrmSyncApi } from './crmSyncApi';

const apiClient = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}));

vi.mock('@/hooks/useApiClient', () => ({
  useApiClient: () => ({ apiClient, isAuthReady: true }),
}));

test('CRUD and run endpoints target /workspaces/:workspaceId/tables/:tableId/sync', async () => {
  apiClient.get.mockResolvedValue({ data: { data: null } });
  apiClient.post.mockResolvedValue({ data: { data: { id: 'sync-1' }, message: 'ok' } });
  apiClient.put.mockResolvedValue({ data: { data: { id: 'sync-1' }, message: 'ok' } });
  apiClient.delete.mockResolvedValue({ data: { message: 'deleted' } });

  const { result } = renderHook(() => useCrmSyncApi());

  await result.current.getTableSync('ws-1', 'tbl-1');
  expect(apiClient.get).toHaveBeenCalledWith('/workspaces/ws-1/tables/tbl-1/sync', {
    skipToast: true,
  });

  const payload = {
    connectionId: 'conn-hubspot-1',
    provider: 'hubspot',
    objectType: 'contacts' as const,
    direction: 'bidirectional' as const,
    conflictPolicy: 'last_write_wins' as const,
    fieldMappings: [{ tableColumnId: 'col-1', crmProperty: 'email' }],
    isActive: true,
  };

  await result.current.createTableSync('ws-1', 'tbl-1', payload);
  expect(apiClient.post).toHaveBeenCalledWith('/workspaces/ws-1/tables/tbl-1/sync', {
    connection_id: 'conn-hubspot-1',
    provider: 'hubspot',
    object_type: 'contacts',
    direction: 'bidirectional',
    conflict_policy: 'last_write_wins',
    field_mappings: { 'col-1': 'email' },
    status: 'active',
  });

  await result.current.updateTableSync('ws-1', 'tbl-1', { isActive: false });
  expect(apiClient.put).toHaveBeenCalledWith('/workspaces/ws-1/tables/tbl-1/sync', {
    status: 'paused',
  });

  await result.current.runTableSync('ws-1', 'tbl-1');
  expect(apiClient.post).toHaveBeenLastCalledWith('/workspaces/ws-1/tables/tbl-1/sync/run', {});

  await result.current.deleteTableSync('ws-1', 'tbl-1');
  expect(apiClient.delete).toHaveBeenCalledWith('/workspaces/ws-1/tables/tbl-1/sync');
});
