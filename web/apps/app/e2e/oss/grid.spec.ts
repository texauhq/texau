import { expect, test, type Page } from '@playwright/test';
import {
  Bin,
  addRows,
  addEchoColumn,
  addTextColumn,
  api,
  apiUrl,
  body,
  cell,
  columnIdOf,
  createTable,
  createWorkbook,
  getRows,
  openTable,
  seedColumn,
  setCell,
  typeIntoCell,
  uniqueName,
} from './helpers';

// The table grid is AG Grid. Rows carry `row-index`, cells carry `col-id` (the column id).
// Setup (tables, columns, rows) goes through the API; each test drives one grid flow.

let workbookId = '';
let bin: Bin;

test.beforeEach(async ({ request }) => {
  bin = new Bin();
  ({ workbookId } = await createWorkbook(request, uniqueName('grid')));
  bin.workbook(workbookId);
});

test.afterEach(async ({ playwright }) => {
  await bin?.empty(playwright);
});

const bodyRows = (page: Page) => page.locator('.ag-center-cols-container .ag-row');

/** A blank table with one text column named Name. */
async function tableWithName(page: Page, label: string): Promise<{ tableId: string; nameId: string }> {
  const { tableId } = await createTable(page, workbookId, `${label}-${Date.now()}`, { blank: true });
  const nameId = await addTextColumn(page, tableId, 'Name');
  return { tableId, nameId };
}

async function applyNameFilter(page: Page, value: string): Promise<void> {
  await page.getByRole('button', { name: 'Filter', exact: false }).first().click();
  const panel = page.getByRole('region', { name: 'Filters', exact: true });
  await panel.getByRole('button', { name: 'Add rule' }).click();
  // A new rule starts on the first column (Name, the only one) with its first operator.
  await panel.getByRole('textbox', { name: 'Value' }).fill(value);
}

/**
 * A fetch loop is a negative: the only way to see it is to watch for a while. One bounded
 * window in one place (not networkidle, which the open SSE stream would prevent).
 */
async function observeQuiet(page: Page): Promise<void> {
  await page.waitForTimeout(3_000);
}

