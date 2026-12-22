/**
 * Parses a stored multi_select input value into selected option values.
 * New values are stored as JSON string arrays so labels containing commas
 * (e.g. "glass, ceramics and concrete manufacturing") round-trip intact.
 * Legacy comma-separated strings are still supported when reading older configs.
 */
export function parseMultiSelectValue(raw: string | undefined | null): string[] {
  if (!raw) return [];
  const trimmed = raw.trim();
  if (!trimmed) return [];
  if (trimmed.startsWith('[')) {
    try {
      const parsed: unknown = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        return parsed
          .map((item) => (typeof item === 'string' ? item.trim() : ''))
          .filter(Boolean);
      }
    } catch {
      // Fall through to legacy comma-splitting.
    }
  }
  return trimmed
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

/**
 * Serializes selected multi_select values as a JSON string array (or empty string
 * when nothing is selected), matching SplitMultiValueInput on the workflow engine.
 */
export function serializeMultiSelectValue(values: string[]): string {
  const cleaned = values.map((v) => v.trim()).filter(Boolean);
  return cleaned.length > 0 ? JSON.stringify(cleaned) : '';
}
