import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import {
  JsonSchemaBuilder,
  parseJsonSchema,
  serializeJsonSchema,
  type SchemaField,
} from './JsonSchemaBuilder';

afterEach(() => {
  cleanup();
});

test('serializeJsonSchema produces valid JSON Schema and skips blank names', () => {
  const fields: SchemaField[] = [
    {
      id: '1',
      name: 'company_size',
      type: 'number',
      required: true,
      description: 'Headcount',
    },
    { id: '2', name: 'is_b2b', type: 'boolean', required: false },
    { id: '3', name: '   ', type: 'string', required: true },
  ];

  expect(serializeJsonSchema(fields)).toEqual({
    type: 'object',
    properties: {
      company_size: { type: 'number', description: 'Headcount' },
      is_b2b: { type: 'boolean' },
    },
    required: ['company_size'],
    additionalProperties: false,
  });
});

test('parseJsonSchema round-trips serialized schema fields', () => {
  const schema = {
    type: 'object',
    properties: {
      summary: { type: 'string', description: 'Short summary' },
      tags: { type: 'array' },
    },
    required: ['summary'],
  };

  const fields = parseJsonSchema(schema);
  expect(fields).toHaveLength(2);
  expect(fields[0]).toMatchObject({
    name: 'summary',
    type: 'string',
    required: true,
    description: 'Short summary',
  });
  expect(fields[1]).toMatchObject({
    name: 'tags',
    type: 'array',
    required: false,
  });
});

test('JsonSchemaBuilder adds, edits, and removes typed fields', () => {
  const onChange = vi.fn();
  render(<JsonSchemaBuilder value={null} onChange={onChange} />);

  fireEvent.click(screen.getByRole('button', { name: /Add field/i }));

  const nameInput = screen.getByPlaceholderText('field_name');
  fireEvent.change(nameInput, { target: { value: 'industry' } });

  const typeSelect = screen.getByLabelText('Field type');
  fireEvent.change(typeSelect, { target: { value: 'string' } });

  const requiredCheckbox = screen.getByLabelText('Required');
  fireEvent.click(requiredCheckbox);

  expect(onChange).toHaveBeenLastCalledWith({
    type: 'object',
    properties: {
      industry: { type: 'string' },
    },
    required: ['industry'],
    additionalProperties: false,
  });

  fireEvent.click(screen.getByRole('button', { name: /Remove field/i }));
  expect(onChange).toHaveBeenLastCalledWith(null);
});


test('JsonSchemaBuilder syncs fields when value prop resets to null or swaps schema', () => {
  const onChange = vi.fn();
  const { rerender } = render(
    <JsonSchemaBuilder
      value={{
        type: 'object',
        properties: { email: { type: 'string' } },
        required: ['email'],
      }}
      onChange={onChange}
    />
  );

  expect((screen.getByPlaceholderText('field_name') as HTMLInputElement).value).toBe('email');

  rerender(
    <JsonSchemaBuilder
      value={{
        type: 'object',
        properties: { domain: { type: 'string' } },
        required: [],
      }}
      onChange={onChange}
    />
  );
  expect((screen.getByPlaceholderText('field_name') as HTMLInputElement).value).toBe('domain');

  rerender(<JsonSchemaBuilder value={null} onChange={onChange} />);
  expect(screen.queryByPlaceholderText('field_name')).toBeNull();
});
