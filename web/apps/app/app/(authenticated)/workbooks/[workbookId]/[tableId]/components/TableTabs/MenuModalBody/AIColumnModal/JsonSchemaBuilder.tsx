'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { NATIVE_SELECT } from '@/lib/wave4Format';
import { Plus, Trash2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

export type SchemaFieldType =
  | 'string'
  | 'number'
  | 'boolean'
  | 'array'
  | 'object';

export interface SchemaField {
  id: string;
  name: string;
  type: SchemaFieldType;
  required: boolean;
  description?: string;
}

const VALID_TYPES = new Set<SchemaFieldType>([
  'string',
  'number',
  'boolean',
  'array',
  'object',
]);

function nextId(): string {
  return `field_${Math.random().toString(36).slice(2, 9)}`;
}

export function serializeJsonSchema(
  fields: SchemaField[]
): Record<string, unknown> | null {
  const properties: Record<string, Record<string, unknown>> = {};
  const required: string[] = [];

  for (const field of fields) {
    const name = field.name.trim();
    if (!name) {
      continue;
    }
    const prop: Record<string, unknown> = { type: field.type };
    const desc = field.description?.trim();
    if (desc) {
      prop.description = desc;
    }
    properties[name] = prop;
    if (field.required) {
      required.push(name);
    }
  }

  if (Object.keys(properties).length === 0) {
    return null;
  }

  return {
    type: 'object',
    properties,
    required,
    additionalProperties: false,
  };
}

export function parseJsonSchema(schema: unknown): SchemaField[] {
  if (typeof schema !== 'object' || schema === null) {
    return [];
  }
  const obj = schema as {
    properties?: Record<string, { type?: string; description?: string }>;
    required?: unknown;
  };
  if (!obj.properties || typeof obj.properties !== 'object') {
    return [];
  }
  const requiredSet = new Set(
    Array.isArray(obj.required)
      ? obj.required.filter((item): item is string => typeof item === 'string')
      : []
  );

  return Object.entries(obj.properties).map(([name, def]) => {
    const rawType = def?.type ?? 'string';
    const type: SchemaFieldType = VALID_TYPES.has(rawType as SchemaFieldType)
      ? (rawType as SchemaFieldType)
      : 'string';
    return {
      id: nextId(),
      name,
      type,
      required: requiredSet.has(name),
      description: typeof def?.description === 'string' ? def.description : '',
    };
  });
}

export interface JsonSchemaBuilderProps {
  value: Record<string, unknown> | null | undefined;
  onChange: (schema: Record<string, unknown> | null) => void;
}

export function JsonSchemaBuilder({ value, onChange }: JsonSchemaBuilderProps) {
  const [fields, setFields] = useState<SchemaField[]>(() =>
    parseJsonSchema(value)
  );
  const lastEmittedRef = useRef<string>(JSON.stringify(value ?? null));

  useEffect(() => {
    const incoming = JSON.stringify(value ?? null);
    if (incoming !== lastEmittedRef.current) {
      lastEmittedRef.current = incoming;
      setFields(parseJsonSchema(value));
    }
  }, [value]);

  const commit = (next: SchemaField[]) => {
    setFields(next);
    const serialized = serializeJsonSchema(next);
    lastEmittedRef.current = JSON.stringify(serialized ?? null);
    onChange(serialized);
  };

  const addField = () => {
    commit([
      ...fields,
      { id: nextId(), name: '', type: 'string', required: false, description: '' },
    ]);
  };

  const updateField = (id: string, patch: Partial<SchemaField>) => {
    commit(fields.map((f) => (f.id === id ? { ...f, ...patch } : f)));
  };

  const removeField = (id: string) => {
    commit(fields.filter((f) => f.id !== id));
  };

  const serialized = serializeJsonSchema(fields);

  return (
    <div className="space-y-2 rounded-lg border border-border bg-muted/30 p-3">
      <div className="flex items-center justify-between">
        <div>
          <Label className="text-xs font-medium">JSON Output Schema</Label>
          <p className="text-xs text-muted-foreground">
            Define typed fields for structured JSON output.
          </p>
        </div>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={addField}
          className="h-7 px-2 text-xs"
        >
          <Plus className="mr-1 h-3.5 w-3.5" />
          Add field
        </Button>
      </div>

      {fields.length > 0 ? (
        <div className="space-y-2">
          {fields.map((field) => (
            <div
              key={field.id}
              className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-background p-2"
            >
              <Input
                value={field.name}
                onChange={(e) => updateField(field.id, { name: e.target.value })}
                placeholder="field_name"
                aria-label="Field name"
                className="h-8 min-w-[120px] flex-1 font-mono text-xs"
              />
              <select
                aria-label="Field type"
                value={field.type}
                onChange={(e) =>
                  updateField(field.id, {
                    type: e.target.value as SchemaFieldType,
                  })
                }
                className={`${NATIVE_SELECT} h-8 w-28 text-xs`}
              >
                <option value="string">string</option>
                <option value="number">number</option>
                <option value="boolean">boolean</option>
                <option value="array">array</option>
                <option value="object">object</option>
              </select>
              <label className="flex items-center gap-1.5 text-xs text-muted-foreground">
                <input
                  type="checkbox"
                  aria-label="Required"
                  checked={field.required}
                  onChange={(e) =>
                    updateField(field.id, { required: e.target.checked })
                  }
                />
                Req
              </label>
              <Input
                value={field.description ?? ''}
                onChange={(e) =>
                  updateField(field.id, { description: e.target.value })
                }
                placeholder="Description (optional)"
                aria-label="Field description"
                className="h-8 min-w-[140px] flex-1 text-xs"
              />
              <Button
                type="button"
                size="icon"
                variant="ghost"
                aria-label="Remove field"
                onClick={() => removeField(field.id)}
                className="h-7 w-7 text-muted-foreground hover:text-destructive"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          ))}
        </div>
      ) : null}

      {serialized ? (
        <pre className="max-h-32 overflow-auto rounded bg-muted p-2 font-mono text-xs text-muted-foreground">
          {JSON.stringify(serialized, null, 2)}
        </pre>
      ) : null}
    </div>
  );
}
