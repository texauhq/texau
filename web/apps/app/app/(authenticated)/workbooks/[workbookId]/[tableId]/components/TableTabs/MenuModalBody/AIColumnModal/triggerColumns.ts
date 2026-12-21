import type { TableColumn } from '@/services/types';

/** Matches {{column-uuid}} and {{column-uuid?}}; group 1 is the uuid. */
export const uuidPattern =
  /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/gi;

/**
 * Ids of existing columns the AI column reads. System prompts pass their
 * variable -> column id mapping; custom prompts are scanned for {{uuid}}.
 */
export function getReferencedColumnIds(
  prompt: string,
  columns: TableColumn[],
  promptInputs?: Record<string, string>
): string[] {
  uuidPattern.lastIndex = 0;
  const existing = new Map(columns.map((c) => [c.id.toLowerCase(), c.id]));
  const candidates = promptInputs
    ? Object.values(promptInputs)
    : Array.from(prompt.matchAll(uuidPattern), (m) => m[1]);
  const ids = candidates.flatMap((id) => existing.get(id.toLowerCase()) ?? []);
  return [...new Set(ids)];
}
