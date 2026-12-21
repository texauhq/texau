import type { TableColumn } from '@/services/types';
import { normalizeStringForComparison } from '@/lib/stringUtils';

export type ColumnMatch = { id: string; exact: boolean };

type Matchable = Pick<TableColumn, 'id' | 'name' | 'columnName' | 'displayName'>;

const labels = (col: Matchable): string[] =>
  [col.name, col.columnName, col.displayName].filter((n): n is string =>
    Boolean(n)
  );

/** Pass 1: exact normalized match. Pass 2: one name contains the other (loose, exact:false). Columns in `used` are skipped. */
export function matchColumn(
  name: string,
  columns: Matchable[],
  used: ReadonlySet<string> = new Set()
): ColumnMatch | null {
  const target = normalizeStringForComparison(name);
  if (!target) return null;
  const free = columns.filter((c) => !used.has(c.id));
  for (const col of free) {
    if (labels(col).some((l) => normalizeStringForComparison(l) === target)) {
      return { id: col.id, exact: true };
    }
  }
  for (const col of free) {
    const hit = labels(col).some((l) => {
      const n = normalizeStringForComparison(l);
      return n !== '' && (n.includes(target) || target.includes(n));
    });
    if (hit) return { id: col.id, exact: false };
  }
  return null;
}