test('keeps row controls in view and restores only deferred pins after resizing', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'row-gutter');
  await seedColumn(page, tableId, nameId, ['A wide first field with a long value that cannot fit beside the pinned row controls', 'Second row']);
  const processor = await body<{ id: string }>(await api(page.request).post(`/tables/${tableId}/columns`, {
    displayName: 'Processor',
    columnType: 'processor',
    dataType: 'json',
    processorConfig: {
      http_endpoint: { method: 'GET', url: 'https://example.invalid/' },
      run_settings: { auto_trigger: false },
    },
  }));

  let runs = 0;
  await page.route(/\/tables\/[^/]+\/run\/?(?:\?.*)?$/, async (route) => {
    if (route.request().method() === 'POST') {
      runs++;
      await route.abort();
    } else {
      await route.continue();
    }
  });

  const pinnedHeaders = page.locator('.ag-pinned-left-header .ag-header-cell[col-id]');
  const pinnedIds = () => pinnedHeaders.evaluateAll(headers => headers
    .map(header => ({ id: header.getAttribute('col-id'), left: header.getBoundingClientRect().left }))
    .sort((a, b) => a.left - b.left)
    .map(header => header.id));
  const gutter = ['rowNumber', 'rowSelect', 'rowActions'];
  const actionCell = page.locator('.ag-pinned-left-cols-container [row-index="0"] [col-id="rowActions"]');
  const history = actionCell.getByRole('button', { name: 'Row history for row 1' });
  const firstCheckbox = page.getByRole('checkbox', { name: 'Select row 1' });

  await page.setViewportSize({ width: 375, height: 800 });
  await openTable(page, workbookId, tableId);
  await expect.poll(async () => (await pinnedIds()).slice(0, 3)).toEqual(gutter);
  await expect.poll(pinnedIds).not.toContain(nameId);
  await expect(history).toBeVisible();
  expect(await history.evaluate(button => Number(getComputedStyle(button).opacity))).toBeGreaterThan(0);
  expect(await history.evaluate(button => button.getBoundingClientRect().right)).toBeLessThanOrEqual(375);
  const height = await actionCell.evaluate(cell => cell.getBoundingClientRect().height);
  await history.hover();
  await history.focus();
  expect(await actionCell.evaluate(cell => cell.getBoundingClientRect().height)).toBe(height);

  await history.click();
  const historyDialog = page.getByRole('dialog', { name: 'Row history' });
  await expect(historyDialog).toBeVisible();
  await expect(historyDialog.getByText('Row 1', { exact: true })).toBeVisible();
  await historyDialog.getByRole('button', { name: 'Close' }).click();
  await expect(history).toBeFocused();
  await expect(firstCheckbox).toHaveAttribute('aria-checked', 'false');
  await firstCheckbox.click();
  await expect(page.getByRole('checkbox', { name: 'Select all rows' })).toHaveAttribute('aria-checked', 'mixed');
  await expect(bodyRows(page).first().locator(`[col-id="${nameId}"]`)).toHaveClass(/texau-row-selected/);
  await firstCheckbox.click();

  await page.setViewportSize({ width: 1280, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, nameId]);
  await page.setViewportSize({ width: 375, height: 800 });
  await expect.poll(pinnedIds).toEqual(gutter);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, nameId]);

  const togglePin = async (id: string, label: string, item: 'Pin column' | 'Unpin column') => {
    await page.locator(`.ag-header-cell[col-id="${id}"]`).getByRole('button', { name: `Column options for ${label}` }).click();
    await page.getByRole('menuitem', { name: item, exact: true }).click();
  };
  const processorHeader = page.locator(`.ag-header-cell[col-id="${processor.id}"]`);
  const processorWidth = () => processorHeader.evaluate(header => header.getBoundingClientRect().width);
  const resizeProcessor = async (target: number) => {
    const shrinking = (await processorWidth()) > target;
    const key = shrinking ? 'Alt+ArrowLeft' : 'Alt+ArrowRight';
    const atTarget = async () => shrinking ? (await processorWidth()) <= target : (await processorWidth()) >= target;
    for (let i = 0; i < 80 && !(await atTarget()); i++) await processorHeader.press(key);
    await expect.poll(atTarget).toBe(true);
  };
  await togglePin(processor.id, 'Processor', 'Pin column');
  await expect.poll(pinnedIds).toEqual([...gutter, nameId, processor.id]);
  await resizeProcessor(200);
  const wideProcessor = await processorWidth();

  const chromeWidth = await page.locator('.ag-body').evaluate(body => window.innerWidth - body.clientWidth);
  const pinsWidth = await pinnedHeaders.evaluateAll(headers => headers.reduce((width, header) => width + header.getBoundingClientRect().width, 0));
  // Leave room for either pin alone and less than 50 px for scrolling if both stay pinned.
  const onePinWidth = Math.floor(chromeWidth + pinsWidth + 50 - 35);
  await page.setViewportSize({ width: onePinWidth, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, processor.id]);
  await resizeProcessor(wideProcessor - 60);
  await expect.poll(pinnedIds).toEqual([...gutter, nameId, processor.id]);

  await page.setViewportSize({ width: 1280, height: 800 });
  await resizeProcessor(wideProcessor);
  await page.setViewportSize({ width: onePinWidth, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, processor.id]);
  await togglePin(processor.id, 'Processor', 'Unpin column');
  await expect.poll(pinnedIds).toEqual([...gutter, nameId]);
  await page.setViewportSize({ width: 1280, height: 800 });
  await togglePin(processor.id, 'Processor', 'Pin column');
  await expect.poll(pinnedIds).toEqual([...gutter, nameId, processor.id]);

  await page.setViewportSize({ width: 375, height: 800 });
  await expect.poll(async () => (await pinnedIds()).slice(0, 3)).toEqual(gutter);
  await expect.poll(pinnedIds).not.toContain(nameId);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, nameId, processor.id]);

  await page.setViewportSize({ width: 375, height: 800 });
  await expect.poll(async () => (await pinnedIds()).slice(0, 3)).toEqual(gutter);
  await expect.poll(pinnedIds).not.toContain(nameId);
  await togglePin(nameId, 'Name', 'Unpin column');
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, processor.id]);

  for (const [density, height] of [['Compact', 30], ['Comfortable', 44]] as const) {
    await page.getByRole('button', { name: /^Columns\b/ }).click();
    await page.getByRole('group', { name: 'Row height' }).getByRole('button', { name: density }).click();
    await page.getByRole('button', { name: 'Close columns panel' }).click();
    const rowHeight = () => actionCell.evaluate(cell => cell.closest('.ag-row')?.getBoundingClientRect().height);
    await expect.poll(rowHeight).toBe(height);
    await history.hover();
    await history.focus();
    await expect.poll(rowHeight).toBe(height);
  }

  const open = actionCell.getByRole('button', { name: 'Open row 1' });
  const run = actionCell.getByRole('button', { name: /^Run row 1/ });
  await actionCell.click({ position: { x: 2, y: 2 } });
  await page.mouse.move(0, 0);
  await page.keyboard.press('Tab');
  await expect(run).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(open).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(history).toBeFocused();
  await expect(page.getByRole('tooltip', { name: 'Row history for row 1' })).toBeVisible();
  await page.keyboard.press('Space');
  await expect(historyDialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(historyDialog).toBeHidden();
  await expect(history).toBeFocused();
  await open.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByText('Row 1 of 2')).toBeVisible();
  await expect(firstCheckbox).toHaveAttribute('aria-checked', 'false');
  expect(runs).toBe(0);

  await page.getByRole('region', { name: 'Row details' }).getByRole('button', { name: 'Close', exact: true }).click();
  await togglePin(nameId, 'Name', 'Pin column');
  await expect.poll(pinnedIds).toEqual([...gutter, nameId, processor.id]);
  await page.setViewportSize({ width: 375, height: 800 });
  await expect.poll(pinnedIds).not.toContain(nameId);
  await page.locator(`.ag-header-cell[col-id="${nameId}"]`).getByRole('button', { name: 'Column options for Name' }).click();
  await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();
  await page.getByRole('button', { name: 'Delete column', exact: true }).click();
  await expect(page.locator(`.ag-header-cell[col-id="${nameId}"]`)).toHaveCount(0);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect.poll(pinnedIds).toEqual([...gutter, processor.id]);
});

