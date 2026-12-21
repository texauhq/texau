import { createContext, useCallback, useEffect, useEffectEvent, useMemo } from 'react';
import type { Dispatch, SetStateAction } from 'react';
import type { WorkspaceTableItem } from '@/services/types';

export const WorkbookTableIdsContext = createContext<ReadonlySet<string> | null>(null);

export const byWorkbookOrder = (a: WorkspaceTableItem, b: WorkspaceTableItem): number =>
  (a.workbookOrder ?? Number.MAX_SAFE_INTEGER) - (b.workbookOrder ?? Number.MAX_SAFE_INTEGER);

type TableCreated = { workbookId: string; table: WorkspaceTableItem };

export function useWorkbookTableCreation(
  workbookId: string | undefined,
  setTables: Dispatch<SetStateAction<WorkspaceTableItem[]>>,
  onCreated?: () => void,
) {
  const created = useMemo(() => new Map<string, WorkspaceTableItem | null>(), [workbookId]);
  const notifyCreated = useEffectEvent(() => onCreated?.());

  useEffect(() => {
    if (!workbookId) return;
    function handleCreated(event: Event) {
      const detail = (event as CustomEvent<TableCreated>).detail;
      if (detail?.workbookId !== workbookId || !detail?.table?.id) return;
      const table = detail.table;
      if (created.has(table.id)) return;
      created.set(table.id, table);
      setTables(current => current.some(({ id }) => id === table.id) ? current : [...current, table].sort(byWorkbookOrder));
      notifyCreated();
    }
    window.addEventListener('texau:table-created', handleCreated);
    return () => window.removeEventListener('texau:table-created', handleCreated);
  }, [created, setTables, workbookId]);

  return useCallback((serverTables: WorkspaceTableItem[]) => {
    const byId = new Map(serverTables.map(table => [table.id, table]));
    for (const [id, table] of created) {
      if (byId.has(id)) created.set(id, null);
      else if (table) byId.set(id, table);
    }
    return [...byId.values()].sort(byWorkbookOrder);
  }, [created]);
}
