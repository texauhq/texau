import { expect, test, type Page } from '@playwright/test';
import { Bin, addTextColumn, api, body, createTable, createWorkbook, savedSession, shortName, uniqueName } from './helpers';

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

// The create and rename dialogs cut a workbook name at 15 characters, so the specs that type a
// name use shortName(); a longer one would be saved cut and a search for the full name would miss.
async function findOnList(page: Page, name: string): Promise<void> {
  await page.goto('/workbooks');
  await page.getByLabel('Search workbooks').fill(name);
  await expect(page.getByRole('link', { name, exact: true })).toBeVisible();
}

test('UI-wb-02 create a workbook from the list', async ({ page }) => {
  const name = shortName('new');
  await page.goto('/workbooks');
  // The empty-workspace state has the same button label inside the empty card.
  await page.getByRole('button', { name: 'New workbook' }).first().click();
  await page.locator('#create-workbook-name').fill(name);
  await page.getByRole('button', { name: 'Create workbook' }).click();

  await expect(page).toHaveURL(/\/workbooks\/[0-9a-f-]{36}/, { timeout: 30_000 });
  const id = /\/workbooks\/([0-9a-f-]{36})/.exec(new URL(page.url()).pathname)?.[1];
  expect(id).toBeTruthy();
  bin.workbook(id as string);

  await findOnList(page, name);
});

test('New workbook fits on a short phone screen', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 320 });
  await page.goto('/workbooks');
  const trigger = page.getByRole('button', { name: 'New workbook' }).first();
  await trigger.click();
  const dialog = page.getByRole('dialog', { name: 'New workbook' });
  await expect.poll(async () => {
    const box = await dialog.boundingBox();
    return box !== null && box.y >= 12 && box.y + box.height <= 308;
  }).toBe(true);
  await expect(dialog.getByRole('button', { name: 'Close', exact: true })).toHaveCount(1);
  await expect(dialog.getByRole('textbox', { name: 'Name' })).toBeVisible();
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
  await trigger.press('Enter');
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
});

test('workbook quick action text stays within each card on narrow screens', async ({ page }) => {
  const { workbookId } = await createWorkbook(page, uniqueName('workbook-layout'));
  bin.workbook(workbookId);
  await page.addInitScript(() => localStorage.removeItem('texau.workbooks.startCards.hidden'));
  await page.setViewportSize({ width: 320, height: 812 });
  await page.goto('/workbooks');
  const quickActions = page.getByRole('region', { name: 'Quick actions' });
  for (const width of [320, 375, 640, 641, 768, 1280]) {
    await page.setViewportSize({ width, height: 812 });
    for (const name of [/^Import a CSV/, /^Lead Search/, /^Blank workbook/]) {
      const card = quickActions.getByRole('button', { name });
      await expect(card).toBeVisible();
      expect(await card.evaluate((element) => {
        const card = element.getBoundingClientRect();
        return Array.from(element.querySelectorAll('span:not([aria-hidden])'))
          .filter((span) => span.textContent?.trim())
          .every((span) => {
            const text = document.createRange();
            text.selectNodeContents(span);
            return Array.from(text.getClientRects()).every((line) =>
              line.left >= card.left && line.right <= card.right && line.top >= card.top && line.bottom <= card.bottom
            );
          });
      })).toBe(true);
    }
    const search = page.getByRole('button', { name: 'Search and run commands' });
    await expect(search).toBeInViewport({ ratio: 1 });
    const searchBox = await search.boundingBox();
    const iconBox = await search.locator('svg').boundingBox();
    expect(searchBox && iconBox && iconBox.x + iconBox.width <= searchBox.x + searchBox.width).toBeTruthy();
  }
});

test('the notification bell fits a narrow screen and disables its empty action', async ({ page }) => {
  await page.route(/\/notifications\/unread-count\/?(?:\?.*)?$/, (route) =>
    route.fulfill({ json: { count: 0 } })
  );
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto('/workbooks');
  const bell = page.getByRole('button', { name: 'Notifications, 0 unread' });
  await bell.click();
  const panel = page.getByRole('dialog', { name: 'Notifications' });
  await expect(panel.getByRole('button', { name: 'Mark all read' })).toBeDisabled();
  await expect.poll(async () => {
    const box = await panel.boundingBox();
    return box !== null && box.width <= 296 && box.x >= 12 && box.x + box.width <= 308;
  }).toBe(true);
  await page.keyboard.press('Escape');
  await expect(panel).toHaveCount(0);
  await expect(bell).toBeFocused();
});