test('Escape returns to the row actions cell after the history opener is recycled', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'history-focus');
  await seedColumn(page, tableId, nameId, ['First row']);
  await addRows(page, tableId, 79);
  await openTable(page, workbookId, tableId);
  const actionCell = page.locator('.ag-pinned-left-cols-container [row-index="0"] [col-id="rowActions"]');
  const history = actionCell.getByRole('button', { name: 'Row history for row 1' });
  const dialog = page.getByRole('dialog', { name: 'Row history' });

  await expect(actionCell).toBeVisible();
  await actionCell.click({ position: { x: 2, y: 2 } });
  await page.mouse.move(0, 0);
  await page.keyboard.press('Tab');
  await page.keyboard.press('Tab');
  await expect(history).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(dialog).toBeVisible();

  // Move AG Grid's logical focus off row 1 so it can leave the rendered rows.
  await page.locator('.ag-pinned-left-cols-container [row-index="1"] [col-id="rowNumber"]').dispatchEvent('mousedown', { button: 0 });
  await page.locator('.ag-body-viewport').evaluate(viewport => { viewport.scrollTop = 850; });
  await expect(actionCell.locator('button[aria-label="Row history for row 1"]')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect.poll(() => actionCell.evaluate(cell => document.activeElement === cell
    ? 'row actions cell'
    : document.activeElement?.outerHTML.slice(0, 200))).toBe('row actions cell');
});

test('UI-tbl-03 add 3 rows and they persist after a reload', async ({ page }) => {
  const { tableId } = await tableWithName(page, 'add-rows');
  await openTable(page, workbookId, tableId);

  // A custom count lives in the menu next to Add row (AddRowControls.tsx).
  await page.getByRole('button', { name: 'More ways to add rows' }).click();
  await page.getByRole('spinbutton', { name: 'Number of rows to add' }).fill('3');
  await page.getByRole('menu').getByRole('button', { name: 'Add', exact: true }).click();
  await expect(bodyRows(page)).toHaveCount(3);

  await page.reload();
  await expect(page.locator('.ag-root')).toBeVisible();
  await expect(bodyRows(page)).toHaveCount(3);
  expect((await getRows(page, tableId)).total).toBe(3);
});

test('UI-tbl-04 edit a cell and see the value after a reload', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'edit-cell');
  await seedColumn(page, tableId, nameId, ['before']);
  await openTable(page, workbookId, tableId);

  const target = await cell(page, 0, 'Name');
  await expect(target).toContainText('before');
  await typeIntoCell(page, target, 'after');
  await expect(target).toContainText('after');

  await expect.poll(async () => (await getRows(page, tableId)).rows[0]?.[nameId]?.value).toBe('after');
  await page.reload();
  await expect(await cell(page, 0, 'Name')).toContainText('after');
});

