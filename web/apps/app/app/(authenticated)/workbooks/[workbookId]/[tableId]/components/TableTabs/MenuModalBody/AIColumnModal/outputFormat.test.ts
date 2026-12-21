import { expect, test } from 'vitest';
import { extractJsonSchemaFromOutputFormat } from './outputFormat';

test('reopens saved text AI column with empty object outputColumnFormat as text', () => {
  expect(extractJsonSchemaFromOutputFormat({}, 'text')).toEqual({
    format: 'text',
    jsonSchema: null,
  });
  expect(extractJsonSchemaFromOutputFormat('{}', 'text')).toEqual({
    format: 'text',
    jsonSchema: null,
  });
  expect(extractJsonSchemaFromOutputFormat(undefined, 'text')).toEqual({
    format: 'text',
    jsonSchema: null,
  });
  expect(extractJsonSchemaFromOutputFormat(null, 'text')).toEqual({
    format: 'text',
    jsonSchema: null,
  });
});

test('preserves json format when outputType is json or schema is present', () => {
  expect(extractJsonSchemaFromOutputFormat({}, 'json')).toEqual({
    format: 'json',
    jsonSchema: null,
  });
  expect(
    extractJsonSchemaFromOutputFormat(
      {
        response_format: {
          type: 'json_schema',
          json_schema: {
            name: 'test',
            schema: { type: 'object', properties: { a: { type: 'string' } } },
          },
        },
      },
      'json'
    )
  ).toEqual({
    format: 'json',
    jsonSchema: { type: 'object', properties: { a: { type: 'string' } } },
  });
});
