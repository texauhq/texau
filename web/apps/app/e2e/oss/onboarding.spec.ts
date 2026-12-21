import { expect, test, type Page } from '@playwright/test';
import { Bin, api, body, getColumns, getRows, savedSession } from './helpers';

// Run serially: both onboarding cards call createStarterWorkbook ("Untitled workbook"),
// avoiding concurrent POST /workbooks name collisions on the shared workspace.
test.describe.configure({ mode: 'serial' });

const bin = new Bin();

const SMALL_CSV = [
  'name,email,company',
  'Linus Torvalds,linus@kernel.example,Kernel Org',
  'Margaret Hamilton,margaret@orbit.example,Orbit Systems',
].join('\n');

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

function idsFromTableUrl(url: string): { workbookId: string; tableId: string } {
  const match = /\/workbooks\/([0-9a-f-]{36})\/([0-9a-f-]{36})/.exec(new URL(url).pathname);
  if (!match) {
    throw new Error(`expected a workbook/table URL, got ${url}`);
  }
  return { workbookId: match[1], tableId: match[2] };
}

/** Inside a workbook the sidebar starts collapsed to a rail; expand it to inspect Getting started. */
async function expandSidebar(page: Page): Promise<void> {
  const expand = page.getByRole('button', { name: 'Expand sidebar' });
  const collapse = page.getByRole('button', { name: 'Collapse sidebar' });
  await expect(expand.or(collapse)).toBeVisible({ timeout: 20_000 });
  if (await expand.isVisible()) {
    await expand.click();
  }
  await expect(collapse).toBeVisible({ timeout: 15_000 });
}

test('UI-onb-01 onboarding Blank workbook creates a starter table with starter columns and checklist at 0 of 4', async ({
  page,
}) => {
  const { workspaceId } = savedSession();
  await page.goto('/onboarding');
  await expect(page.getByRole('heading', { name: /is ready$/ })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('list', { name: 'Setup steps' })).toBeVisible();

  await page.evaluate((wsId: string) => {
    window.localStorage.removeItem(`texau.gs.${wsId}`);
  }, workspaceId);

  await page.getByRole('button', { name: /Blank workbook/ }).click();
  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const { workbookId, tableId } = idsFromTableUrl(page.url());
  bin.workbook(workbookId);

  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });

  // Starter columns from createStarterWorkbook.ts (STARTER_COLUMNS = ['Name', 'Email', 'Company']).
  for (const col of ['Name', 'Email', 'Company']) {
    await expect(page.locator('.ag-header-cell', { hasText: col }).first()).toBeVisible();
  }
  const cols = await getColumns(page, tableId);
  expect(cols.map((c) => c.displayName)).toEqual(['Name', 'Email', 'Company']);

  const table = await body<{ name: string }>(await api(page.request).get(`/tables/${tableId}`));
  expect(table.name).toBe('Table 1');

  await expandSidebar(page);
  const checklist = page.getByRole('region', { name: 'Getting started' });
  await expect(checklist).toBeVisible();
  await expect(checklist).toContainText('0 of 4');
  await expect(checklist.getByRole('link', { name: 'Import a list' })).toHaveAttribute('href', '/workbooks?new=1&import=1');
});

