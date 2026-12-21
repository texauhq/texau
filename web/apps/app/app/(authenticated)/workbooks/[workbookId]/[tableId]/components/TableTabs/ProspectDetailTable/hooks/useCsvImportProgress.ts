import { useCallback, useEffect, useRef } from 'react';

const OBSERVATION_MS = 30_000;
const REFRESH_MS = 2_000;

type PendingImport = {
  tableId: string;
  expiresAt: number;
  accepted: boolean;
  observed: boolean;
};

export function useCsvImportProgress({
  workspaceId,
  workbookId,
  tableId,
  refresh,
  onImported,
}: {
  workspaceId: string | null;
  workbookId: string | null;
  tableId: string | null;
  refresh: () => Promise<unknown>;
  onImported: () => void;
}) {
  const pending = useRef<PendingImport | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const callbacks = useRef({ refresh, onImported });
  callbacks.current = { refresh, onImported };

  const clear = useCallback(() => {
    pending.current = null;
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
  }, []);

  useEffect(() => clear, [clear, workspaceId, workbookId, tableId]);

  const finish = useCallback(() => {
    clear();
    callbacks.current.onImported();
  }, [clear]);

  const observeBulkRows = useCallback((id: string) => {
    const attempt = pending.current;
    if (!attempt || attempt.tableId !== id || tableId !== id) return;
    if (Date.now() >= attempt.expiresAt) {
      clear();
      return;
    }
    attempt.observed = true;
    if (attempt.accepted) finish();
  }, [clear, finish, tableId]);

  const enqueue = useCallback(async (target: string | undefined, submit: () => Promise<unknown>) => {
    if (!target || target !== tableId) {
      await submit();
      return;
    }

    clear();
    const attempt = { tableId: target, expiresAt: Date.now() + OBSERVATION_MS, accepted: false, observed: false };
    pending.current = attempt;
    try {
      await submit();
    } catch (error) {
      if (pending.current === attempt) clear();
      throw error;
    }
    if (pending.current !== attempt) return;
    attempt.accepted = true;
    if (attempt.observed) {
      finish();
      return;
    }

    // Refresh polling is a rendering fallback. Only the bulk SSE event can advance progress.
    async function refreshUntilExpiry() {
      if (pending.current !== attempt) return;
      await callbacks.current.refresh().catch(() => undefined);
      if (pending.current !== attempt) return;
      timer.current = setTimeout(() => {
        if (pending.current !== attempt) return;
        if (Date.now() >= attempt.expiresAt) clear();
        else void refreshUntilExpiry();
      }, REFRESH_MS);
    }
    await refreshUntilExpiry();
  }, [clear, finish, tableId]);

  return { enqueue, observeBulkRows };
}
