import { expect, test } from 'vitest';
import { evaluateFormulaPreview } from './formulaPreview';

const cols = [
  { id: 'c_first', displayName: 'First Name' },
  { id: 'c_email', displayName: 'Email' },
  { id: 'c_score', displayName: 'Score' },
] as const;

test('evaluateFormulaPreview resolves column references and evaluates common expressions', () => {
  const sample = {
    c_first: 'Ada',
    c_email: 'ada@richapi.ai',
    c_score: 21,
  };

  expect(
    evaluateFormulaPreview('"Hello, " + {{c_first}}', [...cols], sample)
  ).toEqual({
    preview: 'Hello, Ada',
    resolvedFormula: '"Hello, " + "Ada"',
    hasSample: true,
  });

  expect(
    evaluateFormulaPreview('DOMAIN({{Email}})', [...cols], sample).preview
  ).toBe('richapi.ai');

  expect(
    evaluateFormulaPreview('UPPER(TRIM({{c_first}}))', [...cols], sample).preview
  ).toBe('ADA');

  expect(
    evaluateFormulaPreview('{{c_score}} * 2 + 1', [...cols], sample).preview
  ).toBe('43');

  expect(
    evaluateFormulaPreview('COALESCE("", {{c_first}}, "fallback")', [...cols], sample)
      .preview
  ).toBe('Ada');
});

test('evaluateFormulaPreview handles missing sample row gracefully', () => {
  const result = evaluateFormulaPreview('LOWER({{Email}})', [...cols], null);
  expect(result.hasSample).toBe(false);
  expect(result.resolvedFormula).toBe('LOWER({{Email}})');
});


test('evaluateFormulaPreview handles compound function calls, optional ? tokens, escaped quotes, and null', () => {
  const sample = {
    c_first: 'ada',
    c_email: null,
  };

  expect(
    evaluateFormulaPreview(
      'UPPER({{c_first?}}) + " \\"pro\\"" + " " + LOWER("TEST")',
      [...cols],
      sample
    ).preview
  ).toBe('ADA "pro" test');

  expect(
    evaluateFormulaPreview('UPPER({{c_email}})', [...cols], sample).preview
  ).toBe('');
});


test('evaluateFormulaPreview labels unrecognized expressions as unavailable', () => {
  const result = evaluateFormulaPreview(
    'REGEX_EXTRACT({{c_first}}, "^a")',
    [...cols],
    { c_first: 'ada' }
  );
  expect(result.preview).toBe('Preview unavailable for this expression');
  expect(result.resolvedFormula).toBe('REGEX_EXTRACT("ada", "^a")');
});

test('[QA06] previews signed arithmetic and flags unsupported expressions', () => {
  const columns = [{ id: 'employees' }];
  const row = { employees: 150 };
  expect(evaluateFormulaPreview('{{employees}}* -1', columns, row).preview).toBe('-150');
  expect(evaluateFormulaPreview('({{employees}} + 2) * (-1)', columns, row).preview).toBe('-152');
  expect(evaluateFormulaPreview('{{employees}} / -2', columns, row).preview).toBe('-75');
  expect(evaluateFormulaPreview('8 / 2 * -3', columns, row).preview).toBe('-12');
  expect(evaluateFormulaPreview('8 * -3 / 2', columns, row).preview).toBe('-12');
  expect(evaluateFormulaPreview('ID-{{employees}}', columns, row).preview).toBe('ID-150');
  expect(evaluateFormulaPreview('CONCAT("ID-", {{employees}})', columns, row).preview).toBe('ID-150');
  expect(evaluateFormulaPreview('CONCAT("A * -B ", {{employees}})', columns, row).preview).toBe('A * -B 150');
  expect(evaluateFormulaPreview('{{employees}} *', columns, row).preview).toBe('Preview unavailable for this expression');
});

test('[QA06] uses the flat table data response for the formula sample row', () => {
  const columns = [{ id: 'column-uuid', displayName: 'Employees' }];
  const row = { id: 'row-uuid', 'column-uuid': { value: 150, status: 'idle' } };
  expect(evaluateFormulaPreview('{{column-uuid}} * -1', columns, row)).toEqual({
    preview: '-150',
    resolvedFormula: '150 * -1',
    hasSample: true,
  });
});
