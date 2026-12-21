import { useCallback, useEffect, useRef, useState } from 'react';
import { useIntegrationsApi } from '@/services/integrationsApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';

/**
 * Fetches dynamic choices for an action input parameter, falling back from the
 * column's stored `accountId` to the workspace's active connection for `packageId`.
 */
export function useActionChoicesWithAccount(
  actionId?: string,
  packageId?: string,
  columnAccountId?: string | null,
) {
  const { getActionChoices } = useWorkspaceTablesApi();
  const { getConnectionsByPackageId, isAuthReady: isIntegrationsAuthReady } = useIntegrationsApi();
  const getConnectionsByPackageIdRef = useRef(getConnectionsByPackageId);
  getConnectionsByPackageIdRef.current = getConnectionsByPackageId;
  const [fallbackAccountId, setFallbackAccountId] = useState<string>('');

  useEffect(() => {
    if (columnAccountId || !packageId || !isIntegrationsAuthReady) {
      setFallbackAccountId('');
      return;
    }
    let cancelled = false;
    getConnectionsByPackageIdRef
      .current(packageId)
      .then((res) => {
        if (!cancelled) {
          setFallbackAccountId(res.data?.[0]?.id ?? '');
        }
      })
      .catch(() => {
        if (!cancelled) {
          setFallbackAccountId('');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [columnAccountId, packageId, isIntegrationsAuthReady]);

  return useCallback(
    async (paramName: string) => {
      let accountId = columnAccountId || fallbackAccountId;
      if (!accountId && packageId && isIntegrationsAuthReady) {
        try {
          const res = await getConnectionsByPackageIdRef.current(packageId);
          accountId = res.data?.[0]?.id ?? '';
          if (accountId) {
            setFallbackAccountId(accountId);
          }
        } catch {
          // Proceed without accountId if connection lookup fails
        }
      }
      return getActionChoices(actionId ?? '', paramName, accountId || undefined);
    },
    [actionId, packageId, columnAccountId, fallbackAccountId, getActionChoices, isIntegrationsAuthReady],
  );
}
