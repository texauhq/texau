import { expect, test } from '@playwright/test';
import {
  Bin,
  addEchoColumn,
  addTextColumn,
  api,
  body,
  columnIdOf,
  createTable,
  createWorkbook,
  getRows,
  seedColumn,
  uniqueName,
} from './helpers';

// The schedulers page has no "Run now" button, so this journey creates a one-off schedule a
// few seconds ahead and waits for the scheduler to fire it.

const bin = new Bin();
test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('UI-SCH-01 a one-off schedule fills the derived cells and its run shows on the Run log', async ({ page }) => {
  test.setTimeout(240_000);
  const { workbookId } = await createWorkbook(page, uniqueName('sched-run'));
  bin.workbook(workbookId);
  const tableName = uniqueName('sched-table');
  const { tableId } = await createTable(page, workbookId, tableName, { blank: true });
  const source = await addTextColumn(page, tableId, 'Name');
  await addEchoColumn(page, tableId, source, undefined, 'Echo');
  await seedColumn(page, tableId, source, ['a', 'b']);

  const http = api(page.request);
  const name = uniqueName('sched');
  const job = await body<{ id: string }>(
    await http.post(`/workspaces/${http.workspaceId}/schedules`, {
      name,
      tableInstanceId: tableId,
      mode: 'once',
      scheduledAt: new Date(Date.now() + 20_000).toISOString(),
      userTimezone: 'UTC',
    })
  );
  bin.also((h) => h.del(`/workspaces/${h.workspaceId}/schedules/${job.id}`));

  const echo = await columnIdOf(page, tableId, 'Echo');
  await expect
    .poll(async () => (await getRows(page, tableId)).rows.filter((r: any) => r[echo]?.value).length, {
      timeout: 180_000,
    })
    .toBe(2);

  await page.goto('/runs');
  await page.getByRole('combobox', { name: 'Filter by table' }).click();
  await page.getByRole('option', { name: tableName, exact: true }).click();
  const run = page.getByRole('region', { name: 'Runs' }).getByRole('row').filter({ hasText: tableName });
  await expect(run).toHaveCount(1, { timeout: 60_000 });
  await expect(run.getByRole('cell').nth(4)).toContainText('Completed', { timeout: 60_000 });
  await expect(run.getByRole('cell').nth(5)).toHaveText('2');

  await page.goto('/schedulers');
  await expect(page.getByRole('region', { name: 'All schedules' }).getByText(name)).toBeVisible();
});

test('[QA02] numeric row selection agrees across grid, CSV, run and scheduled execution', async ({ page }) => {
  test.setTimeout(240_000);
  const { workbookId } = await createWorkbook(page, uniqueName('numeric-schedule'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, uniqueName('numeric-filter'), { blank: true });
  const employeeId = await addTextColumn(page, tableId, 'Employees', 'number');
  const labelId = await addTextColumn(page, tableId, 'Case');
  const manual = await addEchoColumn(page, tableId, labelId, undefined, 'Manual');
  const scheduled = await addEchoColumn(page, tableId, labelId, undefined, 'Scheduled');
  const noMatch = await addEchoColumn(page, tableId, labelId, undefined, 'No match');
  const fixture = await seedColumn(page, tableId, labelId, ['a', 'b', 'c', 'd', 'e']);
  await seedColumn(page, tableId, employeeId, [150, 20, 5000, 100, null]);
  const expected = [fixture[0].id, fixture[2].id].sort();
  const http = api(page.request);
  const table = `/tables/${tableId}`;
  const filter = (value: string) => ({
    advancedFilter: {
      operator: 'and',
      groups: [{ operator: 'or', conditions: [{ columnId: employeeId, operator: 'greater_than', value }] }],
    },
  });
  const saved = await body<{ advancedFilter: ReturnType<typeof filter>['advancedFilter'] }>(
    await http.post(`${table}/views`, { name: 'Large teams', ...filter('100') }),
  );
  expect(saved.advancedFilter).toEqual(filter('100').advancedFilter);
  const savedFilter = { advancedFilter: saved.advancedFilter };
  const gridQuery = `page=1&limit=100&filter=${encodeURIComponent(JSON.stringify(savedFilter))}`;
  expect((await getRows(page, tableId, gridQuery)).rows.map(({ id }) => id).sort()).toEqual(expected);

  const csv = await body<{ id: string }>(await http.post(`${table}/export`, {
    columnIds: [labelId], filter: savedFilter,
  }));
  let downloadUrl: string | undefined;
  await expect.poll(async () => {
    ({ downloadUrl } = await body<{ downloadUrl?: string }>(await http.get(`/exports/${csv.id}`)));
    return Boolean(downloadUrl);
  }, { timeout: 60_000 }).toBe(true);
  const file = await page.request.get(downloadUrl!);
  expect(file.ok()).toBe(true);
  expect((await file.text()).trim().split(/\r?\n/).slice(1).sort()).toEqual(['a', 'c']);

  const me = await body<{ Workspace: { id: string; orgId: string }[] }>(await http.get('/users/me'));
  const organizationId = me.Workspace.find((workspace) => workspace.id === http.workspaceId)?.orgId;
  expect(organizationId).toBeTruthy();
  const target = { targetType: 'column', columnIds: [manual], selection: { mode: 'all', filter: savedFilter } };
  const estimate = await body<{ willRun: number }>(await http.post(`${table}/run-estimate`, target));
  expect(estimate.willRun).toBe(2);
  await body(await http.post(`${table}/run`, { ...target, organizationId, jobType: 'manual' }));

  const results = async () => {
    const { rows } = await getRows(page, tableId);
    const matching = (column: string) => rows.filter((row) => row[column]?.value).map(({ id }) => id).sort();
    return { manual: matching(manual), scheduled: matching(scheduled), noMatch: matching(noMatch) };
  };
  await expect.poll(results, { timeout: 60_000 }).toEqual({ manual: expected, scheduled: [], noMatch: [] });

  const schedules = `/workspaces/${http.workspaceId}/schedules`;
  async function schedule(column: string, value: string) {
    const job = await body<{ id: string }>(await http.post(schedules, {
      name: uniqueName('numeric-tick'),
      tableInstanceId: tableId,
      mode: 'once',
      scheduledAt: new Date(Date.now() + 15_000).toISOString(),
      userTimezone: 'UTC',
      filter: { ...filter(value), targetType: 'column', columnIds: [column] },
    }));
    bin.also((h) => h.del(`${schedules}/${job.id}`));
    return job.id;
  }

  const scheduledId = await schedule(scheduled, '100');
  const status = (id: string) => http.get(`${schedules}/${id}`).then(
    body<{ executionCount: number; lastExecutionStatus: string; lastExecutedJobId?: string }>,
  );
  await expect.poll(results, { timeout: 120_000 }).toEqual({ manual: expected, scheduled: expected, noMatch: [] });
  await expect.poll(async () => (await status(scheduledId)).lastExecutedJobId).toBeTruthy();
  const emptyId = await schedule(noMatch, '10000');
  await expect.poll(async () => (await status(emptyId)).executionCount, { timeout: 90_000 }).toBe(1);
  expect(await status(emptyId)).toMatchObject({ lastExecutionStatus: 'completed' });
  expect((await status(emptyId)).lastExecutedJobId).toBeFalsy();
  expect(await results()).toEqual({ manual: expected, scheduled: expected, noMatch: [] });
});