test('[QA16] row details and selection tools stay usable at narrow widths', async ({ page }) => {
  test.setTimeout(35_000);
  const { tableId, nameId } = await tableWithName(page, 'row-details');
  await seedColumn(page, tableId, nameId, ['First', 'Second', 'Third']);
  const runs: string[] = [];
  page.on('request', request => {
    if (request.method() === 'POST' && /\/tables\/[^/]+\/run\/?$/.test(new URL(request.url()).pathname)) {
      runs.push(request.url());
    }
  });
  await openTable(page, workbookId, tableId);
  // The 1399 px recording at 125% zoom leaves about 1119 CSS pixels.
  for (const width of [1536, 1399, 1280, 1119]) {
    await page.setViewportSize({ width, height: 754 });
    await page.getByRole('button', { name: 'Open row 1', exact: true }).press('Enter');
    await expect(page.getByText('Row 1 of 3', { exact: true })).toBeVisible();

    const first = page.getByRole('checkbox', { name: 'Select row 1' });
    const second = page.getByRole('checkbox', { name: 'Select row 2' });
    await first.press('Space');
    await expect(first).toHaveAttribute('aria-checked', 'true');
    const run = page.locator('[data-tour="run-table-btn"]');
    await expect(run).toBeDisabled();

    for (const count of [1, 2]) {
      if (count === 2) await second.press('Space');
      const name = `Delete ${count} ${count === 1 ? 'row' : 'rows'}`;
      const direct = page.getByRole('button', { name, exact: true });
      const overflow = page.getByRole('button', { name: 'More table tools' });
      const usesOverflow = !(await direct.isVisible());
      const status = page.getByText(`${count} ${count === 1 ? 'row' : 'rows'} selected`, { exact: true });
      const trigger = usesOverflow ? overflow : direct;
      expect(await trigger.evaluate(button => {
        const { x, y, width, height } = button.getBoundingClientRect();
        return button.contains(document.elementFromPoint(x + width / 2, y + height / 2));
      })).toBe(true);
      const control = await trigger.boundingBox();
      const neighbor = await (await status.isVisible() ? status : run).boundingBox();
      expect(control && neighbor).toBeTruthy();
      if (control && neighbor) {
        const overlap = Math.max(0, Math.min(control.x + control.width, neighbor.x + neighbor.width) - Math.max(control.x, neighbor.x))
          * Math.max(0, Math.min(control.y + control.height, neighbor.y + neighbor.height) - Math.max(control.y, neighbor.y));
        expect(overlap).toBe(0);
      }

      if (usesOverflow) {
        await overflow.press('Enter');
        const item = page.getByRole('menuitem', { name, exact: true });
        await expect(item).toBeVisible();
        await item.press('Enter');
      } else {
        await direct.press('Enter');
      }
      const confirmation = page.getByRole('alertdialog');
      await expect(confirmation).toBeVisible();
      await confirmation.getByRole('button', { name: 'Cancel' }).press('Enter');
    }

    await first.press('Space');
    await second.press('Space');
    await page.getByRole('button', { name: 'Close', exact: true }).press('Enter');
  }
  expect(runs).toEqual([]);
});

test('UI-tbl-05 paste a 2x2 block into the grid', async ({ page, context }) => {
  // Clipboard paste and range selection are AG Grid Enterprise features. Self-host images are
  // built without a licence key and alias the enterprise package to a stub,
  // so there is nothing to paste into there. Run with E2E_GRID_ENTERPRISE=1 against a licensed build.
  test.skip(process.env.E2E_GRID_ENTERPRISE !== '1', 'needs the AG Grid Enterprise build');
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);

  const { tableId, nameId } = await tableWithName(page, 'paste');
  const otherId = await addTextColumn(page, tableId, 'Other');
  await seedColumn(page, tableId, nameId, ['', '']);
  await openTable(page, workbookId, tableId);

  await page.evaluate(() => navigator.clipboard.writeText('a1\tb1\na2\tb2'));
  await (await cell(page, 0, 'Name')).click();
  await page.keyboard.press('ControlOrMeta+V');

  await expect.poll(async () => {
    const { rows } = await getRows(page, tableId);
    return [rows[0]?.[nameId]?.value, rows[0]?.[otherId]?.value, rows[1]?.[nameId]?.value, rows[1]?.[otherId]?.value];
  }).toEqual(['a1', 'b1', 'a2', 'b2']);
});

test('[QA17] paste expands one row to ten in the OSS grid', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const { tableId, nameId } = await tableWithName(page, 'paste-oss');
  const otherId = await addTextColumn(page, tableId, 'Other');
  const values = Array.from({ length: 10 }, (_, index) => [`row-${index}`, `value-${index}`]);
  await seedColumn(page, tableId, nameId, ['original']);
  await openTable(page, workbookId, tableId);
  await page.evaluate(text => navigator.clipboard.writeText(text),
    values.map(row => row.join('\t')).join('\n'));
  await (await cell(page, 0, 'Name')).click();
  await page.keyboard.press('ControlOrMeta+V');

  const saved = async () => {
    const { rows } = await getRows(page, tableId);
    return rows.map(row => [row[nameId]?.value, row[otherId]?.value]);
  };
  await expect.poll(saved).toEqual(values);
  await page.reload();
  await expect(await cell(page, 9, 'Other')).toContainText('value-9');
  expect(await saved()).toEqual(values);
});

test('UI-tbl-07 clear a cell', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'clear-cell');
  // Two rows: on Enterprise a one-row table makes any single-cell range "all rows", and
  // suppressKeyboardEvent (AGDataTable.tsx:272) then swallows Delete.
  await seedColumn(page, tableId, nameId, ['to be cleared', 'stays']);
  await openTable(page, workbookId, tableId);

  const target = await cell(page, 0, 'Name');
  await expect(target).toContainText('to be cleared');
  await target.click();
  // AGDataTable only intercepts Delete for processor cells (suppressKeyboardEvent), so the grid's own Delete clears a plain cell.
  await page.keyboard.press('Delete');

  await expect.poll(async () => (await getRows(page, tableId)).rows[0]?.[nameId]?.value ?? null).toBeNull();
  await expect(target).not.toContainText('to be cleared');
});

