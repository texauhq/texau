import { expect, type Locator, type Page } from '@playwright/test';
import {
  addTextColumn,
  api,
  body,
  createTable,
  deleteWorkbooks,
  seedColumn,
} from './helpers';

/** Catalog name of the name-and-domain email waterfall. */
export const EMAIL_FINDER = 'Email Finder Using Name and Company Domain (Waterfall)';

/** Failed-cell copy when a run starts with no RichAPI key (lib/cells.ts). */
export const NO_KEY_MESSAGE =
  'No RichAPI key. Not charged. Connect one in Settings > Integrations.';

const EMAIL_RE = /[^\s@]+@[^\s@]+\.[^\s@]+/;

export function panel(page: Page): Locator {
  return page.locator('[data-panel="open"]');
}

/** Blank table: First Name, Last Name, Company Domain, and two public people. */
export async function seedPeopleTable(page: Page, workbookId: string): Promise<string> {
  const { tableId } = await createTable(page, workbookId, `ppl-${Date.now()}`, { blank: true });
  const first = await addTextColumn(page, tableId, 'First Name');
  const last = await addTextColumn(page, tableId, 'Last Name');
  const domain = await addTextColumn(page, tableId, 'Company Domain');
  await seedColumn(page, tableId, first, ['Satya', 'Sundar']);
  await seedColumn(page, tableId, last, ['Nadella', 'Pichai']);
  await seedColumn(page, tableId, domain, ['microsoft.com', 'google.com']);
  return tableId;
}