test('[QA19] import, enrich, run and export persist after closing the workbook', async ({
  page,
}) => {
  test.setTimeout(75_000);
  const { workspaceId } = savedSession();
  await page.goto('/onboarding');
  await expect(page.getByRole('button', { name: /Import a CSV/ })).toBeVisible({ timeout: 30_000 });

  await page.evaluate((wsId: string) => {
    window.localStorage.removeItem(`texau.gs.${wsId}`);
  }, workspaceId);

  await page.getByRole('button', { name: /Import a CSV/ }).click();
  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const { workbookId, tableId } = idsFromTableUrl(page.url());
  bin.workbook(workbookId);

  const dialog = page.getByRole('dialog');
  await expect(dialog.getByText('Import Data')).toBeVisible({ timeout: 30_000 });
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  expect(idsFromTableUrl(page.url())).toEqual({ workbookId, tableId });

  await expandSidebar(page);
  await expect(page.getByRole('region', { name: 'Getting started' })).toContainText('0 of 4');

  await page.goto(`/workbooks/${workbookId}/${tableId}?guidedOpen=csv`);
  await expect(dialog.getByText('Import Data')).toBeVisible({ timeout: 30_000 });
  await page.locator('input[type="file"]').setInputFiles({
    name: 'onboarding-leads.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(SMALL_CSV, 'utf8'),
  });
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Add to table' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0, { timeout: 60_000 });

  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 60_000 }).toBe(2);
  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });

  await expandSidebar(page);
  const checklist = page.getByRole('region', { name: 'Getting started' });
  await expect(checklist).toBeVisible();
  await expect(checklist).toContainText('1 of 4');
  await expect(checklist.getByRole('link', { name: 'Add an enrichment' })).toBeVisible();

  const picker = page.locator('[data-panel="open"]');
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  await picker.getByLabel('Search actions').fill('Remove Whitespace');
  const actionId = '019de73e-7299-793b-adb0-9cce6ea63632';
  await picker.locator(`[data-action-id="${actionId}"]`).click();
  await picker.getByRole('combobox', { name: 'Column for Input Text' }).click();
  const nameColumn = page.getByRole('option', { name: 'Name', exact: true });
  await expect(nameColumn).toBeVisible();
  await nameColumn.click();
  const runAfterAdding = picker.getByRole('checkbox', { name: /Run on \d+ rows after adding/ });
  if (await runAfterAdding.isVisible()) await runAfterAdding.uncheck();
  await picker.getByRole('button', { name: 'Add column', exact: true }).click();
  await expect(picker).toBeHidden();
  await expect(checklist).toContainText('2 of 4');
  const tableTab = page.getByRole('tab', { name: 'Table', exact: true });
  const workflowTab = page.getByRole('tab', { name: 'Workflow', exact: true });
  await expect(tableTab).toHaveAttribute('aria-selected', 'true');
  await workflowTab.click();
  await expect(workflowTab).toHaveAttribute('aria-selected', 'true');
  await tableTab.click();
  await expect(tableTab).toHaveAttribute('aria-selected', 'true');

  const startRun = async () => {
    await page.locator('[data-tour="run-table-btn"]').click();
    const start = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?2 rows$/ });
    await expect(start).toBeEnabled();
    await start.click();
  };
  const runApi = new RegExp(`/tables/${tableId}/run/?$`);
  await page.route(runApi, route =>
    route.request().method() === 'POST'
      ? route.fulfill({ status: 500, json: { message: 'Test run failure' } })
      : route.continue()
  );
  await Promise.all([
    page.waitForResponse(response => runApi.test(new URL(response.url()).pathname) && response.status() === 500, { timeout: 20_000 }),
    startRun(),
  ]);
  const progressKey = `texau.gs.${workspaceId}`;
  const completed = (tab: Page) => tab.evaluate(key => JSON.parse(localStorage.getItem(key) ?? '{}').done ?? [], progressKey);
  expect(await completed(page)).toEqual(['import', 'enrich']);
  await page.keyboard.press('Escape');
  await page.unroute(runApi);

  await startRun();
  await expect(checklist).toContainText('3 of 4');
  const table = await body<{ columns: Array<{ actionId?: string; processorConfig?: { output_mapping: Record<string, string> } }> }>(
    await api(page.request).get(`/tables/${tableId}`)
  );
  const outputId = table.columns.find(column => column.actionId === actionId)?.processorConfig?.output_mapping.normalized_text;
  expect(outputId).toBeTruthy();
  await expect.poll(async () => (await getRows(page, tableId)).rows.map(row => row[outputId!]?.value).sort()).toEqual([
    'Linus Torvalds', 'Margaret Hamilton',
  ]);

  await page.getByRole('button', { name: 'Actions', exact: true }).click();
  await page.getByRole('radio', { name: 'Export', exact: true }).click();
  const download = page.waitForEvent('download', { timeout: 60_000 });
  await page.getByText('Export as CSV').click();
  await download;

  const steps = ['import', 'enrich', 'run', 'export'];
  await expect.poll(() => completed(page)).toEqual(steps);
  await page.goto('/workbooks');
  await page.reload();
  await expect.poll(() => completed(page)).toEqual(steps);
  const secondTab = await page.context().newPage();
  await secondTab.goto('/workbooks');
  await expect.poll(() => completed(secondTab)).toEqual(steps);
  await secondTab.close();
});

test('UI-onb-03 checklist Import a list opens once from the workbooks list', async ({ page }) => {
  const { workspaceId } = savedSession();
  await page.addInitScript((id) => localStorage.removeItem(`texau.gs.${id}`), workspaceId);
  await page.goto('/workbooks');
  await expandSidebar(page);
  const checklist = page.getByRole('region', { name: 'Getting started' });
  await checklist.getByRole('link', { name: 'Import a list' }).click();
  const dialog = page.getByRole('dialog', { name: 'New workbook' });
  await expect(dialog).toBeVisible();
  await expect(page).toHaveURL(/\/workbooks$/);
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toHaveCount(0);
  await page.reload();
  await expect(checklist).toBeVisible();
  await expect(dialog).toHaveCount(0);
});
