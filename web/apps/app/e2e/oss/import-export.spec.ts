import fs from 'node:fs';
import path from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import {
  Bin,
  addTextColumn,
  createTable,
  createWorkbook,
  getColumns,
  getRows,
  openTable,
  seedColumn,
  uniqueName,
} from './helpers';

const bin = new Bin();
let workbookId = '';

const CSV_FIXTURE = path.join(__dirname, '..', 'fixtures', 'people-50.csv');

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('import-export')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

/** `?guidedOpen=csv` is the table page's own deep link to the import dialog (ProspectDetailTable). */
async function openImportDialog(page: Page, tableId: string): Promise<void> {
  await page.goto(`/workbooks/${workbookId}/${tableId}?guidedOpen=csv`);
  await expect(page.getByRole('dialog').getByText('Import Data')).toBeVisible({ timeout: 30_000 });
}

test('UI-wb-06 import a 50-row CSV into an empty table', async ({ page }) => {
  test.setTimeout(240_000);
  const { tableId } = await createTable(page, workbookId, `import-${Date.now()}`, { blank: true });
  await openImportDialog(page, tableId);

  // The file input is hidden inside the drop zone; setInputFiles needs no visible handle.
  await page.locator('input[type="file"]').setInputFiles(CSV_FIXTURE);
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Add to table' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0, { timeout: 60_000 });

  // The import is a queued job, so poll the API for the rows rather than the grid.
  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 90_000 }).toBe(50);

  await openTable(page, workbookId, tableId);
  await expect(page.locator('.ag-center-cols-container .ag-row').first()).toBeVisible();
  await expect(page.locator('.ag-header-cell', { hasText: 'email' })).toBeVisible();
});

test('[QA17] sparse selections across 101 CSV columns keep the exact saved values', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, uniqueName('wide-csv'), { blank: true });
  const headers = Array.from({ length: 101 }, (_, index) => `Field ${index + 1}`);
  const cells = (fields: Record<number, string>) => headers.map((_, index) => {
    const value = fields[index + 1] ?? '';
    return `"${value.replaceAll('"', '""')}"`;
  }).join(',');
  const csv = [
    headers.join(','),
    cells({ 1: 'Ada, Lovelace', 50: 'first\nsecond', 101: '你好' }),
    cells({ 49: 'ignored-only' }),
    cells({ 1: '0' }),
  ].join('\n');

  await openImportDialog(page, tableId);
  await page.locator('input[type="file"]').setInputFiles({
    name: 'wide.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(csv),
  });
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Deselect all' }).click();
  const names = [headers[0], headers[49], headers[100]];
  for (const name of names) {
    await page.getByRole('checkbox', { name, exact: true }).check();
  }
  await page.getByRole('button', { name: 'Add to table' }).click();
  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 60_000 }).toBe(2);

  await openTable(page, workbookId, tableId);
  const columns = await getColumns(page, tableId);
  expect(columns.map(column => column.displayName).sort()).toEqual([...names].sort());
  const ids = names.map(name => columns.find(column => column.displayName === name)!.id);
  const { rows } = await getRows(page, tableId);
  expect(rows.map(row => ids.map(id => row[id]?.value ?? ''))).toEqual([
    ['Ada, Lovelace', 'first\nsecond', '你好'],
    ['0', '', ''],
  ]);
});

test('UI-wb-06 an 11 MB file is rejected with the size message', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, `too-big-${Date.now()}`, { blank: true });
  await openImportDialog(page, tableId);

  // 10 MB is the limit (CSVImport/utils.ts MAX_FILE_SIZE). The buffer is built in memory.
  await page.locator('input[type="file"]').setInputFiles({
    name: 'too-big.csv',
    mimeType: 'text/csv',
    buffer: Buffer.alloc(11 * 1024 * 1024, 'a'),
  });
  await expect(page.getByText('File size exceeds 10MB limit.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Continue' })).toBeDisabled();
});

test('UI-tbl-26 export a 50-row table as CSV', async ({ page }) => {
  test.setTimeout(240_000);
  const { tableId } = await createTable(page, workbookId, `export-${Date.now()}`, { blank: true });
  const nameId = await addTextColumn(page, tableId, 'Name');
  await seedColumn(
    page,
    tableId,
    nameId,
    Array.from({ length: 50 }, (_, i) => `row-${String(i + 1).padStart(2, '0')}`)
  );
  expect((await getRows(page, tableId, 'page=1&limit=100')).total).toBe(50);
  await openTable(page, workbookId, tableId);

  await page.getByRole('button', { name: 'Actions' }).click();
  await page.getByRole('radio', { name: 'Export', exact: true }).click();
  // useImportExport.ts:70-72 clicks an <a download> on the presigned URL. Chromium turns the text/csv
  // answer into a download event even without an attachment disposition, so this holds for the
  // Chromium project; the presign sets no ResponseContentDisposition (clients/s3.go:212).
  const download = page.waitForEvent('download', { timeout: 120_000 });
  await page.getByText('Export as CSV').click();

  const saved = await (await download).path();
  expect(saved).toBeTruthy();
  const lines = fs
    .readFileSync(saved as string, 'utf8')
    .split(/\r?\n/)
    .filter((line) => line.length > 0);
  // One header line plus one line per row.
  expect(lines).toHaveLength(51);
});