/** Header "+", Add enrichment, search, then the email-finder action. Returns the open panel. */
export async function openEmailFinder(page: Page): Promise<Locator> {
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  const side = panel(page);
  const search = side.getByLabel('Search actions');
  await expect(search).toBeVisible();
  await search.fill('email finder');
  const action = side.getByRole('button', { name: new RegExp(EMAIL_FINDER.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')) });
  await expect(action.first()).toBeVisible({ timeout: 30_000 });
  await action.first().click();
  await expect(side.getByRole('heading', { name: EMAIL_FINDER, level: 2 })).toBeVisible();
  return side;
}

/**
 * The action's required inputs are First Name, Last Name and Domain.
 * Domain is a contains-match of Company Domain, so the panel warns and still selects that column.
 */
export async function expectMappedEmailFinder(side: Locator): Promise<void> {
  const first = side.getByRole('combobox', { name: 'Column for First Name', exact: true });
  const last = side.getByRole('combobox', { name: 'Column for Last Name', exact: true });
  const domain = side.getByRole('combobox', { name: 'Column for Domain', exact: true });
  await expect(first).toContainText('First Name');
  await expect(last).toContainText('Last Name');
  await expect(domain).toContainText('Company Domain');
  await expect(side.getByText('Matched by name').nth(1)).toBeVisible();
  await expect(side.getByText('Is Success', { exact: true })).toBeVisible();
  await expect(side.getByText('Email', { exact: true })).toBeVisible();
}

/**
 * Try always covers 5 rows. On this stack the button is "Try on 5 rows" and the panel
 * says each provider bills its own key, unless the workspace is on hosted or legacy pricing.
 */
export async function expectTryAndBilling(side: Locator): Promise<void> {
  const tryButton = side.getByRole('button', { name: /^Try on 5 rows/ });
  await expect(tryButton).toBeVisible();
  await expect(tryButton).toBeEnabled();
  const label = (await tryButton.textContent()) ?? '';
  if (!/up to \d+ credits/.test(label)) {
    await expect(side.getByText('Each provider bills its own key.')).toBeVisible();
  }
}

export async function uncheckRunAfter(side: Locator): Promise<void> {
  const box = side.getByRole('checkbox', { name: /Run on \d+ rows after adding/ });
  await expect(box).toBeVisible();
  await box.uncheck();
  await expect(box).not.toBeChecked();
}

/** Footer save. The header "+" has the same name, so this stays inside the panel. */
export async function addColumnFromPanel(side: Locator): Promise<void> {
  const save = side.getByRole('button', { name: 'Add column', exact: true });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(side).toHaveCount(0, { timeout: 30_000 });
}

export async function rowText(page: Page, rowIndex: number): Promise<string> {
  const rows = page.locator(`.ag-row[row-index="${rowIndex}"]`);
  await expect(rows.first()).toBeVisible();
  const text = await rows.evaluateAll((els) => els.map((el) => el.textContent ?? '').join(' '));
  return text.replace(/\s+/g, ' ').trim();
}

/** Cells whose whole text is a run status (same idea as run.spec.ts). */
export async function stuckCells(page: Page): Promise<number> {
  return page.locator('.ag-cell').evaluateAll(
    (cells) =>
      cells.filter((cell) => {
        const text = cell.textContent?.trim();
        return text !== undefined && /^(processing|queued|running)$/i.test(text);
      }).length
  );
}

/** The per-row play control. The toolbar Run popover cannot limit a 2-row table to one row. */
export async function runRow(page: Page, rowIndex: number): Promise<void> {
  const button = page.locator(`.ag-row[row-index="${rowIndex}"]`).getByRole('button', { name: /^Run row/ }).first();
  await expect(button).toBeVisible({ timeout: 30_000 });
  await expect(button).toBeEnabled();
  await button.click();
}

export async function expectRunSettled(page: Page, rowIndex: number): Promise<void> {
  expect(await stuckCells(page)).toBe(0);
  await expect(page.locator(`.ag-row[row-index="${rowIndex}"] .animate-spin`)).toHaveCount(0);
  await expect(
    page.locator(`.ag-row[row-index="${rowIndex}"]`).getByRole('button', { name: /^Run row/ }).first()
  ).toBeVisible();
}

export function emailIn(text: string): boolean {
  return EMAIL_RE.test(text);
}

async function waitForKeyList(page: Page): Promise<void> {
  await page.goto('/settings/integrations');
  await expect(page.getByRole('heading', { name: 'Integrations and keys', level: 2 })).toBeVisible();
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0, { timeout: 30_000 });
  const failed = page.getByText('Could not load the integration list');
  if (await failed.isVisible()) {
    throw new Error('the integrations page could not load keys');
  }
}

export function richApiRow(page: Page): Locator {
  return page.getByRole('row').filter({ has: page.getByText('RichAPI', { exact: true }) })
    .filter({ has: page.getByRole('button', { name: 'Manage' }) });
}

/** Settings → Integrations. Replaces an existing RichAPI row instead of adding a second one. */
export async function connectRichApi(page: Page, key: string): Promise<void> {
  await waitForKeyList(page);
  const existing = richApiRow(page);
  const replacing = (await existing.count()) > 0;
  if (replacing) {
    await existing.getByRole('button', { name: 'Manage' }).click();
    await page.getByRole('menuitem', { name: 'Replace' }).click();
  } else {
    await page.getByRole('button', { name: 'Add key' }).first().click();
  }
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  if (!replacing) {
    const provider = dialog.locator('#kp-p');
    await expect(provider).toBeVisible({ timeout: 30_000 });
    const tag = await provider.evaluate((el) => el.tagName);
    if (tag === 'SELECT') {
      await provider.selectOption({ label: 'RichAPI' });
    } else {
      await expect(provider).toHaveText('RichAPI');
    }
  }
  await dialog.getByLabel(/^(API key|Replace key)$/).fill(key);
  const save = dialog.getByRole('button', { name: 'Save and test' });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(page.getByText(/RichAPI key (added|replaced)/)).toBeVisible({ timeout: 30_000 });
  await expect(richApiRow(page)).toBeVisible();
}

/** Removes the workspace RichAPI key so a later no-key test still sees the empty state. */
export async function removeRichApi(page: Page): Promise<void> {
  await waitForKeyList(page);
  const row = richApiRow(page);
  if ((await row.count()) === 0) {
    return;
  }
  await row.getByRole('button', { name: 'Manage' }).click();
  await page.getByRole('menuitem', { name: 'Remove', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('heading', { name: /Remove the RichAPI key/ })).toBeVisible();
  const confirm = dialog.getByRole('button', { name: 'Remove key' });
  await expect(confirm).toBeEnabled({ timeout: 30_000 });
  await confirm.click();
  await expect(page.getByText('RichAPI key removed.')).toBeVisible({ timeout: 30_000 });
  await expect(row).toHaveCount(0);
}

type WorkbookRow = { id: string; name: string };

/** Deletes workbooks whose name is exactly `name`, so a template clone can be repeated. */
export async function deleteWorkbooksNamed(page: Page, name: string): Promise<void> {
  const listed = await body<WorkbookRow[] | { workbooks?: WorkbookRow[] }>(
    await api(page.request).get(`/workbooks?search=${encodeURIComponent(name)}&limit=100`)
  );
  const rows = Array.isArray(listed) ? listed : (listed.workbooks ?? []);
  const ids = rows.filter((row) => row.name === name).map((row) => row.id);
  if (ids.length > 0) {
    await deleteWorkbooks(page, ids);
  }
}
