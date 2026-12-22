import type { TableColumn } from '@/services/types';
import type { Mapping, WorkflowNode } from './graph';

type Field = Pick<Mapping, 'key' | 'label' | 'reason' | 'sourcePath'>;

export type ColumnReference = Field & {
  sourceId: string;
  sourceTableId?: string;
};

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const PLACEHOLDER = /\{\{([^{}]+)\}\}/g;
const DOTTED_PATH = /^((?:\.[A-Za-z_][A-Za-z_0-9]*)+)(?![\w$.\[])/;

export function referenceId(id: string): string {
  return UUID.test(id) ? id.toLowerCase() : id;
}

function record(value: unknown): Record<string, unknown> | undefined {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : undefined;
}

function parseJSON(value: unknown): unknown {
  if (typeof value !== 'string') return value;
  try {
    return JSON.parse(value);
  } catch {
    return undefined;
  }
}

function schemaFields(value: unknown): Map<string, Record<string, unknown>> {
  const schema = parseJSON(parseJSON(value));
  const fields = new Map<string, Record<string, unknown>>();
  if (Array.isArray(schema)) {
    for (const item of schema) {
      const field = record(item);
      if (field && typeof field.name === 'string') fields.set(field.name, field);
    }
  } else {
    const objectSchema = record(schema);
    for (const [name, value] of Object.entries(record(objectSchema?.properties) ?? objectSchema ?? {})) {
      const field = record(value);
      if (field) fields.set(name, field);
    }
  }
  return fields;
}

function plainReferences(
  value: unknown,
  field: Field,
  localNodes: ReadonlyMap<string, WorkflowNode>,
  bareId?: 'local' | 'uuid',
): ColumnReference[] {
  if (typeof value !== 'string') return [];
  const text = value.trim();
  if (bareId && (localNodes.has(referenceId(text)) || (bareId === 'uuid' && UUID.test(text)))) {
    return [{ ...field, sourceId: text }];
  }

  const references: ColumnReference[] = [];
  for (const match of text.matchAll(PLACEHOLDER)) {
    const sourceId = match[1].trim().replace(/\?$/, '').trim();
    if (!localNodes.has(referenceId(sourceId)) && !UUID.test(sourceId)) continue;
    const sourcePath = field.reason === 'formula'
      ? DOTTED_PATH.exec(text.slice(match.index + match[0].length))?.[1].slice(1)
      : undefined;
    references.push({ ...field, sourceId, ...(sourcePath ? { sourcePath } : {}) });
  }
  return references;
}

function qualifiedReference(value: unknown, field: Field): ColumnReference | undefined {
  const object = record(parseJSON(value));
  const sourceTableId = object?.tableInstanceId;
  const sourceId = object?.columnId;
  if (typeof sourceTableId === 'string' && sourceTableId && typeof sourceId === 'string' && sourceId) {
    return { ...field, sourceId, sourceTableId };
  }
}

function inputReferences(
  config: Record<string, unknown> | undefined,
  localNodes: ReadonlyMap<string, WorkflowNode>,
  directTemplates: boolean,
): ColumnReference[] {
  const schema = schemaFields(config?.input_schema);
  const result: ColumnReference[] = [];
  for (const [key, value] of Object.entries(record(config?.input_mapping) ?? {})) {
    const fieldSchema = schema.get(key);
    if (fieldSchema?.type === 'select' || fieldSchema?.type === 'multi_select' || fieldSchema?.type === 'dynamic_select') continue;
    const label = typeof fieldSchema?.displayName === 'string' && fieldSchema.displayName
      ? fieldSchema.displayName
      : key;
    const field: Field = { key, label, reason: 'input' };
    if (fieldSchema?.input_type === 'direct') {
      if (directTemplates) result.push(...plainReferences(value, field, localNodes, 'local'));
      continue;
    }
    const qualified = qualifiedReference(value, field);
    if (qualified) result.push(qualified);
    else result.push(...plainReferences(value, field, localNodes, 'uuid'));
  }
  return result;
}

const CONDITION_FIELD: Field = { key: 'run_conditions', label: 'Condition', reason: 'condition' };

function conditionReferences(value: unknown): ColumnReference[] {
  const filter = record(parseJSON(value));
  const references: ColumnReference[] = [];
  if (Array.isArray(filter?.conditions)) {
    for (const item of filter.conditions) {
      const sourceId = record(item)?.columnId;
      if (typeof sourceId === 'string' && sourceId) {
        references.push({ sourceId, ...CONDITION_FIELD });
      }
    }
  }
  if (Array.isArray(filter?.groups)) {
    for (const group of filter.groups) references.push(...conditionReferences(group));
  }
  return references;
}

function runSettingReferences(
  config: Record<string, unknown> | undefined,
  localNodes: ReadonlyMap<string, WorkflowNode>,
): ColumnReference[] {
  const settings = record(config?.run_settings);
  const condition = settings?.run_conditions;
  const parsed = parseJSON(condition);
  const references = typeof condition === 'string' && parsed === undefined
    ? plainReferences(condition, CONDITION_FIELD, localNodes)
    : conditionReferences(parsed);
  if (Array.isArray(settings?.depends_on)) {
    for (const sourceId of settings.depends_on) {
      if (typeof sourceId === 'string' && sourceId) {
        references.push({ sourceId, key: 'depends_on', label: 'Dependency', reason: 'dependency' });
      }
    }
  }
  return references;
}

const HTTP_FIELDS = [
  ['url', 'http_url', 'HTTP URL'],
  ['headers', 'http_headers', 'HTTP headers'],
  ['body', 'http_body', 'HTTP body'],
  ['query_params', 'http_query_params', 'HTTP query parameters'],
  ['path_params', 'http_path_params', 'HTTP path parameters'],
] as const;

function httpReferences(value: unknown, localNodes: ReadonlyMap<string, WorkflowNode>): ColumnReference[] {
  const endpoint = record(value);
  if (!endpoint) return [];

  const references: ColumnReference[] = [];
  for (const [name, key, label] of HTTP_FIELDS) {
    // Number referenced HTTP leaves without retaining their names or values.
    const value = endpoint[name];
    const isBody = name === 'body';
    const values = [isBody ? parseJSON(value) ?? value : value];
    let fieldNumber = 1;
    while (values.length > 0) {
      const current = values.pop();
      if (typeof current === 'object' && current !== null) {
        for (const [property, child] of Object.entries(current).reverse()) {
          values.push(child);
          // The workflow substitutes templates in serialized JSON, including object keys.
          if (isBody && !Array.isArray(current)) values.push(property);
        }
        continue;
      }

      const fieldKey = fieldNumber === 1 ? key : `${key}.${fieldNumber}`;
      const fieldLabel = fieldNumber === 1 ? label : `${label} field ${fieldNumber}`;
      const leaf = plainReferences(current, { key: fieldKey, label: fieldLabel, reason: 'http' }, localNodes);
      if (leaf.length > 0) {
        references.push(...leaf);
        fieldNumber++;
      }
    }
  }
  return references;
}

function writeReferences(
  value: unknown,
  localNodes: ReadonlyMap<string, WorkflowNode>,
  currentTableId: string,
): ColumnReference[] {
  const write = record(value);
  const targetTableId = write?.targetTableId;
  const isCurrentTable = typeof targetTableId === 'string' && referenceId(targetTableId) === currentTableId;
  const mappings = Object.entries(record(write?.columnMappings) ?? {});
  return mappings.flatMap(([targetField, expression], index) => {
    const target = isCurrentTable ? localNodes.get(referenceId(targetField)) : undefined;
    // Keep write fields distinct without retaining destination IDs from another table.
    const fallbackKey = index === 0 ? 'write_to_table' : `write_to_table.${index + 1}`;
    return plainReferences(expression, {
      key: target?.id ?? fallbackKey,
      label: target?.label ?? 'Write to table',
      reason: 'write',
    }, localNodes, 'uuid');
  });
}

export function readColumnReferences(
  column: TableColumn,
  localNodes: ReadonlyMap<string, WorkflowNode>,
  currentTableId: string,
): { references: ColumnReference[]; promptUnavailable: boolean } {
  const processor = record(column.processorConfig);
  const derived = record(column.derivedConfig);
  const datasource = record(column.datasourceConfig);
  const out = record(column.outConfig);
  const prompt = record(processor?.prompt_config);
  // The workbook API strips prompt_config from system-prompt columns.
  const promptUnavailable = processor?.source === 'system';

  return {
    promptUnavailable,
    references: [
      ...inputReferences(processor, localNodes, true),
      ...inputReferences(derived, localNodes, false),
      ...inputReferences(out, localNodes, false),
      ...plainReferences(derived?.formula, { key: 'formula', label: 'Formula', reason: 'formula' }, localNodes, 'uuid'),
      ...(!promptUnavailable ? [
        ...plainReferences(prompt?.user_prompt, { key: 'user_prompt', label: 'Prompt', reason: 'prompt' }, localNodes),
        ...plainReferences(prompt?.system_prompt, { key: 'system_prompt', label: 'System prompt', reason: 'prompt' }, localNodes),
      ] : []),
      ...httpReferences(processor?.http_endpoint, localNodes),
      ...writeReferences(out?.write_to_table, localNodes, currentTableId),
      ...[processor, derived, datasource, out].flatMap(config => runSettingReferences(config, localNodes)),
    ],
  };
}
