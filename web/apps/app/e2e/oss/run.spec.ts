import { expect, test, type Page } from '@playwright/test';
import { stubRun } from '../fixtures/run';
import {
  Bin,
  addEchoColumn,
  addTextColumn,
  api,
  body,
  createTable,
  createWorkbook,
  getRows,
  openTable,
  seedColumn,
  setCell,
  uniqueName,
} from './helpers';

// The stubbed cases use e2e/fixtures/run.ts: POST /tables/:id/run answers at once and the
// SSE stream reports the job as completed. The estimate call (/run-estimate) is not stubbed, so
// the popover talks to the real backend; the run itself never reaches the workflow service.

const bin = new Bin();
let workbookId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('run')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

/** A table with a text input, two rows and a formula column: the smallest thing the Run button accepts. */
async function runnableTable(page: Page): Promise<string> {
  const { tableId } = await createTable(page, workbookId, `run-${Date.now()}`, { blank: true });
  const sourceId = await addTextColumn(page, tableId, 'Source');
  await seedColumn(page, tableId, sourceId, ['one', 'two']);
  await addEchoColumn(page, tableId, sourceId);
  return tableId;
}

async function startRun(page: Page, rowCount?: number): Promise<void> {
  await page.getByRole('button', { name: /^Run( |$)/ }).first().click();
  // The popover (Radix PopoverContent, role="dialog") repeats the toolbar label on its start
  // button, so the match is scoped to the dialog. While the estimate loads, that button reads
  // "Checking the run" and is disabled (RunPopover.tsx:115,243), so this also waits it out.
  const start = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?[\d,]+ rows?$/ });
  await expect(start).toBeEnabled({ timeout: 30_000 });
  if (rowCount !== undefined) {
    await expect(start).toHaveText(new RegExp(` ${rowCount} rows?$`));
  }
  await start.click();
}

async function stuckCells(page: Page): Promise<number> {
  return page.locator('.ag-cell').evaluateAll(
    (cells) =>
      cells.filter((c) => {
        const text = c.textContent?.trim();
        // CellStatusBadge renders "Processing", "Queued" or "Running" (cell-status-badge.tsx).
        return text !== undefined && /^(processing|queued|running)$/i.test(text);
      }).length
  );
}

test('UI-tbl-20 run a column posts the run and settles back to idle', async ({ page }) => {
  await stubRun(page);
  const tableId = await runnableTable(page);
  await openTable(page, workbookId, tableId);

  const posted = page.waitForRequest(
    (req) => req.method() === 'POST' && new RegExp(`/tables/${tableId}/run/?$`).test(new URL(req.url()).pathname)
  );
  await startRun(page);
  expect((await posted).postDataJSON()).toBeTruthy();

  // The stubbed stream says the job completed: the toolbar shows its idle label ("Run 2
  // rows"), not the in-flight "Running" one (SearchFilterToolbar.tsx:712, runningLabel).
  // Scoped to the page body: the popover's own start button is still in the DOM while it closes.
  await expect(page.locator('#main-content').getByRole('button', { name: /^Run 2 rows$/ })).toBeVisible();
  expect(await stuckCells(page)).toBe(0);
});

test('UI-tbl-22 a reload right after starting a run leaves no processing cell', async ({ page }) => {
  await stubRun(page);
  const tableId = await runnableTable(page);
  await openTable(page, workbookId, tableId);

  await startRun(page);
  await page.reload();
  await expect(page.locator('.ag-root')).toBeVisible();
  // Scoped to the page body: the popover's own start button is still in the DOM while it closes.
  await expect(page.locator('#main-content').getByRole('button', { name: /^Run 2 rows$/ })).toBeVisible();

  // Both rows have rendered, so the cells are there to inspect.
  await expect(page.locator('.ag-center-cols-container .ag-row')).toHaveCount(2);
  expect(await stuckCells(page)).toBe(0);
});

test('[QA10] rerunning a formula from the column menu saves the changed result', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, uniqueName('formula-rerun'), { blank: true });
  const input = await addTextColumn(page, tableId, 'Source');
  const [row] = await seedColumn(page, tableId, input, ['before']);
  const formula = await addEchoColumn(page, tableId, input);
  const storedValue = async () => (await getRows(page, tableId)).rows.find(({ id }) => id === row.id)?.[formula]?.value;

  await openTable(page, workbookId, tableId);
  await startRun(page);
  await expect.poll(storedValue, { timeout: 60_000 }).toBe('echo-before');
  await setCell(page, tableId, row.id, input, 'after');
  await page.reload();
  await expect(await storedValue()).toBe('echo-before');

  const header = page.locator(`.ag-header-cell[col-id="${formula}"]`);
  await header.getByRole('button', { name: 'Column options' }).click();
  await page.getByRole('button', { name: 'Rerun column', exact: true }).click();
  await expect.poll(storedValue, { timeout: 60_000 }).toBe('echo-after');
});

