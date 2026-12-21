import { expect, test } from '@playwright/test';
import { Bin, apiUrl, createWorkbook, getColumns, getRows, uniqueName } from './helpers';

const bin = new Bin();

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    const { workbookId } = await createWorkbook(ctx, uniqueName('find-leads-seed'));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('UI-leads-01 Find leads route is gated off or must not show fake people from previewLeads()', async ({
  page,
}) => {
  await page.goto('/find-leads');

  // Without NEXT_PUBLIC_V3_BACKLOG=1, /find-leads calls notFound() (find-leads/page.tsx:10-12),
  // hiding the mock previewLeads() screen. SearchPanel.tsx is unmounted on all routes.
  const notFoundHeading = page.getByRole('heading', { name: /This page (does not exist|could not be found)/ });
  const findLeadsHeading = page.getByRole('heading', { name: 'Find leads' });
  await expect(notFoundHeading.or(findLeadsHeading)).toBeVisible({ timeout: 20_000 });

  if (await notFoundHeading.isVisible()) {
    // Also confirm the workbooks start cards do not expose a link to /find-leads.
    await page.goto('/workbooks');
    await expect(page.getByRole('heading', { name: 'Workbooks', level: 1 })).toBeVisible({ timeout: 20_000 });
    await expect(page.getByRole('link', { name: /Find leads/ })).toHaveCount(0);
    return;
  }

  await expect(page.getByRole('link', { name: 'Open Workbooks' })).toHaveAttribute('href', '/workbooks');
  await expect(page.getByRole('table')).toHaveCount(0);
});

test('[QA26] Lead Search imports the two mock leads into a table', async ({
  page,
}) => {
  await page.addInitScript(() => {
    window.localStorage.removeItem('texau.workbooks.startCards.hidden');
  });
  await page.goto('/workbooks');
  await expect(page.getByRole('button', { name: /Lead Search.*Find leads by title/i })).toBeVisible({
    timeout: 30_000,
  });

  await page.getByRole('button', { name: /Lead Search.*Find leads by title/i }).click();
  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const wbId = /\/workbooks\/([0-9a-f-]{36})/.exec(new URL(page.url()).pathname)?.[1];
  if (wbId) {
    bin.workbook(wbId);
  }

  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });

  // The Lead Search side panel opens via ?guidedOpen=lead-search (SourcesTab.tsx / DataSourceDetail.tsx).
  await expect(page.getByText(/Search 400M\+ B2B decision-makers/i)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByPlaceholder('Enter job titles')).toBeVisible();
  await expect(page.getByPlaceholder('Enter max results')).toHaveValue('25');
  await expect(
    page.getByText(/Connect Rich Api API key|Rich Api ·|Connect RichAPI API key|RichAPI ·/i)
  ).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();

  // None of the hardcoded previewLeads() mock people appear in the real Lead Search flow.
  await expect(page.getByText('Avery Chen')).toHaveCount(0);
  await expect(page.getByText('Sam Ortiz')).toHaveCount(0);
  await expect(page.getByText('Riley Shah')).toHaveCount(0);

  // The headless QA stack seeds the mock connection and intercepts the paid provider.
  if (!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost') return;
  await expect(page.getByText(/Rich Api ·|RichAPI ·/i)).toBeVisible();
  await page.getByPlaceholder('Enter job titles').fill('QA26 Leads');
  await page.getByPlaceholder('Enter max results').fill('2');
  await page.getByRole('button', { name: 'Save', exact: true }).click();

  const tableId = new URL(page.url()).pathname.split('/').at(-1)!;
  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 60_000 }).toBe(2);
  const fullName = (await getColumns(page, tableId)).find((col) => col.displayName === 'Full Name');
  expect(fullName).toBeDefined();
  await page.reload();
  const { rows: savedRows } = await getRows(page, tableId);
  expect(savedRows).toHaveLength(2);
  expect(savedRows.map((row) => row[fullName!.id]?.value).sort()).toEqual(['Jane Doe', 'Morgan River']);
});