test('UI-tbl-16 sort a column', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'sort');
  await seedColumn(page, tableId, nameId, ['bravo', 'alpha', 'charlie']);
  await openTable(page, workbookId, tableId);

  const header = page.locator(`.ag-header-cell[col-id="${nameId}"]`);
  // The header menu trigger is FieldTypeDropdown's icon-only Button, labelled via triggerLabel
  // (21b7bf51 added the label).
  await header.getByRole('button', { name: 'Column options' }).click();
  await page.getByRole('menuitem', { name: 'Sort A to Z' }).click();

  await expect(await cell(page, 0, 'Name')).toContainText('alpha');
  await expect(await cell(page, 2, 'Name')).toContainText('charlie');
});

test('UI-tbl-17 filter rows by a value', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'filter');
  await seedColumn(page, tableId, nameId, ['keep', 'drop', 'drop']);
  await openTable(page, workbookId, tableId);
  await expect(bodyRows(page)).toHaveCount(3);

  await applyNameFilter(page, 'keep');
  await expect(bodyRows(page)).toHaveCount(1);
  await expect(await cell(page, 0, 'Name')).toContainText('keep');
});

test('table panels fit on phones and preserve an in-progress edit through resizing', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'mobile-panels');
  await seedColumn(page, tableId, nameId, Array.from({ length: 30 }, (_, index) => `Lead ${index + 1}`));
  let cellWrites = 0;
  page.on('request', (request) => {
    if (request.method() === 'PATCH' && new URL(request.url()).pathname.endsWith(`/tables/${tableId}/cell`)) {
      cellWrites++;
    }
  });
  await page.setViewportSize({ width: 375, height: 640 });
  await openTable(page, workbookId, tableId);
  const more = page.getByRole('button', { name: 'More table tools' });
  const viewport = page.locator('.ag-body-viewport');
  await viewport.evaluate((el) => { el.scrollTop = 34; });
  await expect.poll(() => viewport.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  const scrollTop = await viewport.evaluate((el) => el.scrollTop);

  for (const [item, title] of [
    ['Filter', 'Filters'], ['Columns', 'Columns'], ['Actions', 'Actions'], ['Add column', 'Add column'],
  ] as const) {
    await more.click();
    await page.getByRole('menuitem', { name: item, exact: true }).click();
    const sheet = page.getByRole('dialog', { name: title, exact: true });
    const close = sheet.getByRole('button', { name: /^Close/ });
    await expect(close).toHaveCount(1);
    await expect.poll(async () => {
      const box = await close.boundingBox();
      return box === null ? Infinity : box.x + box.width;
    }).toBeLessThanOrEqual(375);
    if (item === 'Filter') {
      const last = sheet.getByRole('button', { name: 'Clear', exact: true });
      await last.focus();
      await page.keyboard.press('Tab');
      await expect(close).toBeFocused();
      await page.keyboard.press('Shift+Tab');
      await expect(last).toBeFocused();
      await sheet.getByRole('button', { name: 'Add rule' }).click();
      await sheet.getByRole('combobox', { name: 'Operator' }).click();
      await expect(page.getByRole('listbox')).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('listbox')).toHaveCount(0);
      await expect(sheet).toBeVisible();
    }
    if (item === 'Columns') {
      await sheet.getByRole('textbox', { name: 'Search columns' }).fill('Name');
      await page.setViewportSize({ width: 1280, height: 640 });
      const dock = page.getByRole('region', { name: 'Columns', exact: true });
      await expect(dock.getByRole('textbox', { name: 'Search columns' })).toHaveValue('Name');
      await page.setViewportSize({ width: 375, height: 640 });
      await expect(sheet.getByRole('textbox', { name: 'Search columns' })).toHaveValue('Name');
    }
    await page.keyboard.press('Escape');
    await expect(sheet).toHaveCount(0);
    await expect(more).toBeFocused();
    await expect.poll(() => viewport.evaluate((el) => el.scrollTop)).toBe(scrollTop);
  }

  await viewport.evaluate((el) => { el.scrollTop = 0; });
  const openRow = page.getByRole('button', { name: 'Open row 1', exact: true });
  await openRow.focus();
  await openRow.press('Enter');
  const row = page.getByRole('dialog', { name: 'Row details' });
  await expect(row.getByRole('button', { name: 'Close', exact: true })).toBeVisible();
  await row.getByRole('button', { name: /^Next row/ }).click();
  const field = row.getByRole('textbox', { name: 'Name' });
  await expect(field).toHaveValue('Lead 2');
  await field.fill('Pending lead');
  await page.setViewportSize({ width: 1280, height: 640 });
  const dockField = page.getByRole('region', { name: 'Row details' })
    .getByRole('textbox', { name: 'Name' });
  await expect(dockField).toHaveValue('Pending lead');
  await page.setViewportSize({ width: 375, height: 640 });
  await expect(field).toHaveValue('Pending lead');
  await expect(field).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(field).toHaveValue('Lead 2');
  await page.keyboard.press('Escape');
  await expect(row).toHaveCount(0);
  await expect(openRow).toBeFocused();
  expect(cellWrites).toBe(0);
  expect((await getRows(page, tableId)).rows[1]?.[nameId]?.value).toBe('Lead 2');

  await openRow.press('Enter');
  await field.fill('Updated lead');
  await row.getByRole('button', { name: 'Close', exact: true }).focus();
  await expect.poll(async () => (await getRows(page, tableId)).rows[0]?.[nameId]?.value)
    .toBe('Updated lead');
  expect(cellWrites).toBe(1);
  await page.keyboard.press('Escape');
  await expect(row).toHaveCount(0);

  await page.setViewportSize({ width: 1280, height: 640 });
  const importCsv = page.getByRole('button', { name: 'Import CSV', exact: true });
  await importCsv.click();
  const csvDialog = page.getByRole('dialog', { name: /import/i });
  await expect(csvDialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(csvDialog).toHaveCount(0);
  await expect(importCsv).toBeFocused();

  const filter = page.getByRole('button', { name: /^Filter\b/ }).first();
  await filter.click();
  const dock = page.getByRole('region', { name: 'Filters', exact: true });
  await dock.getByRole('button', { name: 'Add rule' }).click();
  await dock.getByRole('combobox', { name: 'Operator' }).click();
  await expect(page.getByRole('listbox')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('listbox')).toHaveCount(0);
  await expect(dock).toBeVisible();
  await dock.getByRole('button', { name: 'Close filters panel' }).press('Escape');
  await expect(dock).toHaveCount(0);
  await expect(filter).toBeFocused();
});

