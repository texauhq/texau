import type { TableColumn } from "@/services/types";

/** Parent column and the columns that reference `columnId` (mapping, dependencies, derived config, prompt text). */
export function columnLinks(
  columnId: string,
  columns: TableColumn[]
): { parent?: TableColumn; usedIn: TableColumn[] } {
  const self = columns.find((c) => c.id === columnId);
  const parent = self?.parentColumnId ? columns.find((c) => c.id === self.parentColumnId) : undefined;
  // Substring match on serialized config, ids are UUIDs so false hits are unlikely
  const usedIn = columns.filter(
    (c) =>
      c.id !== columnId &&
      JSON.stringify([c.processorConfig, c.dependencies, c.derivedConfig]).includes(columnId)
  );
  return { parent, usedIn };
}
