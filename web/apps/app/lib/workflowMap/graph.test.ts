import { describe, expect, it } from 'vitest';
import type { TableColumn } from '@/services/types';
import { buildWorkflowGraph } from './graph';

const table = '10000000-0000-4000-8000-000000000001';
const foreignTable = '10000000-0000-4000-8000-000000000002';
const email = '20000000-0000-4000-8000-000000000001';
const linkedin = '20000000-0000-4000-8000-000000000002';
const verification = '20000000-0000-4000-8000-000000000003';
const profile = '20000000-0000-4000-8000-000000000004';
const child = '20000000-0000-4000-8000-000000000005';
const missing = '20000000-0000-4000-8000-000000000006';

function column(id: string, name: string, overrides: Partial<TableColumn> = {}): TableColumn {
  return {
    id,
    name,
    type: 'static',
    description: null,
    createdAt: '2026-12-16T00:00:00Z',
    updatedAt: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function processor(id: string, name: string, processorConfig: object): TableColumn {
  return column(id, name, { type: 'processor', processorConfig });
}

describe('buildWorkflowGraph', () => {
  it('keeps the destinations of the inbound template’s Work Email and LinkedIn mappings', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      processor(linkedin, 'LinkedIn Profile URL', { input_mapping: { email } }),
      processor(verification, 'Email Verification', { input_mapping: { email } }),
      processor(profile, 'Profile Enrichment', {
        input_mapping: { profile_linkedin_url: '{{' + linkedin + '?}}' },
        input_schema: JSON.stringify([{ name: 'profile_linkedin_url', displayName: 'LinkedIn profile URL' }]),
      }),
    ], table);

    expect(graph.mappings.filter(m => m.sourceId === email).map(m => m.key)).toEqual(['email', 'email']);
    expect(graph.mappings).toContainEqual({
      sourceId: linkedin,
      targetId: profile,
      key: 'profile_linkedin_url',
      label: 'LinkedIn profile URL',
      reason: 'input',
    });
  });

  it('keeps distinct fields and a nested condition while deduplicating repeated references', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      processor(verification, 'Email Verification', {
        input_mapping: {
          first: '{{' + email + '}} {{' + email + '?}}',
          second: { tableInstanceId: table, columnId: email },
        },
        run_settings: {
          depends_on: [email],
          run_conditions: JSON.stringify({
            groups: [{ conditions: [{ columnId: email, operator: 'isNotEmpty', value: missing }] }],
          }),
        },
      }),
    ], table);

    expect(graph.mappings.map(m => m.reason).sort()).toEqual(['condition', 'input', 'input']);
    expect(graph.diagnostics).toEqual([]);
  });

  it('distinguishes confirmed missing, external and redacted references', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email', { isVisible: false }),
      processor(profile, 'Profile Enrichment', {
        source: 'system',
        input_mapping: {
          missing,
          external: { tableInstanceId: foreignTable, columnId: email },
          available: email,
          literal: 'private-sentinel',
        },
      }),
      processor(verification, 'Email Verification', {}),
    ], table);

    expect(graph.diagnostics).toEqual(expect.arrayContaining([
      { targetId: profile, key: 'missing', kind: 'missing' },
      { targetId: profile, key: 'external', kind: 'external' },
      { targetId: profile, key: 'user_prompt', kind: 'unavailable' },
    ]));
    expect(graph.diagnostics.map(d => d.kind).sort()).toEqual(['external', 'missing', 'unavailable']);
    expect(graph.mappings).toHaveLength(1);
    expect(JSON.stringify(graph)).not.toContain('private-sentinel');
    expect(JSON.stringify(graph)).not.toContain(foreignTable);
  });

  it('ignores literal input values, direct select choices and reverse triggers', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      processor(verification, 'Email Verification', {
        input_schema: [
          { name: 'option', type: 'select' },
          { name: 'dynamic', type: 'dynamic_select' },
          { name: 'direct', input_type: 'direct' },
        ],
        input_mapping: {
          option: email,
          dynamic: '{{' + email + '}}',
          direct: missing,
          query: 'private-sentinel ' + email,
          unknown: '{{Work Email}}',
        },
        run_settings: { trigger_columns: [email] },
      }),
      column(profile, 'Source', {
        type: 'datasource',
        datasourceConfig: { input_mapping: { query: email, text: '{{' + email + '}}' } },
      }),
    ], table);

    expect(graph.mappings).toEqual([]);
    expect(graph.diagnostics).toEqual([]);
    expect(JSON.stringify(graph)).not.toContain('private-sentinel');
  });

  it('resolves exact loaded column IDs in non-select direct processor inputs', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      processor(verification, 'Email Verification', {
        input_schema: [
          { name: 'email', input_type: 'direct', type: 'string' },
          { name: 'literal', input_type: 'direct', type: 'string' },
        ],
        input_mapping: { email, literal: missing },
      }),
    ], table);

    expect(graph.mappings).toEqual([
      { sourceId: email, targetId: verification, key: 'email', label: 'email', reason: 'input' },
    ]);
    expect(graph.diagnostics).toEqual([]);
  });

  it.each(['object', 'JSON text'])(
    'keeps separate HTTP fields in a body stored as %s',
    (encoding) => {
      const body = {
        'private-sentinel-first': '{{' + email + '}}',
        'private-sentinel-second': { nested: '{{' + email + '}}' },
      };
      const graph = buildWorkflowGraph([
        column(email, 'Work Email'),
        processor(verification, 'Validate Email', {
          http_endpoint: {
            body: encoding === 'object' ? body : JSON.stringify(body),
            headers: { 'private-sentinel-header': '{{' + email + '}}' },
          },
        }),
      ], table);

      expect(graph.mappings.filter(m => m.sourceId === email).map(m => m.key)).toEqual([
        'http_headers',
        'http_body',
        'http_body.2',
      ]);
      expect(JSON.stringify(graph)).not.toContain('private-sentinel');
    },
  );

  it.each(['object', 'JSON text'])(
    'traces templated JSON property names in an HTTP body stored as %s',
    (encoding) => {
      const field = 'private-sentinel-{{' + email + '}}';
      const body = { [field]: 'private-sentinel' };
      const graph = buildWorkflowGraph([
        column(email, 'Work Email'),
        processor(verification, 'Validate Email', {
          http_endpoint: {
            body: encoding === 'object' ? body : JSON.stringify(body),
            headers: { [field]: 'literal header value' },
          },
        }),
      ], table);

      expect(graph.mappings).toEqual([
        { sourceId: email, targetId: verification, key: 'http_body', label: 'HTTP body', reason: 'http' },
      ]);
      expect(JSON.stringify(graph)).not.toContain('private-sentinel');
    },
  );

  it.each([
    ['formula', 'formula', {
      derivedConfig: { formula: 'CONCAT("private-sentinel", {{' + email + '}})' },
    }],
    ['prompt', 'user_prompt', {
      processorConfig: { prompt_config: { user_prompt: 'private-sentinel {{' + email + '?}}' } },
    }],
    ['http', 'http_body', {
      processorConfig: { http_endpoint: {
        body: { 'private-sentinel': [{ nested: '{{' + email + '}}' }] },
        url: 'https://private-sentinel.example',
        headers: { Authorization: 'private-sentinel' },
        curl_command: '{{' + missing + '}}',
      } },
    }],
    ['write', 'write_to_table', {
      outConfig: { write_to_table: {
        targetTableId: foreignTable,
        columnMappings: { [child]: email, [profile]: 'private-sentinel' },
      } },
    }],
    ['dependency', 'depends_on', {
      derivedConfig: { run_settings: { depends_on: [email, email] } },
    }],
    ['input', 'query', {
      processorConfig: {
        input_schema: [{ name: 'query', type: 'string', input_type: 'direct' }],
        input_mapping: { query: 'private-sentinel {{' + email + '?}}' },
      },
    }],
  ])('reads supported %s fields without retaining their values', (reason, key, overrides) => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      column(verification, 'Destination', overrides),
    ], table);

    expect(graph.mappings).toHaveLength(1);
    expect(graph.mappings[0]?.reason).toBe(reason);
    expect(graph.mappings[0]).toMatchObject({ sourceId: email, targetId: verification, key });
    expect(graph.diagnostics).toEqual([]);
    expect(JSON.stringify(graph)).not.toContain('private-sentinel');
  });

  it('keeps distinct write destinations and labels fields available in the current table', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      column(profile, 'Copied Email'),
      column(child, 'Search Email'),
      column(verification, 'Write Email', {
        type: 'out',
        outConfig: { write_to_table: {
          targetTableId: table,
          columnMappings: { [profile]: email, [child]: email },
        } },
      }),
    ], table);

    expect(graph.mappings.map(({ key, label }) => ({ key, label }))).toEqual([
      { key: profile, label: 'Copied Email' },
      { key: child, label: 'Search Email' },
    ]);
  });

  it('retains distinct dotted source paths in formulas', () => {
    const graph = buildWorkflowGraph([
      column(profile, 'Profile Enrichment'),
      column(verification, 'Formula', {
        columnType: 'derived',
        derivedConfig: {
          formula: 'CONCAT({{' + profile + '}}.result.email, "private-sentinel", {{' +
            profile + '}}.result.status, {{' + profile + '}}.result.email)',
        },
      }),
    ], table);

    expect(graph.mappings.map(m => m.sourcePath)).toEqual(['result.email', 'result.status']);
    expect(JSON.stringify(graph)).not.toContain('private-sentinel');
  });

  it('groups live waterfall providers by shared group ID when parent IDs are absent', () => {
    const graph = buildWorkflowGraph([
      column(child, 'Provider', { columnType: 'processor', waterfallGroupId: 'live-group' }),
      column(profile, 'Profile Enrichment', { columnType: 'derived', waterfallGroupId: 'live-group' }),
      column(verification, 'Email Verification', { columnType: 'processor', waterfallGroupId: 'other-group' }),
    ], table);

    expect(graph.groups).toEqual([{ parentId: profile, memberIds: [child], kind: 'waterfall' }]);
    expect(graph.mappings).toEqual([]);
  });

  it('groups a datasource with an explicit waterfall parent as a provider', () => {
    const waterfallGroupId = 'live-group';
    const graph = buildWorkflowGraph([
      column(profile, 'Profile Enrichment', { columnType: 'derived', waterfallGroupId }),
      column(child, 'Profile lookup', { columnType: 'datasource', parentColumnId: profile, waterfallGroupId }),
    ], table);

    expect(graph.groups).toEqual([{ parentId: profile, memberIds: [child], kind: 'waterfall' }]);
    expect(graph.mappings).toEqual([]);
  });

  it('distinguishes generated waterfall outputs from providers and keeps nested output ownership', () => {
    const waterfallGroupId = 'live-group';
    const graph = buildWorkflowGraph([
      column(profile, 'Profile Enrichment', { columnType: 'derived', waterfallGroupId }),
      column(verification, 'Provider', { columnType: 'processor', parentColumnId: profile, waterfallGroupId }),
      column(child, 'Profile Email', { parentColumnId: profile, waterfallGroupId }),
      column(email, 'Provider Output', { parentColumnId: verification, waterfallGroupId }),
    ], table);

    expect(graph.groups).toEqual([
      { parentId: profile, memberIds: [verification], kind: 'waterfall' },
      { parentId: profile, memberIds: [child], kind: 'outputs' },
      { parentId: verification, memberIds: [email], kind: 'outputs' },
    ]);
  });

  it('traces legacy run-condition expressions and keeps their text private', () => {
    const graph = buildWorkflowGraph([
      column(email, 'Work Email'),
      processor(verification, 'Email Verification', {
        run_settings: {
          depends_on: [email],
          run_conditions: '{{' + email + '}} != "private-sentinel"',
        },
      }),
    ], table);

    expect(graph.mappings).toEqual([
      { sourceId: email, targetId: verification, key: 'run_conditions', label: 'Condition', reason: 'condition' },
    ]);
    expect(JSON.stringify(graph)).not.toContain('private-sentinel');
  });

  it.each([
    ['outputs', {}, {}],
    ['waterfall', { waterfallGroupId: 'group-id' }, { columnType: 'processor', waterfallGroup: { id: 'group-id' } }],
  ])('keeps exact child IDs in %s groups without creating input mappings', (kind, parent, member) => {
    const graph = buildWorkflowGraph([
      column(profile, 'Profile Enrichment', { columnOrder: 3, ...parent }),
      column(child, 'Profile Enrichment', { parentColumnId: profile, columnOrder: 4, ...member }),
    ], table);

    expect(graph.groups[0]?.memberIds).toEqual([child]);
    expect(graph.groups[0]).toMatchObject({ parentId: profile, kind });
    expect(graph.nodes.map(node => node.id)).toEqual([profile, child]);
    expect(graph.mappings).toEqual([]);
  });
});
