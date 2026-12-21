import { expect, test, type Page } from '@playwright/test';
import { Bin, api, body, createWorkbook, getColumns, getRows, uniqueName } from './helpers';

// Run serially: "Import a CSV" and "Blank workbook" both create "Untitled workbook" via
// createStarterWorkbook.ts, and concurrent POST /workbooks calls with the same name race in
// services/backend/services/workbook.go:22 (GenerateUniqueWorkbookName runs outside the lock).
test.describe.configure({ mode: 'serial' });

const bin = new Bin();

const SMALL_CSV = [
  'name,email,company',
  'Ada Lovelace,ada@analytical.example,Analytical Engines',
  'Grace Hopper,grace@compiler.example,Cobol Systems',
  'Alan Turing,alan@bletchley.example,Bletchley Labs',
].join('\n');

test.beforeAll(async ({ playwright }) => {
  // Start cards only show when the workspace already has at least one workbook
  // (WorkbooksList.tsx hides them in the workspaceEmpty state).
  const ctx = await playwright.request.newContext();
  try {
    const { workbookId } = await createWorkbook(ctx, uniqueName('start-seed'));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

async function openWorkbooksWithStartCards(page: Page): Promise<void> {
  await page.addInitScript(() => {
    window.localStorage.removeItem('texau.workbooks.startCards.hidden');
  });
  await page.goto('/workbooks');
  await expect(page.getByRole('button', { name: /Blank workbook/ })).toBeVisible({ timeout: 30_000 });
}

function idsFromTableUrl(url: string): { workbookId: string; tableId: string } {
  const match = /\/workbooks\/([0-9a-f-]{36})\/([0-9a-f-]{36})/.exec(new URL(url).pathname);
  if (!match) {
    throw new Error(`expected a workbook/table URL, got ${url}`);
  }
  return { workbookId: match[1], tableId: match[2] };
}

async function workbookNameOf(page: Page, workbookId: string): Promise<string> {
  const wb = await body<{ name: string }>(await api(page.request).get(`/workbooks/${workbookId}`));
  return wb.name;
}

async function expectWorkbookInListAfterReload(page: Page, name: string): Promise<void> {
  await page.goto('/workbooks');
  await page.reload();
  await page.getByLabel('Search workbooks').fill(name);
  await expect(page.getByRole('link', { name, exact: true })).toBeVisible({ timeout: 20_000 });
}

test('UI-start-01 Import a CSV card opens a table with the upload dialog and imports rows', async ({ page }) => {
  test.setTimeout(180_000);
  await openWorkbooksWithStartCards(page);

  await page.getByRole('button', { name: /Import a CSV/ }).click();
  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const { workbookId, tableId } = idsFromTableUrl(page.url());
  bin.workbook(workbookId);

  const table = await body<{ name: string }>(await api(page.request).get(`/tables/${tableId}`));
  expect(table.name).toBe('Table 1');
  expect(table.name).not.toBe('New Table');
  // Upload dialog opens automatically from ?guidedOpen=csv.
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByText('Import Data')).toBeVisible({ timeout: 30_000 });

  await page.locator('input[type="file"]').setInputFiles({
    name: 'starter-leads.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(SMALL_CSV, 'utf8'),
  });
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Add to table' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0, { timeout: 60_000 });
  await expect(page.getByRole('button', { name: 'Sheet options for Table 1', exact: true })).toBeVisible();

  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 60_000 }).toBe(3);

  await page.reload();
  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });
  await expect(page.locator('.ag-center-cols-container .ag-row')).toHaveCount(3);
  await expect(page.locator('.ag-root')).toContainText('Ada Lovelace');
  await expect(page.locator('.ag-root')).toContainText('Grace Hopper');
  await expect(page.locator('.ag-root')).toContainText('Alan Turing');

  const name = await workbookNameOf(page, workbookId);
  await expectWorkbookInListAfterReload(page, name);
});

test('UI-start-02 Lead Search card opens a table named Leads and persists in the list', async ({ page }) => {
  await openWorkbooksWithStartCards(page);

  // Match the start card specifically (the header also has a "Lead Search" button).
  await page.getByRole('button', { name: /Lead Search.*Find leads by title/i }).click();
  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const { workbookId, tableId } = idsFromTableUrl(page.url());
  bin.workbook(workbookId);

  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('button', { name: 'Sheet options for Leads', exact: true })).toBeVisible({
    timeout: 30_000,
  });
  await expect(page.getByRole('button', { name: 'Sheet options for New Table', exact: true })).toHaveCount(0);

  const table = await body<{ name: string }>(await api(page.request).get(`/tables/${tableId}`));
  expect(table.name).toBe('Leads');

  const name = await workbookNameOf(page, workbookId);
  await expectWorkbookInListAfterReload(page, name);
});

test('UI-start-03 Blank workbook card opens an empty table and persists in the list', async ({ page }) => {
  await openWorkbooksWithStartCards(page);

  await page.getByRole('button', { name: /Blank workbook/ }).click();
  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const { workbookId, tableId } = idsFromTableUrl(page.url());
  bin.workbook(workbookId);

  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });
  await expect(page.locator('.ag-center-cols-container .ag-row')).toHaveCount(0);
  expect((await getRows(page, tableId)).total).toBe(0);

  const table = await body<{ name: string }>(await api(page.request).get(`/tables/${tableId}`));
  expect(table.name).toBe('Table 1');
  expect(table.name).not.toBe('New Table');
  await expect(page.getByRole('button', { name: 'Sheet options for Table 1', exact: true })).toBeVisible();

  const cols = await getColumns(page, tableId);
  expect(cols.map((c) => c.displayName)).toEqual(['Name', 'Email', 'Company']);

  const name = await workbookNameOf(page, workbookId);
  await expectWorkbookInListAfterReload(page, name);
});
