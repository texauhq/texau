import { renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { useWorkbooksApi } from './workbooksApi';

const { get, toastError } = vi.hoisted(() => ({ get: vi.fn(), toastError: vi.fn() }));
vi.mock('@/hooks/useApiClient', () => ({ useApiClient: () => ({ apiClient: { get }, isAuthReady: true }) }));
vi.mock('@/utils/workspace', () => ({ getWorkspaceFromStorage: () => 'workspace' }));
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast: { error: toastError } }));

test('an inline missing state suppresses the toast and repeated 404 alerts share a stable id elsewhere', async () => {
  const missing = { status: 404 };
  get.mockRejectedValue(missing);
  const { result } = renderHook(() => useWorkbooksApi());

  await expect(result.current.getWorkbook('w1', { skipNotFoundToast: true })).rejects.toBe(missing);
  expect(toastError).not.toHaveBeenCalled();

  await expect(result.current.getWorkbook('w1')).rejects.toBe(missing);
  await expect(result.current.getWorkbook('w1')).rejects.toBe(missing);
  expect(toastError.mock.calls).toEqual([
    ['Workbook not found', { id: 'workbook-not-found-w1' }],
    ['Workbook not found', { id: 'workbook-not-found-w1' }],
  ]);
});
