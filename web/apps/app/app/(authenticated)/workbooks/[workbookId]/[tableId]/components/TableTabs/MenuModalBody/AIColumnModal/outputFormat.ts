export function extractJsonSchemaFromOutputFormat(
  raw: unknown,
  outputType?: string
): {
  format: 'json' | 'text';
  jsonSchema: Record<string, unknown> | null;
} {
  const fallbackFormat: 'json' | 'text' = outputType === 'json' ? 'json' : 'text';
  let parsed: unknown = raw;
  if (typeof raw === 'string') {
    const trimmed = raw.trim();
    if (trimmed === 'json') return { format: 'json', jsonSchema: null };
    if (trimmed === 'text' || !trimmed) return { format: 'text', jsonSchema: null };
    try {
      parsed = JSON.parse(trimmed);
    } catch {
      return { format: fallbackFormat, jsonSchema: null };
    }
  }
  if (typeof parsed === 'object' && parsed !== null) {
    const rf = (parsed as { response_format?: unknown }).response_format;
    if (typeof rf === 'object' && rf !== null) {
      const js = (rf as { json_schema?: { schema?: unknown } }).json_schema;
      if (js && typeof js.schema === 'object' && js.schema !== null) {
        return {
          format: 'json',
          jsonSchema: js.schema as Record<string, unknown>,
        };
      }
    }
    if (Object.keys(parsed).length === 0) {
      return { format: fallbackFormat, jsonSchema: null };
    }
    return { format: 'json', jsonSchema: null };
  }
  return { format: fallbackFormat, jsonSchema: null };
}
