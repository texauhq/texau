import { expect, type Locator, type Page, test } from '@playwright/test';
import { Bin, createWorkbook, openTable, uniqueName } from './helpers';
import {
  EMAIL_FINDER,
  NO_KEY_MESSAGE,
  addColumnFromPanel,
  connectRichApi,
  emailIn,
  expectMappedEmailFinder,
  expectRunSettled,
  openEmailFinder,
  panel,
  removeRichApi,
  rowText,
  runRow,
  seedPeopleTable,
  uncheckRunAfter,
} from './enrichment-helpers';

// The add-column menu has no Waterfall item, so the column comes from the enrichment picker.

test.describe.configure({ mode: 'serial' });

const bin = new Bin();
let workbookId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('wfl')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test.afterEach(async ({ page }, info) => {
  if (info.title.startsWith('UI-wfl-02') && info.status !== 'skipped') {
    await removeRichApi(page);
  }
});

/** Opens Edit waterfall column when the grid has one, otherwise Edit on the Email header. */
async function openSavedColumn(page: Page): Promise<Locator> {
  await page.keyboard.press('Escape');
  const headers = page.locator('.ag-header-cell[col-id], .ag-header-group-cell');
  const count = await headers.count();
  for (let i = 0; i < count; i++) {
    const header = headers.nth(i);
    const options = header.getByRole('button', { name: 'Column options' });
    if ((await options.count()) === 0) {
      continue;
    }
    await header.scrollIntoViewIfNeeded();
    await options.click();
    const waterfall = page.getByRole('menuitem', { name: 'Edit waterfall column' });
    const anyItem = page.getByRole('menuitem').first();
    await expect(anyItem).toBeVisible();
    if (await waterfall.isVisible()) {
      await waterfall.click();
      return openSurface(page);
    }
    await page.keyboard.press('Escape');
    await expect(anyItem).toBeHidden();
  }

  const email = page.locator('.ag-header-cell', { hasText: 'Email' }).first();
  await email.scrollIntoViewIfNeeded();
  await email.getByRole('button', { name: 'Column options' }).click();
  const edit = page.getByRole('menuitem', { name: /^Edit / }).first();
  await expect(edit).toBeVisible();
  await edit.click();
  return openSurface(page);
}

async function openSurface(page: Page): Promise<Locator> {
  const dialog = page.getByRole('dialog');
  const side = panel(page);
  await expect.poll(async () => (await dialog.count()) + (await side.count()), { timeout: 20_000 }).toBeGreaterThan(0);
  if (await dialog.isVisible()) {
    return dialog;
  }
  return side;
}

/** 'sequence' once Action Sequence is on screen. 'form' once the enrichment editor has finished loading. */
async function editorKind(root: Locator): Promise<'sequence' | 'form'> {
  const seen: { kind: string } = { kind: '' };
  await expect
    .poll(async () => {
      if ((await root.getByText('Loading…').count()) > 0) {
        return '';
      }
      if ((await root.getByText('Loading the column.').count()) > 0) {
        return '';
      }
      if (await root.getByRole('heading', { name: 'Action Sequence', exact: true }).isVisible()) {
        seen.kind = 'sequence';
      } else if (await root.getByRole('combobox').first().isVisible()) {
        seen.kind = 'form';
      }
      return seen.kind;
    }, { timeout: 30_000 })
    .not.toBe('');
  if (seen.kind === 'sequence') {
    return 'sequence';
  }
  return 'form';
}

test('UI-wfl-01 a saved waterfall column reopens in its editor after a reload', async ({ page }) => {
  // RichAPI picks the provider order for the "(Waterfall)" actions; the request has no provider field,
  // so the editor has no order to change. This checks that the column saves and reopens intact.
  test.setTimeout(180_000);
  const tableId = await seedPeopleTable(page, workbookId);
  await openTable(page, workbookId, tableId);

  const side = await openEmailFinder(page);
  await expectMappedEmailFinder(side);
  await uncheckRunAfter(side);
  await addColumnFromPanel(side);
  await expect(page.locator('.ag-header-cell', { hasText: 'Email' }).first()).toBeVisible();

  await page.reload();
  await expect(page.locator('.ag-root')).toBeVisible();
  const saved = await openSavedColumn(page);
  expect(await editorKind(saved)).toBe('form');
  await expect(saved.getByText(EMAIL_FINDER).first()).toBeVisible();
});

test('UI-wfl-02 a connected key runs one waterfall row', async ({ page }) => {
  test.skip(!process.env.E2E_RICHAPI_KEY, 'needs E2E_RICHAPI_KEY');
  test.setTimeout(300_000);
  const tableId = await seedPeopleTable(page, workbookId);
  await connectRichApi(page, process.env.E2E_RICHAPI_KEY ?? '');
  await openTable(page, workbookId, tableId);

  const side = await openEmailFinder(page);
  await uncheckRunAfter(side);
  await addColumnFromPanel(side);
  await openTable(page, workbookId, tableId);
  await expect(page.locator('.ag-header-cell', { hasText: 'Email' }).first()).toBeVisible();

  await runRow(page, 0);
  await expect.poll(async () => rowText(page, 0), { timeout: 240_000 }).toMatch(/[^\s@]+@[^\s@]+\.[^\s@]+/);
  const ran = await rowText(page, 0);
  expect(ran).not.toContain(NO_KEY_MESSAGE);
  expect(emailIn(ran)).toBe(true);
  await expectRunSettled(page, 0);
  const other = await rowText(page, 1);
  expect(emailIn(other)).toBe(false);
});