test('[QA10] confirming a scheduled table run fills 49 rows once', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, uniqueName('confirm-run'), { blank: true });
  const input = await addTextColumn(page, tableId, 'Source');
  const values = Array.from({ length: 50 }, (_, index) => `row-${index}`);
  const rows = await seedColumn(page, tableId, input, values);
  const formula = await addEchoColumn(page, tableId, input);
  const http = api(page.request);
  const table = `/tables/${tableId}`;
  const me = await body<{ Workspace: { id: string; orgId: string }[] }>(await http.get('/users/me'));
  const organizationId = me.Workspace.find(({ id }) => id === http.workspaceId)?.orgId;
  expect(organizationId).toBeTruthy();
  await body(await http.post(`${table}/run`, {
    organizationId, jobType: 'manual', targetType: 'column', columnIds: [formula], rowIds: [rows[0].id],
  }));
  const saved = async () => (await getRows(page, tableId)).rows.flatMap((row) => {
    const value = row[formula]?.value;
    return typeof value === 'string' ? [value] : [];
  }).sort();
  await expect.poll(saved, { timeout: 60_000 }).toEqual(['echo-row-0']);

  const schedules = `/workspaces/${http.workspaceId}/schedules`;
  const schedule = await body<{ id: string }>(await http.post(schedules, {
    name: uniqueName('run-conflict'), tableInstanceId: tableId, mode: 'once',
    scheduledAt: new Date(Date.now() + 86_400_000).toISOString(), userTimezone: 'UTC',
  }));
  bin.also((client) => client.del(`${schedules}/${schedule.id}`));
  const runPosts: unknown[] = [];
  page.on('request', (request) => {
    if (request.method() === 'POST' && new URL(request.url()).pathname.endsWith(`${table}/run`)) {
      runPosts.push(request.postDataJSON());
    }
  });

  await openTable(page, workbookId, tableId);
  await startRun(page, 49);
  const conflict = page.getByRole('alertdialog', { name: 'This table is already scheduled' });
  await conflict.getByRole('button', { name: 'Wait for Schedule' }).click();
  await expect(conflict).toBeHidden();
  expect(runPosts).toHaveLength(0);
  expect(await saved()).toEqual(['echo-row-0']);

  await startRun(page, 49);
  await conflict.getByRole('button', { name: 'Run Now & Cancel Schedule' }).click();
  await expect.poll(saved, { timeout: 60_000 }).toEqual(values.map((value) => `echo-${value}`).sort());
  expect(runPosts).toEqual([expect.objectContaining({ columnIds: [formula], onlyEmpty: true })]);
});


test('[QA10] Ctrl+Enter runs the focused row from the data and play cells', async ({ page }) => {
  await stubRun(page);
  const tableId = await runnableTable(page);
  const { rows } = await getRows(page, tableId);
  const runPosts: unknown[] = [];
  page.on('request', (request) => {
    if (request.method() === 'POST' && new URL(request.url()).pathname.endsWith(`/tables/${tableId}/run`)) {
      runPosts.push(request.postDataJSON());
    }
  });
  await openTable(page, workbookId, tableId);
  const row = page.locator(`.ag-row[row-id="${rows[0].id}"]`);
  for (const [index, cell] of [
    row.locator('.ag-cell').filter({ hasText: 'one' }).first(),
    row.locator('.ag-cell[col-id="rowActions"]'),
  ].entries()) {
    if (index > 0) await openTable(page, workbookId, tableId);
    await cell.click({ position: { x: 4, y: 8 } });
    await cell.focus();
    await expect(cell).toBeFocused();
    await page.keyboard.press('Control+Enter');
    await expect.poll(() => runPosts.length).toBe(index + 1);
    expect(runPosts[index]).toMatchObject({ targetType: 'row', rowIds: [rows[0].id] });
  }
  expect(runPosts).toHaveLength(2);
});


test('[QA11] the grid and run estimate show five rows after deleting five of ten', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, uniqueName('delete-run'), { blank: true });
  const input = await addTextColumn(page, tableId, 'Source');
  await seedColumn(page, tableId, input, Array.from({ length: 10 }, (_, index) => `row-${index}`));
  await addEchoColumn(page, tableId, input);
  await openTable(page, workbookId, tableId);
  const gridRows = page.locator('.ag-center-cols-container .ag-row');
  await expect(gridRows).toHaveCount(10);
  const rowCheckboxes = page.locator('.ag-row .ag-cell[col-id="rowSelect"]').getByRole('checkbox');
  for (let index = 0; index < 5; index++) await rowCheckboxes.nth(index).click();
  await page.getByRole('button', { name: /Delete 5 rows/ }).click();
  const confirm = page.getByRole('alertdialog', { name: 'Delete 5 rows?' });
  await confirm.getByRole('button', { name: 'Delete 5 rows', exact: true }).click();
  await expect(gridRows).toHaveCount(5);
  expect((await getRows(page, tableId)).total).toBe(5);

  await page.getByRole('button', { name: 'Run 5 rows', exact: true }).click();
  const popover = page.getByRole('dialog');
  await expect(popover.getByRole('button', { name: /^Run (.+ on )?5 rows$/ })).toBeEnabled();
  await popover.getByRole('button', { name: 'Cancel' }).click();
});
