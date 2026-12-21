import { clerkSetup, setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test } from '@playwright/test';
import { stubRun } from './fixtures/run';

test.describe.configure({ mode: 'serial' });

test.beforeAll(async () => {
  await clerkSetup();
});

test.beforeEach(async ({ page }) => {
  await setupClerkTestingToken({ page });
});

test('sign-in lands on the workspace picker or workbooks', async ({ page }) => {
  await page.goto('/');
  await expect(page).toHaveURL(/\/(select-workspace|workbooks)/);
});
test('select workspace opens workbooks', async ({ page }) => {
  await page.goto('/select-workspace');
  await expect(page).toHaveURL(/\/workbooks/);
});
test('open a workbook shows the grid', async ({ page }) => {
  await page.goto('/workbooks');
  await page.getByText('E2E Smoke').click();
  await expect(page.locator('.ag-root')).toBeVisible();
});
test('open E2E Smoke with the run stub armed', async ({ page }) => {
  await stubRun(page);
  await page.goto('/workbooks');
  await page.getByText('E2E Smoke').click();
  await expect(page.locator('.ag-root')).toBeVisible();
});
