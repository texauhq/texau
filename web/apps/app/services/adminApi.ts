import { useApiClient } from '@/hooks/useApiClient';
import type { UpdateStatus } from '@/lib/updates';
import { useCallback } from 'react';

export const useAdminApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  // Platform admins only. Errors are the caller's to swallow: no toast.
  const getUpdateStatus = useCallback(async (): Promise<UpdateStatus> => {
    const response = await apiClient.get<UpdateStatus>(
      '/admin/update-status',
      { skipToast: true }
    );
    return response.data;
  }, [apiClient]);

  return { getUpdateStatus, isAuthReady };
};
