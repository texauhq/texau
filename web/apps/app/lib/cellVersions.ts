/**
 * Row versions order cell events. Nothing is rejected: the browser only uses the
 * version to drop an event older than one it has already seen for the same cell.
 */
export type CellKey = `${string}:${string}`; // rowId:columnId

const keyOf = (rowId: string, columnId: string): CellKey => `${rowId}:${columnId}`;

/** Row-wide floor key. Column ids are UUIDs, so `*` never collides with one. */
const floorKey = (rowId: string): CellKey => `${rowId}:*`;

/**
 * Seeds the map from freshly loaded rows: every cell of a row is at least as new as the row's
 * `rowVersion`, so a late event older than the loaded data is dropped. A missing field counts as 0
 * (older backends), which drops nothing.
 */
export function seedRowVersions(
  seen: Map<CellKey, number>,
  rows: ReadonlyArray<{ id: string; rowVersion?: unknown }>,
): void {
  for (const row of rows) {
    const version = typeof row.rowVersion === 'number' ? row.rowVersion : 0;
    const key = floorKey(row.id);
    if (version > (seen.get(key) ?? 0)) seen.set(key, version);
  }
}

/** True and records the version when it is newer than the last one seen for the cell. */
export function shouldApply(
  seen: Map<CellKey, number>,
  c: { rowId: string; columnId: string; rowVersion: number },
): boolean {
  const key = keyOf(c.rowId, c.columnId);
  const known = Math.max(seen.get(key) ?? -1, seen.get(floorKey(c.rowId)) ?? -1);
  if (c.rowVersion > known) {
    seen.set(key, c.rowVersion);
    return true;
  }
  return false;
}

/** Records the version a PATCH returned, so the echo of our own write is dropped. */
export function recordLocalWrite(
  seen: Map<CellKey, number>,
  rowId: string,
  columnId: string,
  rowVersion: number,
): void {
  const key = keyOf(rowId, columnId);
  if (rowVersion > (seen.get(key) ?? -1)) seen.set(key, rowVersion);
}

/**
 * Columns of a write response that are older than an event already seen for the cell. A response is a
 * snapshot of the row at the written version, so these must keep the value the grid already holds.
 */
export function supersededColumns(
  seen: Map<CellKey, number>,
  rowId: string,
  columnIds: Iterable<string>,
  rowVersion: number,
): string[] {
  const floor = seen.get(floorKey(rowId)) ?? -1;
  return [...columnIds].filter((columnId) => Math.max(seen.get(keyOf(rowId, columnId)) ?? -1, floor) > rowVersion);
}

/** `next` with the cells in `keep` taken from `prev`. */
export function keepCells<T extends Record<string, unknown>>(prev: T, next: T, keep: readonly string[]): T {
  const merged = { ...next };
  for (const columnId of keep) if (columnId in prev) merged[columnId as keyof T] = prev[columnId as keyof T];
  return merged;
}
