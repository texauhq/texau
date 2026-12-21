import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { Dispatch, SetStateAction } from 'react';
import { useWorkbooksApi } from '@/services/workbooksApi';
import type { WorkspaceTableItem } from '@/services/types';

import { useWorkbookTableCreation } from '@/hooks/useWorkbookTableCreation';

type UseWorkbookTargetTableArgs = {
    workbookId?: string;
    currentTableId: string;
    enabled?: boolean;
    /** Pre-seeds the selection (e.g. a previously-saved target table id when editing an existing column) so it's already correct on first render, instead of waiting on the async table fetch to confirm it. */
    initialTargetTableId?: string | null;
};

type UseWorkbookTargetTableReturn = {
    workbookTables: WorkspaceTableItem[];
    setWorkbookTables: Dispatch<SetStateAction<WorkspaceTableItem[]>>;
    isLoadingTables: boolean;
    selectedTargetTableId: string | null;
    setSelectedTargetTableId: Dispatch<SetStateAction<string | null>>;
    refresh: () => Promise<void>;
};

export function useWorkbookTargetTable({
    workbookId,
    currentTableId,
    enabled = true,
    initialTargetTableId = null,
}: UseWorkbookTargetTableArgs): UseWorkbookTargetTableReturn {
    const { getWorkbook, isAuthReady } = useWorkbooksApi();

    const [workbookTables, setWorkbookTables] = useState<WorkspaceTableItem[]>([]);
    const [isLoadingTables, setIsLoadingTables] = useState(false);
    const [selectedTargetTableId, setSelectedTargetTableId] = useState<string | null>(initialTargetTableId);
    const mergeCreatedTables = useWorkbookTableCreation(enabled ? workbookId : undefined, setWorkbookTables);
    const listRequest = useRef(0);

    useEffect(() => {
        setSelectedTargetTableId(initialTargetTableId);
    }, [initialTargetTableId]);

    const canFetch = useMemo(
        () => Boolean(enabled && workbookId && isAuthReady),
        [enabled, workbookId, isAuthReady]
    );

    const refresh = useCallback(async () => {
        if (!canFetch || !workbookId) return;

        const request = ++listRequest.current;
        setIsLoadingTables(true);
        try {
            const wb = await getWorkbook(workbookId, { includeTables: true });
            if (request !== listRequest.current) return;
            setWorkbookTables(mergeCreatedTables(wb.tables ?? []).filter(table => table.id !== currentTableId));
        } catch {
            // Keep the last known list and selection on a failed refresh.
        } finally {
            if (request === listRequest.current) setIsLoadingTables(false);
        }
    }, [canFetch, workbookId, getWorkbook, currentTableId, mergeCreatedTables]);

    useEffect(() => {
        void refresh();
        return () => { listRequest.current += 1; };
    }, [refresh]);

    return {
        workbookTables,
        setWorkbookTables,
        isLoadingTables,
        selectedTargetTableId,
        setSelectedTargetTableId,
        refresh,
    };
}