test('keyboard search can scroll to the last command on a short screen', async ({ page }) => {
  await page.setViewportSize({ width: 667, height: 320 });
  await page.goto('/workbooks');
  await page.getByRole('button', { name: 'Search and run commands' }).click();
  const palette = page.getByRole('dialog', { name: 'Search and commands' });
  await palette.getByRole('combobox', { name: 'Search' }).press('End');
  const last = palette.getByRole('option').last();
  await expect(last).toHaveAttribute('aria-selected', 'true');
  await expect(last).toBeInViewport({ ratio: 1 });
  await expect(palette.getByRole('button', { name: 'Close', exact: true })).toBeInViewport();
});

test('UI-wb-01 the list shows a new workbook after a reload', async ({ page }) => {
  const name = uniqueName('workbooks-list');
  const { workbookId } = await createWorkbook(page, name);
  bin.workbook(workbookId);

  await findOnList(page, name);
  await page.reload();
  await page.getByLabel('Search workbooks').fill(name);
  await expect(page.getByRole('link', { name, exact: true })).toBeVisible();
});

test('UI-wb-03 rename a workbook, then delete it', async ({ page }) => {
  const name = shortName('ed', 2);
  const renamed = `${name}-r`;
  const { workbookId } = await createWorkbook(page, name);
  bin.workbook(workbookId);

  await findOnList(page, name);
  const actions = page.getByRole('button', { name: `Actions for ${name}` });
  await actions.click();
  await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(actions).toBeFocused();
  await actions.click();
  await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
  await page.locator('#rename-workbook-name').fill(renamed);
  page.once('dialog', (confirm) => confirm.dismiss());
  await page.getByRole('dialog').getByRole('button', { name: 'Close', exact: true }).click();
  await expect(page.locator('#rename-workbook-name')).toHaveValue(renamed);
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Workbook updated')).toBeVisible();

  await findOnList(page, renamed);
  await page.getByRole('button', { name: `Actions for ${renamed}` }).click();
  await page.getByRole('menuitem', { name: 'Delete workbook' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete workbook' }).click();
  await expect(page.getByText('Workbook deleted')).toBeVisible();

  await page.reload();
  await page.getByLabel('Search workbooks').fill(renamed);
  await expect(page.getByRole('link', { name: renamed, exact: true })).toHaveCount(0);
});

test('[QA15] a column changes the workbook timestamp and the workbook can be restored from trash', async ({ page }) => {
  const name = shortName('qa15');
  const { workbookId } = await createWorkbook(page, name);
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'Data');
  const readWorkbook = async () => body<{ id: string; updatedAt: string }>(
    await api(page.request).get(`/workbooks/${workbookId}`)
  );

  const before = await readWorkbook();
  await addTextColumn(page, tableId, 'Company');
  const after = await readWorkbook();
  expect(Date.parse(after.updatedAt)).toBeGreaterThan(Date.parse(before.updatedAt));

  await findOnList(page, name);
  const row = page.getByRole('row').filter({ has: page.getByRole('link', { name, exact: true }) });
  const label = await page.evaluate(timestamp => `Today ${new Date(timestamp).toTimeString().slice(0, 5)}`, after.updatedAt);
  await expect(row.getByText(label, { exact: true })).toBeVisible();
  await row.getByRole('button', { name: `Actions for ${name}` }).click();
  await page.getByRole('menuitem', { name: 'Delete workbook' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete workbook' }).click();
  await expect(row).toHaveCount(0);

  await page.goto('/trash');
  const deleted = page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) });
  await expect(deleted).toHaveCount(1);
  await deleted.getByRole('button', { name: 'Restore', exact: true }).click();
  await expect(deleted).toHaveCount(0);
  await findOnList(page, name);
  expect((await readWorkbook()).id).toBe(workbookId);
});