test('selected column actions stay inside the bottom-right viewport corner', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'column-context-menu');
  await seedColumn(page, tableId, nameId, ['Lead']);
  await page.setViewportSize({ width: 375, height: 640 });
  await openTable(page, workbookId, tableId);
  const header = page.locator(`.ag-header-cell[col-id="${nameId}"]`);
  await header.focus();
  await header.locator('[class*="texau-col-name"]').dispatchEvent('contextmenu', {
    clientX: 374,
    clientY: 639,
    button: 2,
    bubbles: true,
  });
  const menu = page.getByRole('menu', { name: 'Selected column actions' });
  await expect(menu).toBeVisible();
  await expect.poll(async () => {
    const box = await menu.boundingBox();
    return !!box && box.x >= 12 && box.y >= 12 && box.x + box.width <= 363 && box.y + box.height <= 628;
  }).toBe(true);
  await page.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
  await expect(header).toBeFocused();
});

test('a formula opened from the column menu has a touch close while loading', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'formula-close');
  await seedColumn(page, tableId, nameId, ['Sample']);
  await page.setViewportSize({ width: 375, height: 640 });
  await openTable(page, workbookId, tableId);
  await expect(page.getByRole('gridcell', { name: 'Sample' })).toBeVisible();
  await page.getByRole('button', { name: 'Column options for Name' }).click({ timeout: 10_000 });
  await page.getByRole('menuitem', { name: 'Insert 1 column right' }).press('ArrowRight', { timeout: 10_000 });
  const formula = page.getByRole('menuitem', { name: 'Formula column' });
  await expect(formula).toBeVisible();

  let releaseLoad!: () => void;
  const holdLoad = new Promise<void>((resolve) => { releaseLoad = resolve; });
  await page.route(`${apiUrl}/tables/${tableId}`, async (route) => {
    await holdLoad;
    await route.continue();
  });
  try {
    await formula.click({ timeout: 10_000 });
    const sheet = page.getByRole('dialog', { name: 'Actions' });
    await expect(sheet.getByText('Loading table columns...')).toBeVisible();
    await sheet.getByRole('button', { name: 'Close', exact: true }).click();
    await expect(sheet).toHaveCount(0);
  } finally {
    releaseLoad();
  }
});

test('UI-tbl-19 search narrows the rows and clearing restores them', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'search');
  await seedColumn(page, tableId, nameId, ['alpha', 'beta', 'gamma']);
  await openTable(page, workbookId, tableId);
  await expect(bodyRows(page)).toHaveCount(3);

  const box = page.getByPlaceholder('Search rows');
  await box.fill('bet');
  await box.press('Enter');
  await expect(bodyRows(page)).toHaveCount(1);

  await page.getByRole('button', { name: 'Clear search' }).click();
  await expect(bodyRows(page)).toHaveCount(3);
});

