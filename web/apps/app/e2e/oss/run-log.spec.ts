import { expect, test } from '@playwright/test';
import {
  Bin,
  addEchoColumn,
  addTextColumn,
  columnIdOf,
  createTable,
  createWorkbook,
  getRows,
  openTable,
  seedColumn,
  uniqueName,
} from './helpers';

const bin = new Bin();
test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('UI-RUN-01 a manual run of a derived column shows on the Run log with its row counts', async ({ page }) => {
  test.setTimeout(150_000);
  const { workbookId } = await createWorkbook(page, uniqueName('runlog'));
  bin.workbook(workbookId);
  const tableName = uniqueName('runlog-table');
  const { tableId } = await createTable(page, workbookId, tableName, { blank: true });
  const source = await addTextColumn(page, tableId, 'Name');
  await addEchoColumn(page, tableId, source, undefined, 'Echo');
  await seedColumn(page, tableId, source, ['a', 'b', 'c']);
  await openTable(page, workbookId, tableId);

  await page.getByRole('button', { name: /^Run( |$)/ }).first().click();
  const start = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?[\d,]+ rows?$/ });
  await expect(start).toBeEnabled({ timeout: 30_000 });
  await start.click();

  const echo = await columnIdOf(page, tableId, 'Echo');
  await expect
    .poll(async () => (await getRows(page, tableId)).rows.filter((r: any) => r[echo]?.value).length, {
      timeout: 90_000,
    })
    .toBe(3);

  await page.goto('/runs');
  await expect(page.getByRole('heading', { name: 'Run log' })).toBeVisible();
  await page.getByRole('combobox', { name: 'Filter by table' }).click();
  await page.getByRole('option', { name: tableName, exact: true }).click();
  const run = page.getByRole('region', { name: 'Runs' }).getByRole('row').filter({ hasText: tableName });
  await expect(run).toHaveCount(1, { timeout: 60_000 });
  await expect(run.getByRole('cell').nth(4)).toContainText('Completed', { timeout: 60_000 });
  await expect(run.getByRole('cell').nth(5)).toHaveText('3');
  await expect(run.getByRole('cell').nth(8)).toHaveText('0');
  await expect(run).toContainText('Echo');
  // Self-host has billing off, so there is no credits column.
  await expect(page.getByRole('columnheader', { name: 'Credits' })).toHaveCount(0);
  // The table name links back to the table.
  await run.getByRole('link', { name: new RegExp(tableName) }).click();
  await expect(page).toHaveURL(new RegExp(tableId));
});

test('[QA30] the run log keeps tables with the same name separate by workbook', async ({ page }) => {
  const cases: Array<{ workbook: string; tableId: string }> = [];
  for (const suffix of ['first', 'second']) {
    const workbook = uniqueName(suffix);
    const { workbookId } = await createWorkbook(page, workbook);
    bin.workbook(workbookId);
    const { tableId } = await createTable(page, workbookId, 'Leads', { blank: true });
    const input = await addTextColumn(page, tableId, 'Name');
    const output = await addEchoColumn(page, tableId, input);
    await seedColumn(page, tableId, input, [suffix]);
    await openTable(page, workbookId, tableId);
    await page.locator('[data-tour="run-table-btn"]').click();
    const run = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?1 row$/ });
    await expect(run).toBeEnabled();
    await run.click();
    await expect.poll(async () => (await getRows(page, tableId)).rows[0]?.[output]?.value).toBe(`echo-${suffix}`);
    cases.push({ workbook, tableId });
  }

  await page.goto('/runs');
  const filter = page.getByRole('combobox', { name: 'Filter by table' });
  const links = cases.map(({ tableId }) =>
    page.getByRole('region', { name: 'Runs' }).locator(`a[href="/workbooks/open/${tableId}"]`)
  );
  for (const link of links) await expect(link).toHaveCount(1);

  await filter.click();
  await page.getByRole('group', { name: cases[1].workbook }).getByRole('option', { name: 'Leads', exact: true }).click();
  await expect(filter).toContainText(cases[1].workbook);
  await expect(links[0]).toHaveCount(0);
  await expect(links[1]).toHaveCount(1);

  await filter.click();
  await page.getByRole('option', { name: 'All tables', exact: true }).click();
  for (const link of links) await expect(link).toHaveCount(1);
});