test('UI-tbl-34 create, rename and delete a table in the tab strip', async ({ page }) => {
  const { workbookId } = await createWorkbook(page, uniqueName('workbooks-tables'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'Alpha');
  const { tableId: betaId } = await createTable(page, workbookId, 'Beta');
  await page.goto(`/workbooks/${workbookId}/${tableId}`);
  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });

  // The tab strip wraps each tab in a role="button" element whose name also contains the
  // options button's label, and "Beta" is a substring of "Beta renamed": match the label exactly.
  // Create: the dialog captures the name, then the guided panel offers an empty table.
  await page.getByRole('button', { name: 'Add table' }).click();
  await page.getByPlaceholder('Table name').fill('Gamma');
  await page.getByRole('button', { name: 'Continue' }).click();
  // The guided panel opens as a side sheet with a "Create empty table" footer button.
  await page.getByRole('button', { name: 'Create empty table' }).click();
  await expect(page.getByRole('button', { name: 'Sheet options for Gamma', exact: true })).toBeVisible({ timeout: 30_000 });

  // Rename Beta.
  await page.getByRole('button', { name: 'Sheet options for Beta', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Rename' }).click();
  await page.getByRole('dialog').getByPlaceholder('Table name').fill('Beta renamed');
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('button', { name: 'Sheet options for Beta renamed', exact: true })).toBeVisible();

  const checklistKey = `texau.gs.${savedSession().workspaceId}`;
  const betaPath = `/workbooks/${workbookId}/${betaId}`;
  await page.evaluate(({ key, href }) => {
    localStorage.setItem(key, JSON.stringify({ done: ['import'], dismissed: false, href }));
  }, { key: checklistKey, href: betaPath });

  const betaApi = `**/tables/${betaId}`;
  await page.route(betaApi, (route) => route.request().method() === 'DELETE'
    ? route.fulfill({ status: 500, json: { message: 'Test deletion failure' } })
    : route.continue());

  const deleteBeta = async () => {
    await page.getByRole('button', { name: 'Sheet options for Beta renamed', exact: true }).click();
    await page.getByRole('menuitem', { name: 'Delete table' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete', exact: true }).click();
  };
  await deleteBeta();
  await expect(page.getByText('Failed to delete table')).toBeVisible();
  const readChecklist = () => page.evaluate((key) => JSON.parse(localStorage.getItem(key) ?? '{}'), checklistKey);
  expect(await readChecklist()).toEqual({ done: ['import'], dismissed: false, href: betaPath });

  await page.unroute(betaApi);
  await deleteBeta();
  await expect(page.getByRole('button', { name: 'Sheet options for Beta renamed', exact: true })).toHaveCount(0);
  expect(await readChecklist()).toEqual({ done: ['import'], dismissed: false });
  await page.evaluate((key) => localStorage.removeItem(key), checklistKey);
});

// The v3 shell clips overflow, so a list taller than the window must scroll inside PageContainer.
test('UI-wb-10 the workbooks list scrolls when it is taller than the window', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 320 });
  await page.goto('/workbooks');
  const scroller = page.getByTestId('page-scroll');
  await expect(scroller).toBeVisible();
  await scroller.hover();
  await page.mouse.wheel(0, 400);
  await expect.poll(() => scroller.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
});

test('a long workbook record keeps its selection and action controls in view on a phone', async ({ page }) => {
  const name = uniqueName('long-workbook-name');
  const { workbookId } = await createWorkbook(page, name);
  bin.workbook(workbookId);
  await page.setViewportSize({ width: 320, height: 640 });
  await findOnList(page, name);
  const row = page.getByRole('row').filter({ has: page.getByRole('link', { name, exact: true }) });
  const action = row.getByRole('button', { name: `Actions for ${name}` });
  const selection = row.getByRole('checkbox', { name: `Select ${name}` });
  await action.scrollIntoViewIfNeeded();
  await expect(action).toBeInViewport({ ratio: 1 });
  await expect(selection).toBeInViewport({ ratio: 1 });
  await row.getByText('More information').click();
  await expect(row.getByText(/^Last edited:/)).toBeVisible();
  expect(await row.evaluate((node) => {
    const table = node.closest('[data-slot=table-container]');
    return table?.scrollWidth === table?.clientWidth;
  })).toBe(true);
});
