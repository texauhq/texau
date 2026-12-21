import { LEAD_SEARCH_ACTION_ID } from '@/constants/actions';
import type { useTablesApi } from '@/services/tablesApi';
import type { useWorkbooksApi } from '@/services/workbooksApi';
import type { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';

const STARTER_COLUMNS = ['Name', 'Email', 'Company'];
export const DEFAULT_TABLE_NAME = 'Table 1';

type CreateColumn = ReturnType<typeof useWorkspaceTablesApi>['createColumn'];

export type StarterWorkbook = {
  workbookId: string;
  tableId?: string;
  missing: string[];
};

// After creation, return the existing workbook even when setting up its table failed.
export async function createStarterWorkbook(
  { createWorkbook, createColumn }: Pick<ReturnType<typeof useWorkbooksApi>, 'createWorkbook'> & { createColumn: CreateColumn }
): Promise<StarterWorkbook> {
  const workbook = await createWorkbook(
    { name: 'Untitled workbook', tableName: DEFAULT_TABLE_NAME },
    { createDefaults: false }
  );
  return addColumns({ workbookId: workbook.id, tableId: workbook.tables?.[0]?.id, missing: STARTER_COLUMNS }, createColumn);
}

export async function resumeStarterWorkbook(
  { getWorkbook, createColumn, createTable, getWorkspaceTable }: Pick<ReturnType<typeof useWorkbooksApi>, 'getWorkbook'> &
    Pick<ReturnType<typeof useTablesApi>, 'createTable'> &
    Pick<ReturnType<typeof useWorkspaceTablesApi>, 'getWorkspaceTable'> & { createColumn: CreateColumn },
  previous: StarterWorkbook
): Promise<StarterWorkbook> {
  const { workbookId } = previous;
  let { tableId, missing } = previous;
  try {
    if (!tableId) {
      const workbook = await getWorkbook(workbookId, { includeTables: true });
      tableId = workbook.tables?.[0]?.id;
      if (!tableId) {
        const table = await createTable(
          { workspaceId: workbook.workspaceId, workbookId, name: DEFAULT_TABLE_NAME },
          { createDefaults: false }
        );
        tableId = table.data.id;
      }
    }
    // A column request may have committed even if the response was lost.
    const { data } = await getWorkspaceTable(tableId);
    const existing = new Set(data.columns.map((column) => column.columnName ?? column.name));
    missing = missing.filter((name) => !existing.has(name.toLowerCase()));
  } catch {
    return { workbookId, tableId, missing };
  }
  return addColumns({ workbookId, tableId, missing }, createColumn);
}

async function addColumns(
  starter: StarterWorkbook,
  createColumn: CreateColumn
): Promise<StarterWorkbook> {
  const { tableId, missing } = starter;
  if (!tableId) return starter;

  const failed: string[] = [];
  for (const name of missing) {
    try {
      await createColumn(tableId, {
        columnName: name.toLowerCase(),
        displayName: name,
        columnType: 'static',
        dataType: 'text',
        columnOrder: STARTER_COLUMNS.indexOf(name),
      });
    } catch {
      failed.push(name);
    }
  }
  return { ...starter, missing: failed };
}

export type StarterPanel = 'csv' | 'leads';

// The table page reads these once and then drops them. openDataSource needs the action to open.
const PANEL_QUERY: Record<StarterPanel, string> = {
  csv: 'guidedOpen=csv',
  leads: `openDataSource=1&dataSourceActionId=${LEAD_SEARCH_ACTION_ID}`,
};

export function starterWorkbookPath({ workbookId, tableId }: StarterWorkbook, panel?: StarterPanel) {
  const base = `/workbooks/${workbookId}`;
  return panel && tableId ? `${base}/${tableId}?${PANEL_QUERY[panel]}` : base;
}