test('UI-tbl-18 save the current filter as a view', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'views');
  await seedColumn(page, tableId, nameId, ['keep', 'drop']);
  await openTable(page, workbookId, tableId);

  await applyNameFilter(page, 'keep');
  await expect(bodyRows(page)).toHaveCount(1);

  // The trigger is found by its title: its accessible name is "Views" (plus the count once a view
  // exists), and a name match would also hit the sheet tab of this table, which is called views-<id>.
  const viewsMenu = page.getByTitle('Saved views', { exact: true });
  const viewName = `view-${Date.now()}`;
  await viewsMenu.click();
  await page.getByRole('menuitem', { name: 'Save current as view' }).click();
  await page.getByPlaceholder('e.g. Hot leads').fill(viewName);
  await page.getByRole('button', { name: 'Save view' }).click();

  await viewsMenu.click();
  await expect(page.getByRole('menuitem', { name: viewName })).toBeVisible();
  const views = await body<unknown[]>(await api(page.request).get(`/tables/${tableId}/views`));
  expect(views).toHaveLength(1);
});

test('UI-tbl-02 empty and one-row tables render with no fetch loop', async ({ page }) => {
  const empty = await tableWithName(page, 'empty');
  const hits: string[] = [];
  page.on('request', (req) => {
    if (req.url().includes(`/tables/${empty.tableId}/data`)) {
      hits.push(req.url());
    }
  });
  await openTable(page, workbookId, empty.tableId);
  await observeQuiet(page);
  expect(hits.length).toBeLessThanOrEqual(2);
  await expect(bodyRows(page)).toHaveCount(0);

  const one = await tableWithName(page, 'one-row');
  await addRows(page, one.tableId, 1);
  const hitsOne: string[] = [];
  page.on('request', (req) => {
    if (req.url().includes(`/tables/${one.tableId}/data`)) {
      hitsOne.push(req.url());
    }
  });
  await openTable(page, workbookId, one.tableId);
  await expect(bodyRows(page)).toHaveCount(1);
  expect(hitsOne.length).toBeGreaterThanOrEqual(1);
  await observeQuiet(page);
  expect(hitsOne.length).toBeLessThanOrEqual(2);
});

test('UI-tbl-31 a 10 KB JSON cell renders and the page still loads', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'big-cell');
  const big = JSON.stringify({ items: Array.from({ length: 400 }, (_, i) => ({ k: `value-${i}`, n: i })) });
  expect(big.length).toBeGreaterThan(10_000);
  await seedColumn(page, tableId, nameId, [big]);

  const started = Date.now();
  await openTable(page, workbookId, tableId);
  const target = await cell(page, 0, 'Name');
  await expect(target).toContainText('{"items"');
  expect(Date.now() - started).toBeLessThan(30_000);
  expect((await getRows(page, tableId, 'page=1&limit=100')).total).toBe(1);
  // The id is only used to make sure the column the cell sits in is the one seeded.
  expect(await columnIdOf(page, tableId, 'Name')).toBe(nameId);
});

test('[QA05] decimals survive reload and only explicit edits write', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'decimal');
  const amount = await addTextColumn(page, tableId, 'Amount', 'number');
  await seedColumn(page, tableId, amount, [37]);
  await seedColumn(page, tableId, nameId, ['original']);
  await openTable(page, workbookId, tableId);

  const writes: unknown[] = [];
  page.on('request', (request) => {
    if (request.method() === 'PATCH' && new URL(request.url()).pathname.endsWith(`/tables/${tableId}/cell`)) {
      writes.push(request.postDataJSON().value);
    }
  });

  for (const [text, value] of [['37.125', 37.125], ['-0.5', -0.5], ['0', 0]] as const) {
    await typeIntoCell(page, await cell(page, 0, 'Amount'), text);
    await expect.poll(async () => (await getRows(page, tableId)).rows[0][amount]?.value).toBe(value);
    await page.reload();
    await expect(await cell(page, 0, 'Amount')).toBeVisible();
  }

  const target = await cell(page, 0, 'Amount');
  await target.dblclick();
  await target.locator('input').fill('124');
  await page.keyboard.press('Escape');
  await typeIntoCell(page, target, '9007199254740993');
  expect(writes).toEqual([37.125, -0.5, 0]);

  await target.dblclick();
  await target.locator('input').fill('');
  await page.keyboard.press('Enter');
  await expect.poll(async () => (await getRows(page, tableId)).rows[0][amount]?.value ?? null).toBeNull();
  expect(writes).toEqual([37.125, -0.5, 0, null]);

  await typeIntoCell(page, await cell(page, 0, 'Name'), '9007199254740993');
  await expect.poll(async () => (await getRows(page, tableId)).rows[0][nameId]?.value).toBe('9007199254740993');
});

