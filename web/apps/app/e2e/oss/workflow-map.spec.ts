import { expect, test } from '@playwright/test';
import { checkWorkflowMap, steps, watchWorkflowScripts } from '../fixtures/workflow-map';
import { Bin, addEchoColumn, addTextColumn, createTable, createWorkbook, openTable, seedColumn, uniqueName } from './helpers';

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('traces an OSS workbook branch and returns to the filtered grid', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { workbookId } = await createWorkbook(page, uniqueName('workflow-map'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'Workflow map', { blank: true });
  const sourceId = await addTextColumn(page, tableId, steps.source);
  const middleId = await addEchoColumn(page, tableId, sourceId, {}, steps.middle);
  await addEchoColumn(page, tableId, middleId, {}, steps.end);
  const independentId = await addTextColumn(page, tableId, steps.independent);
  await addEchoColumn(page, tableId, independentId, {}, steps.independentEnd);
  await seedColumn(page, tableId, sourceId, ['retain this row', 'exclude this row']);

  const scripts = watchWorkflowScripts(page);
  await openTable(page, workbookId, tableId);
  const gridSearch = page.getByRole('textbox', { name: 'Search rows' });
  await gridSearch.fill('retain');
  await gridSearch.press('Enter');
  const rows = page.locator('.ag-center-cols-container .ag-row');
  await expect(rows).toHaveCount(1);
  const row = page.locator(`.ag-cell[col-id="${sourceId}"]`, { hasText: 'retain this row' });
  await expect(row).toBeVisible();
  const checkbox = page.getByRole('checkbox', { name: 'Select row 1', exact: true });
  await checkbox.click();
  await expect(checkbox).toBeChecked();

  scripts.opening();
  await checkWorkflowMap(page, sourceId);
  await scripts.verify();
  await expect(gridSearch).toHaveValue('retain');
  await expect(rows).toHaveCount(1);
  await expect(row).toBeVisible();
  await expect(checkbox).toBeChecked();
});
