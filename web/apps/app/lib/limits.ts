const count = new Intl.NumberFormat('en-US');

export type LimitCode = 'limit_workbooks' | 'limit_rows' | 'limit_columns';

export function limitMessage(code: LimitCode, limit: number): string {
  const amount = count.format(limit);
  if (code === 'limit_workbooks') {
    return `This workspace has ${amount} workbooks, the most its plan allows. Upgrade in Settings, Usage.`;
  }
  if (code === 'limit_rows') {
    return `A workbook on this plan holds up to ${amount} rows. Upgrade in Settings, Usage.`;
  }
  return `A table holds up to ${amount} columns.`;
}
