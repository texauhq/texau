import { describe, expect, it } from 'vitest';
import { checkCsvParity, mapClayConfigToTexAu } from './clay-importer';

describe('mapClayConfigToTexAu', () => {
  it('maps Clay columns to CreateColumnRequest-compatible schemas and reports warnings', () => {
    const result = mapClayConfigToTexAu({
      tableName: 'Outbound Leads',
      columns: [
        { name: 'Full Name', type: 'text' },
        { name: 'Company Domain', type: 'domain' },
        { name: 'Work Email', type: 'waterfall_email' },
        {
          name: 'AI Research',
          type: 'claygent',
          prompt: 'Research {{Company Domain}}',
        },
        {
          name: 'Greeting',
          type: 'formula',
          formula: '"Hello " + {{Full Name}}',
        },
        { name: 'Sync Attio', type: 'attio_assert_record' },
        { name: 'Legacy Plugin', type: 'unknown_widget' },
      ],
    });

    expect(result.tableName).toBe('Outbound Leads');
    expect(result.columns).toHaveLength(7);
    expect(result.columns[0]).toMatchObject({
      columnName: 'full_name',
      columnType: 'static',
      dataType: 'text',
      dataSemanticType: 'text',
    });
    expect(result.columns[2]).toMatchObject({
      columnType: 'processor',
      dataType: 'text',
      processorConfig: {
        type: 'waterfall',
        waterfall: { targetType: 'work_email' },
      },
    });
    expect(result.columns[3].processorConfig?.prompt_config).toMatchObject({
      user_prompt: 'Research {{company_domain}}',
      output_type: 'text',
    });
    expect(result.columns[4].derivedConfig?.formula).toContain('{{full_name}}');
    expect(result.columns[5]).toMatchObject({
      columnType: 'out',
      actionKey: 'attio-assert-record',
    });
    expect(result.mappedCount).toBe(6);
    expect(result.unmappedCount).toBe(1);
    expect(result.warnings).toHaveLength(1);
  });
});

describe('checkCsvParity', () => {
  it('computes column and row parity with key matching, sample diffs, and missing key error', () => {
    const sourceCsv = [
      'email,full_name,company',
      'alice@acme.com,Alice Smith,Acme',
      'bob@beta.io,Bob Jones,Beta',
    ].join('\n');

    const targetCsv = [
      'Email,full_name,company,extra',
      'alice@acme.com,Alice Smith,Acme,1',
      'bob@beta.io,Bob J.,Beta,2',
      ',Empty,None,3',
    ].join('\n');

    const report = checkCsvParity(sourceCsv, targetCsv, {
      keyColumn: 'email',
      caseInsensitive: true,
      trimWhitespace: true,
    });

    expect(report.sourceRowCount).toBe(2);
    expect(report.targetRowCount).toBe(3);
    expect(report.matchedColumns).toEqual(['email', 'full_name', 'company']);
    expect(report.extraInTarget).toEqual(['extra']);
    expect(report.matchedRows).toBe(1);
    expect(report.mismatchedRows).toBe(1);
    expect(report.extraRowsInTarget).toBe(1);
    expect(report.sampleDiffs).toHaveLength(1);
    expect(report.sampleDiffs[0]).toMatchObject({
      rowKey: 'bob@beta.io',
      columnName: 'full_name',
      sourceValue: 'Bob Jones',
      targetValue: 'Bob J.',
    });

    expect(() =>
      checkCsvParity(sourceCsv, targetCsv, {
        keyColumn: 'missing_col',
      })
    ).toThrow(/missing_col/);
  });
});