test('[QA127] copying a row only takes inputs from this table', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'row-copy');
  const [source] = await seedColumn(page, tableId, nameId, ['Acme']);
  const other = await tableWithName(page, 'other');
  const http = api(page.request);
  const copy = { count: 1, sourceRowId: source.id };
  expect((await http.post(`/tables/${other.tableId}/rows`, copy)).status()).toBe(404);
  expect((await http.post(`/tables/${tableId}/rows`, { ...copy, count: 2 })).status()).toBe(400);
  expect((await getRows(page, other.tableId)).total).toBe(0);
  expect((await getRows(page, tableId)).total).toBe(1);
});

test('[QA127] duplicate row and column preserve inputs and formulas without a run', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'duplicate');
  const [source] = await seedColumn(page, tableId, nameId, ['Acme']);
  const echoId = await addEchoColumn(page, tableId, nameId);
  await setCell(page, tableId, source.id, echoId, 'manual result');
  await openTable(page, workbookId, tableId);
  const runs: string[] = [];
  page.on('request', req => {
    if (req.method() === 'POST' && req.url().endsWith('/run')) runs.push(req.url());
  });
  await (await cell(page, 0, 'Name')).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Duplicate row' }).click({ timeout: 5000 });
  await expect(await cell(page, 1, 'Name')).toContainText('Acme');
  await page.getByRole('button', { name: 'Column options for Echo', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Duplicate column' }).click({ timeout: 5000 });
  await expect(page.getByRole('button', { name: 'Column options for Echo (Copy)' })).toBeVisible();
  await page.getByRole('button', { name: 'Column options for Name', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Duplicate column' }).click();
  await expect(page.getByRole('button', { name: 'Column options for Name (Copy)' })).toBeVisible();
  await page.reload();
  await expect(await cell(page, 1, 'Name')).toContainText('Acme');
  const copyId = await columnIdOf(page, tableId, 'Echo (Copy)');
  expect(copyId).not.toBe(echoId);
  const config = await body<{ derivedConfig: { formula: string } }>(
    await api(page.request).get(`/tables/${tableId}/columns/${copyId}/config`)
  );
  expect(config.derivedConfig.formula).toContain(nameId);
  const { rows } = await getRows(page, tableId);
  expect(rows).toHaveLength(2);
  expect(rows[0][echoId]?.value).toBe('manual result');
  expect(rows[1][echoId]?.value ?? null).toBeNull();
  expect(rows.every(row => row[copyId]?.value == null)).toBe(true);
  const blankId = await columnIdOf(page, tableId, 'Name (Copy)');
  expect(rows.every(row => row[blankId]?.value == null)).toBe(true);
  expect(runs).toEqual([]);
});

test('[QA127] duplicate action keeps inputs and creates independent empty outputs', async ({ page }) => {
  const { tableId, nameId } = await tableWithName(page, 'copy-action');
  await seedColumn(page, tableId, nameId, ['Hello   there']);
  const http = api(page.request);
  const actionId = '019de73e-7299-793b-adb0-9cce6ea63632';
  const input = { input_text: 'Hello   there' };
  await body(await http.post(`/tables/${tableId}/columns`, {
    displayName: 'Clean', columnType: 'processor', dataType: 'json', actionId,
    processorConfig: { input_mapping: input, output_mapping: { normalized_text: true } },
  }));
  await openTable(page, workbookId, tableId);
  await page.getByRole('button', { name: 'Column options for Clean', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Duplicate column' }).click();
  await expect(page.getByRole('button', { name: 'Column options for Clean (Copy)' })).toBeVisible();
  type Column = {
    id: string;
    actionId?: string;
    parentColumnId?: string;
    processorConfig?: { input_mapping: typeof input; output_mapping: { normalized_text: string } };
  };
  const { columns } = await body<{ columns: Column[] }>(await http.get(`/tables/${tableId}`));
  const actions = columns.filter(col => col.actionId === actionId);
  expect(actions).toHaveLength(2);
  const { rows } = await getRows(page, tableId);
  for (const action of actions) {
    expect(action.processorConfig?.input_mapping).toEqual(input);
    const output = action.processorConfig!.output_mapping.normalized_text;
    expect(columns.find(col => col.id === output)?.parentColumnId).toBe(action.id);
    expect(rows[0][output]?.value ?? null).toBeNull();
  }
  const child = actions[0].processorConfig!.output_mapping.normalized_text;
  await setCell(page, tableId, rows[0].id, child, 'Previous output');
  await body(await http.post(`/tables/${tableId}/rows`, { count: 1, sourceRowId: rows[0].id }));
  const saved = await getRows(page, tableId);
  expect(saved.rows[0][child]?.value).toBe('Previous output');
  expect(saved.rows[1][nameId]?.value).toBe('Hello   there');
  expect(saved.rows[1][child]?.value ?? null).toBeNull();
});
