import type { ParamRow } from './HttpColumnForm';
import type { TableColumn, TableRowData } from '@/services/types';

export interface ColumnOption {
  id: string;
  name: string;
  type: string;
}

/**
 * Get display name for a column
 */
export function getColumnDisplayName(
  column: TableColumn | undefined,
  columnId: string,
): string {
  if (!column) return columnId;
  return column.displayName || column.columnName || column.name || columnId;
}

/**
 * Extract path parameter names from a URL (e.g., /users/:id/posts/:postId)
 */
export function extractPathParamNames(url: string): string[] {
  if (!url) return [];
  const matches = url.match(/:([A-Za-z_][A-Za-z0-9_]*)/g);
  return matches ? matches.map((m) => m.slice(1)) : [];
}

/**
 * Extract query parameters from URL query string
 */
export function extractQueryEntries(url: string): Array<{ key: string; value: string }> {
  if (!url.includes('?')) return [];
  const queryString = url.split('?')[1]?.split('#')[0];
  if (!queryString) return [];

  const entries: Array<{ key: string; value: string }> = [];
  const params = new URLSearchParams(queryString);
  params.forEach((value, key) => {
    entries.push({ key, value });
  });
  return entries;
}

/**
 * Check if URL has a query string
 */
export function hasQueryString(url: string): boolean {
  return url.includes('?') && url.split('?')[1] !== '';
}

/**
 * Create a Map of column IDs to display names
 */
export function createColumnIdToDisplayNameMap(
  columns: TableColumn[],
): Map<string, string> {
  const map = new Map<string, string>();
  columns.forEach((col) => {
    map.set(col.id, getColumnDisplayName(col, col.id));
  });
  return map;
}

/**
 * Create a Map of column display names to IDs
 */
export function createColumnNameToIdMap(
  columns: TableColumn[],
): Map<string, string> {
  const map = new Map<string, string>();
  columns.forEach((col) => {
    const name = getColumnDisplayName(col, col.id);
    map.set(name, col.id);
  });
  return map;
}

/**
 * Resolve a token to a column ID using name or ID lookups
 */
export function resolveTokenToColumnId(
  token: string,
  columnIdToDisplayName: Map<string, string>,
  columnNameToId: Map<string, string>,
): string | null {
  if (columnIdToDisplayName.has(token)) return token;
  const byName = columnNameToId.get(token);
  return byName || null;
}

/**
 * Get value from a table row cell
 */
export function getRowCellValue(row: TableRowData, columnId: string): unknown {
  const cellData = (row as any)?.[columnId];
  if (cellData && typeof cellData === 'object' && 'value' in cellData) {
    return (cellData as { value?: unknown }).value ?? '';
  }
  return cellData ?? '';
}

/**
 * Check if a value is considered "missing"
 */
export function isMissingMappedValue(value: unknown): boolean {
  return value === null || value === undefined || value === '';
}

/**
 * Resolve a ParamRow value for the test/execution context
 */
export function resolveParamRowValueForTest(
  param: ParamRow,
  row: TableRowData,
  missing: Set<string>,
): string {
  if (param.columnId) {
    const value = getRowCellValue(row, param.columnId);
    if (isMissingMappedValue(value)) {
      missing.add(param.columnId);
      return '';
    }
    return encodeURIComponent(String(value));
  }
  return encodeURIComponent(param.rawValue || '');
}

/**
 * Recursively resolve body tokens and values
 */
export function resolveBodyRecursively(
  node: unknown,
  row: TableRowData,
  missing: Set<string>,
  resolveTokenToColumnId: (token: string) => string | null,
): unknown {
  if (typeof node === 'string') {
    if (!node.includes('{{')) return node;
    return node.replace(/\{\{([^}]+)\}\}/g, (full, tokenRaw) => {
      const token = String(tokenRaw ?? '').trim();
      const columnId = resolveTokenToColumnId(token);
      if (!columnId) return full;
      const value = getRowCellValue(row, columnId);
      if (isMissingMappedValue(value)) {
        missing.add(columnId);
        return '';
      }
      return String(value);
    });
  }
  if (Array.isArray(node)) {
    return node.map((v) => resolveBodyRecursively(v, row, missing, resolveTokenToColumnId));
  }
  if (node && typeof node === 'object') {
    const out: Record<string, unknown> = {};
    Object.entries(node as Record<string, unknown>).forEach(([k, v]) => {
      out[k] = resolveBodyRecursively(v, row, missing, resolveTokenToColumnId);
    });
    return out;
  }
  return node;
}

/**
 * Substitute tokens in a string without URL encoding (for request body)
 */
export function substituteTokensInStringForBody(
  template: string,
  row: TableRowData,
  missing: Set<string>,
): string {
  if (!template) return '';
  return template.replace(/{{\s*([^}]+)\s*}}/g, (match, columnId) => {
    const trimmedId = String(columnId).trim();
    const value = row[trimmedId as keyof TableRowData];

    if (value === undefined || value === null || value === '') {
      missing.add(trimmedId);
      return '';
    }

    return String(value);
  });
}

/**
 * Substitute tokens in a string with URL encoding (for path/query params)
 */
export function substituteTokensInStringForUrl(
  input: string,
  row: TableRowData,
  missing: Set<string>,
  resolveTokenToColumnId: (token: string) => string | null,
): string {
  if (!input.includes('{{')) return input;
  return input.replace(/\{\{([^}]+)\}\}/g, (full, tokenRaw) => {
    const token = String(tokenRaw ?? '').trim();
    const columnId = resolveTokenToColumnId(token);
    if (!columnId) return full;
    const value = getRowCellValue(row, columnId);
    if (isMissingMappedValue(value)) {
      missing.add(columnId);
      return '';
    }
    return encodeURIComponent(String(value));
  });
}
