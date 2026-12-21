import { expect, test } from 'vitest';
import { limitMessage } from './limits';

test('limit messages name the plan cap and point to Settings, Usage', () => {
  expect(limitMessage('limit_workbooks', 3)).toBe(
    'This workspace has 3 workbooks, the most its plan allows. Upgrade in Settings, Usage.'
  );
  expect(limitMessage('limit_rows', 1000)).toBe(
    'A workbook on this plan holds up to 1,000 rows. Upgrade in Settings, Usage.'
  );
  expect(limitMessage('limit_columns', 100)).toBe(
    'A table holds up to 100 columns.'
  );
});
