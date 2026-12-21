import { expect, type Locator, type Page, test } from '@playwright/test';
import {
  Bin, addEchoColumn, addTextColumn, createTable, createWorkbook,
  getColumns, getRows, openTable, seedColumn, setCell, shortName, uniqueName, type ApiColumn,
} from './helpers';
import { deleteWorkbooksNamed, panel } from './enrichment-helpers';

// Clones two Official templates from the Templates page into new workbooks.
// Static text columns have no inputs, so only mapped column types are opened.

const bin = new Bin();

const MAPPED_TYPES = new Set(['processor', 'derived', 'datasource', 'out', 'response_data']);

// A click that waits on the whole test budget hides the real failure. Keep each gesture short.
const ACTION_MS = 10_000;

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('UI-tpl-01 clone the first official template with its inputs mapped', async ({ page }) => {
  test.setTimeout(300_000);
  await cloneOfficial(page, 0);
});

test('UI-tpl-02 clone a second official template with its inputs mapped', async ({ page }) => {
  test.setTimeout(300_000);
  await cloneOfficial(page, 1);
});

test('template cards keep Preview and Use in view on a narrow phone', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto('/globalTemplates');
  await expect(page.getByRole('heading', { name: 'Templates', exact: true })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Favourites' })).toBeVisible();
  const panel = page.getByRole('tabpanel', { name: 'Global' });
  const preview = panel.getByRole('button', { name: 'Preview', exact: true }).first();
  const use = panel.getByRole('button', { name: 'Use', exact: true }).first();
  for (const action of [preview, use]) {
    await action.scrollIntoViewIfNeeded();
    await expect(action).toBeInViewport({ ratio: 1 });
  }
});

test('[QA31] a saved template keeps formula dependencies through duplicate, reorder, and move', async ({ page }) => {
  const { workbookId } = await createWorkbook(page, uniqueName('template-source'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'Source', { blank: true });
  const input = await addTextColumn(page, tableId, 'Name');
  await addEchoColumn(page, tableId, input);
  await seedColumn(page, tableId, input, ['source data']);
  await openTable(page, workbookId, tableId);
  await page.getByRole('button', { name: 'Sheet options for Source', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Export as template' }).click();
  const save = page.getByRole('dialog', { name: 'Save Table as Template' });
  await save.getByPlaceholder('Enter template name').fill(shortName('tmpl'));
  const [saveResponse] = await Promise.all([
    page.waitForResponse(response => response.url().endsWith(`/tables/${tableId}/save-as-template`)),
    save.getByRole('button', { name: 'Save Template' }).click(),
  ]);
  expect(saveResponse.ok()).toBe(true);
  const template = await saveResponse.json() as { templateId: string };
  bin.also(http => http.del(`/templates/${template.templateId}`));

  const clones: string[] = [];
  page.on('request', request => {
    if (request.url().endsWith(`/templates/${template.templateId}/clone`)) clones.push(request.url());
  });
  await page.goto(`/globalTemplates/preview/${template.templateId}`);
  const workflow = page.getByRole('tab', { name: 'Workflow', exact: true });
  const table = page.getByRole('tab', { name: 'Table', exact: true });
  await expect(table).toHaveAttribute('aria-selected', 'true');
  await workflow.click();
  const steps = page.getByRole('list', { name: 'Workflow steps' });
  await expect(steps.getByRole('button', { name: 'Name', exact: true })).toBeVisible();
  await steps.getByRole('button', { name: 'Echo', exact: true }).click();
  const details = page.getByRole('complementary', { name: 'Workflow details' });
  await expect(details).toContainText('Name');
  await expect(details.getByText('Open settings')).toHaveCount(0);
  await details.getByRole('button', { name: 'Show in table' }).click();
  await expect(table).toHaveAttribute('aria-selected', 'true');
  await expect(page.getByRole('columnheader').filter({ hasText: 'Echo' })).toBeVisible();
  await workflow.click();
  expect(clones).toHaveLength(0);
  const [cloneResponse] = await Promise.all([
    page.waitForResponse(response => response.url().endsWith(`/templates/${template.templateId}/clone`)),
    page.getByRole('button', { name: 'Use template', exact: true }).click({ timeout: ACTION_MS }),
  ]);
  expect(cloneResponse.ok()).toBe(true);
  expect(clones).toHaveLength(1);
  const clone = await cloneResponse.json() as { workbook_id: string; table_instance_id: string };
  bin.workbook(clone.workbook_id);
  await expect(page).toHaveURL(new RegExp(`/workbooks/${clone.workbook_id}/${clone.table_instance_id}$`));
  await expect(page.locator('.ag-root')).toBeVisible();
  expect(JSON.stringify((await getRows(page, clone.table_instance_id)).rows)).not.toContain("source data");
  const columns = await getColumns(page, clone.table_instance_id);
  const copiedName = columns.find(column => column.displayName === 'Name')!;
  expect(copiedName.id).not.toBe(input);
  const clonedTab = page.locator(`[role="tab"][data-table-id="${clone.table_instance_id}"]`);
  await clonedTab.getByRole('button', { name: /^Sheet options/ }).click();
  await page.getByRole('menuitem', { name: 'Duplicate', exact: true }).click();
  await expect(page.getByText(/^Duplicated as/)).toBeVisible();
  await expect(page).not.toHaveURL(new RegExp(`/${clone.table_instance_id}$`));
  const duplicateId = new URL(page.url()).pathname.split('/').at(-1)!;
  const duplicateTab = page.locator(`[role="tab"][data-table-id="${duplicateId}"]`);
  await expect(duplicateTab).toBeVisible();

  const tabOrder = () => page.locator('[role="tab"][data-table-id]').evaluateAll(tabs => tabs.map(tab => tab.getAttribute('data-table-id')));
  expect(await tabOrder()).toEqual([clone.table_instance_id, duplicateId]);
  const handle = await duplicateTab.getByRole('button').first().boundingBox();
  const target = await clonedTab.boundingBox();
  expect(handle && target).toBeTruthy();
  await page.mouse.move(handle!.x + handle!.width / 2, handle!.y + handle!.height / 2);
  await page.mouse.down();
  await page.mouse.move(target!.x + target!.width / 2, target!.y + target!.height / 2, { steps: 10 });
  await expect(duplicateTab).toHaveAttribute('aria-pressed', 'true');
  // The tabs move optimistically. Reloading before the PATCH completes can cancel it.
  const [savedOrder] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'PATCH' &&
      response.url().endsWith(`/workbooks/${clone.workbook_id}/tables/reorder`), { timeout: ACTION_MS }),
    page.mouse.up(),
  ]);
  expect(savedOrder.ok()).toBe(true);
  await expect.poll(tabOrder).toEqual([duplicateId, clone.table_instance_id]);
  await page.reload();
  await expect.poll(tabOrder).toEqual([duplicateId, clone.table_instance_id]);

  const destinationName = shortName('dest');
  const destination = await createWorkbook(page, destinationName);
  bin.workbook(destination.workbookId);
  const anchor = await createTable(page, destination.workbookId, 'Keep', { blank: true });
  await duplicateTab.getByRole('button', { name: /^Sheet options/ }).click();
  await page.getByRole('menuitem', { name: 'Move to workbook' }).click();
  const move = page.getByRole('dialog', { name: 'Move table to workbook' });
  await move.getByRole('button', { name: destinationName, exact: true }).click();
  await move.getByRole('button', { name: 'Move', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/${destination.workbookId}/${duplicateId}$`));
  await page.reload();
  await expect.poll(tabOrder).toEqual([anchor.tableId, duplicateId]);

  const movedColumns = await getColumns(page, duplicateId);
  const name = movedColumns.find(column => column.displayName === 'Name')!;
  const echo = movedColumns.find(column => column.displayName === 'Echo')!;
  const { rows } = await getRows(page, duplicateId);
  expect(JSON.stringify(rows)).not.toContain('source data');
  if (rows[0]) {
    await setCell(page, duplicateId, rows[0].id, name.id, 'moved');
  } else {
    await seedColumn(page, duplicateId, name.id, ['moved']);
  }
  await page.reload();
  await page.locator('[data-tour="run-table-btn"]').click();
  const run = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?1 row$/ });
  await expect(run).toBeEnabled();
  await run.click();
  await expect.poll(async () => (await getRows(page, duplicateId)).rows[0]?.[echo.id]?.value).toBe('echo-moved');

  await openTable(page, clone.workbook_id, clone.table_instance_id);
  await expect.poll(tabOrder).toEqual([clone.table_instance_id]);
});

async function cloneOfficial(page: Page, index: number): Promise<void> {
  await page.goto('/globalTemplates');
  await expect(page.getByRole('searchbox', { name: 'Search templates' })).toBeVisible();
  await page.getByRole('tab', { name: 'Global', exact: true }).click();
  const global = page.getByRole('tabpanel', { name: 'Global' });
  await expect(global.getByRole('heading', { level: 3 }).first()).toBeVisible({ timeout: 30_000 });

  const cards = global.locator('.break-inside-avoid', {
    has: page.getByText('Official', { exact: true }),
  });
  const card = cards.nth(index);
  await card.scrollIntoViewIfNeeded({ timeout: ACTION_MS });
  await expect(card).toBeVisible();
  const templateName = ((await card.getByRole('heading', { level: 3 }).textContent()) ?? '').trim();
  expect(templateName.length).toBeGreaterThan(0);
  await deleteWorkbooksNamed(page, templateName);

  await card.getByRole('button', { name: 'Use', exact: true }).click({ timeout: ACTION_MS });
  await page.waitForURL(/\/workbooks\/(?!open\/)[^/]+\/[^/]+/, { timeout: 90_000 });
  const [, , workbookId, tableId] = new URL(page.url()).pathname.split('/');
  if (!workbookId || !tableId) {
    throw new Error(`clone of ${templateName} landed on ${page.url()}`);
  }
  bin.workbook(workbookId);
  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });

  await expectInputsMapped(page, tableId, templateName);

  const before = (await getColumns(page, tableId)).map((column) => column.displayName).sort();
  expect(before.length).toBeGreaterThan(0);
  await expectColumnsListed(page, before, templateName);

  await page.reload();
  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });
  const after = (await getColumns(page, tableId)).map((column) => column.displayName).sort();
  expect(after).toEqual(before);
  await expectColumnsListed(page, after, `${templateName} after reload`);

  await recordBrokenMapping(page, templateName);
}

/** Opens every column that can take an input and checks required fields are filled. */
async function expectInputsMapped(page: Page, tableId: string, templateName: string): Promise<void> {
  await waitForHeaders(page);
  const columns = await getColumns(page, tableId);
  const flagged = new Set(await brokenColumnNames(page));
  const targets = columns.filter(
    (column) => MAPPED_TYPES.has(column.columnType) || flagged.has(column.displayName)
  );
  for (const column of targets) {
    await openColumn(page, column, templateName);
  }
}

async function openColumn(page: Page, column: ApiColumn, templateName: string): Promise<void> {
  const header = await headerCell(page, column.id);
  // The menu icon stays faded until the header is hovered.
  await header.hover({ timeout: ACTION_MS });
  const options = header.getByRole('button', { name: 'Column options' });
  await expect(options, `${templateName}: ${column.displayName} has no column menu`).toBeVisible({
    timeout: ACTION_MS,
  });
  await options.click({ timeout: ACTION_MS });
  const edit = page.getByRole('menuitem', { name: /^Edit / });
  await expect(edit.first(), `${templateName}: ${column.displayName} has no edit action`).toBeVisible({
    timeout: ACTION_MS,
  });
  await edit.first().click({ timeout: ACTION_MS });
  const root = await editorSurface(page);
  await expect
    .poll(
      async () => (await root.getByText('Loading…').count()) + (await root.getByText('Loading the column.').count()),
      { timeout: 30_000 }
    )
    .toBe(0);
  const problems = await unmappedRequired(root);
  if (problems.length > 0) {
    throw new Error(`${templateName} / ${column.displayName}: unmapped required input (${problems.join('; ')})`);
  }
  await closeEditor(page, root);
}

/**
 * The row-number gutter lists every column the grid treats as broken.
 * Returns those names, or an empty list when the gutter warning is absent.
 */
async function brokenColumnNames(page: Page): Promise<string[]> {
  const gutter = page
    .locator('.ag-header-cell[col-id="rowActions"]')
    .getByRole('button', { name: 'Broken input mapping', exact: true });
  if ((await gutter.count()) === 0) {
    return [];
  }
  await gutter.first().hover({ timeout: ACTION_MS });
  const tip = page.getByRole('tooltip');
  const shown = await tip
    .waitFor({ state: 'visible', timeout: 5_000 })
    .then(() => true)
    .catch(() => false);
  if (!shown) {
    return [];
  }
  const items = tip.locator('li');
  const count = await items.count();
  const names: string[] = [];
  for (let i = 0; i < count; i++) {
    const name = ((await items.nth(i).textContent()) ?? '').trim();
    if (name) {
      names.push(name);
    }
  }
  await page.locator('.ag-root').hover({ timeout: ACTION_MS });
  return names;
}

/** Records the gutter warning only after the clone, the panels, and the reload have been checked. */
async function recordBrokenMapping(page: Page, templateName: string): Promise<void> {
  const broken = page.getByRole('button', { name: /Broken input mapping/ });
  if ((await broken.count()) === 0) {
    return;
  }
  const names = await brokenColumnNames(page);
  const which = names.length > 0 ? names.join(', ') : 'a column';
  test.fail(
    true,
    `${templateName} shows Broken input mapping on ${which}: a saved literal is treated as a missing column id (useAgColumnDefs.tsx:496)`
  );
  await expect(broken).toHaveCount(0);
}

async function headerCell(page: Page, columnId: string): Promise<Locator> {
  await revealColumn(page, columnId);
  const cell = page.locator(`.ag-header-cell[col-id="${columnId}"]`).first();
  await expect(cell, `column ${columnId} is mounted but not on screen`).toBeVisible({ timeout: ACTION_MS });
  return cell;
}

async function waitForHeaders(page: Page): Promise<void> {
  await expect
    .poll(async () => page.locator('.ag-header-cell[col-id]').count(), { timeout: 30_000 })
    .toBeGreaterThan(4);
}

type GridReveal = { via: 'api' | 'none'; found: boolean };

/**
 * Asks the grid to show one column. Virtualized headers stay unmounted until then.
 * Collapsed waterfall groups hide their children, so those groups open first.
 */
async function revealColumn(page: Page, columnId: string): Promise<void> {
  const revealed = await page.evaluate((id): GridReveal => {
    const root = document.querySelector('.ag-root-wrapper');
    const fiberKey = root
      ? Object.keys(root).find((key) => key.startsWith('__reactFiber$') || key.startsWith('__reactInternalInstance$'))
      : undefined;
    type Fiber = { return: Fiber | null; stateNode: unknown };
    type GroupParent = { getGroupId?: () => string; isExpanded?: () => boolean; getParent?: () => GroupParent | null };
    type GridApi = {
      ensureColumnVisible: (key: string) => void;
      getColumn: (key: string) => { getParent?: () => GroupParent | null } | null;
      getColumnGroupState?: () => { groupId?: string; open?: boolean }[];
      setColumnGroupOpened?: (groupId: string, open: boolean) => void;
    };
    let api: GridApi | null = null;
    if (root && fiberKey) {
      let fiber: Fiber | null = (root as unknown as Record<string, Fiber | undefined>)[fiberKey] ?? null;
      for (let hop = 0; hop < 80 && fiber; hop++) {
        const stateNode = fiber.stateNode as { api?: GridApi } | null;
        const candidate = stateNode && typeof stateNode === 'object' && 'api' in stateNode ? stateNode.api : undefined;
        if (candidate && typeof candidate.ensureColumnVisible === 'function' && typeof candidate.getColumn === 'function') {
          api = candidate;
          break;
        }
        fiber = fiber.return;
      }
    }
    if (!api) return { via: 'none', found: false };
    const column = api.getColumn(id);
    if (!column) return { via: 'api', found: false };
    for (const group of api.getColumnGroupState?.() ?? []) {
      if (group.open === false && group.groupId) api.setColumnGroupOpened?.(group.groupId, true);
    }
    let parent = column.getParent?.() ?? null;
    while (parent) {
      const groupId = parent.getGroupId?.();
      if (groupId && parent.isExpanded && !parent.isExpanded()) api.setColumnGroupOpened?.(groupId, true);
      parent = parent.getParent?.() ?? null;
    }
    api.ensureColumnVisible(id);
    return { via: 'api', found: true };
  }, columnId);

  if (revealed.via === 'api' && revealed.found) return;
  if (revealed.via === 'api') {
    throw new Error(`column ${columnId} is not in the grid`);
  }
  await revealByCenterScroll(page, columnId);
}

/** Used only when the grid api cannot be reached. Scrolls the real center viewport, not the fake scrollbar. */
async function revealByCenterScroll(page: Page, columnId: string): Promise<void> {
  const span = await page.evaluate(() => {
    const views = [...document.querySelectorAll('.ag-center-cols-viewport')].filter(
      (el): el is HTMLElement => el instanceof HTMLElement
    );
    const view = views.sort(
      (a, b) => b.scrollWidth - b.clientWidth - (a.scrollWidth - a.clientWidth)
    )[0];
    if (!view) return null;
    view.dataset.e2eScroll = 'center';
    return { max: Math.max(0, view.scrollWidth - view.clientWidth), step: Math.max(160, Math.floor(view.clientWidth * 0.6)) };
  });
  if (!span) throw new Error(`column ${columnId} is not in the grid`);
  const cell = page.locator(`.ag-header-cell[col-id="${columnId}"]`).first();
  for (let left = 0; left <= span.max; left += span.step) {
    await page.evaluate((x) => {
      const view = document.querySelector('[data-e2e-scroll="center"]');
      if (view instanceof HTMLElement) view.scrollLeft = x;
    }, left);
    const shown = await cell
      .waitFor({ state: 'visible', timeout: 400 })
      .then(() => true)
      .catch(() => false);
    if (shown) return;
  }
  throw new Error(`column ${columnId} is not in the grid`);
}

/** The Columns list shows every column. Header text does not, because the grid virtualizes columns. */
async function expectColumnsListed(page: Page, names: string[], label: string): Promise<void> {
  const listed = await columnNamesFromPanel(page);
  for (const name of names) {
    expect(listed.includes(name), `${label} is missing column ${name}`).toBe(true);
  }
  await closeColumnsPanel(page);
}

async function columnNamesFromPanel(page: Page): Promise<string[]> {
  const toggle = page.getByRole('button', { name: /^Columns\b/ });
  await expect(toggle).toBeVisible({ timeout: ACTION_MS });
  if ((await toggle.getAttribute('aria-pressed')) !== 'true') {
    await toggle.click({ timeout: ACTION_MS });
  }
  const search = page.getByRole('textbox', { name: 'Search columns' });
  await expect(search).toBeVisible({ timeout: ACTION_MS });
  return search.evaluate((input) => {
    let node = input.parentElement;
    for (let depth = 0; depth < 8 && node; depth++) {
      if (node.querySelector('[aria-label="Close columns panel"]')) break;
      node = node.parentElement;
    }
    if (!node) return [];
    return [...node.querySelectorAll('[role="switch"]')]
      .map((el) => (el.getAttribute('aria-label') ?? '').replace(/^(Hide|Show) /, '').trim())
      .filter((name) => name.length > 0);
  });
}

async function closeColumnsPanel(page: Page): Promise<void> {
  const close = page.getByRole('button', { name: 'Close columns panel', exact: true });
  if (await close.isVisible()) {
    await close.click({ timeout: ACTION_MS });
  }
  await expect(page.getByRole('textbox', { name: 'Search columns' })).toHaveCount(0);
}

async function editorSurface(page: Page): Promise<Locator> {
  const dialog = page.getByRole('dialog');
  const side = panel(page);
  await expect.poll(async () => (await dialog.count()) + (await side.count()), { timeout: 20_000 }).toBeGreaterThan(0);
  if (await dialog.isVisible()) {
    return dialog;
  }
  return side;
}

async function closeEditor(page: Page, root: Locator): Promise<void> {
  const close = root.getByRole('button', { name: 'Close' });
  if (await close.count()) {
    await close.first().click({ timeout: ACTION_MS });
  } else {
    const cancel = root.getByRole('button', { name: 'Cancel' });
    if (await cancel.count()) {
      await cancel.first().click({ timeout: ACTION_MS });
    } else {
      await page.keyboard.press('Escape');
    }
  }
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByRole('dialog')).toHaveCount(0);
}

/** A required star whose nearby control still says "Select column" is not mapped. */
async function unmappedRequired(root: Locator): Promise<string[]> {
  return root.evaluate((node) => {
    const problems: string[] = [];
    const stars = [...node.querySelectorAll('.text-destructive')].filter(
      (star) => (star.textContent ?? '').trim() === '*'
    );
    for (const star of stars) {
      let region = star.parentElement;
      for (let depth = 0; depth < 5 && region; depth++) {
        const controls = [...region.querySelectorAll('button, input, textarea, [role="combobox"]')];
        if (controls.length > 0) {
          const empty = controls.some((control) => {
            const value =
              control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement ? control.value.trim() : '';
            if (value) {
              return false;
            }
            const placeholder = control.getAttribute('placeholder') ?? '';
            const text = (control.textContent ?? '').replace(/\s+/g, ' ').trim();
            return /^Select column/.test(text) || (text === '' && /^Select column/.test(placeholder));
          });
          if (empty) {
            problems.push((star.parentElement?.textContent ?? '').replace(/\s+/g, ' ').trim());
          }
          break;
        }
        region = region.parentElement;
      }
    }
    return problems;
  });
}

test('Global preview switches between the workbook diagram and table on a phone', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto('/globalTemplates');
  const global = page.getByRole('tabpanel', { name: 'Global' });
  await global.getByRole('button', { name: 'Preview', exact: true }).first().click({ timeout: ACTION_MS });
  await expect(page.locator('.ag-root')).toBeVisible();
  const workflow = page.getByRole('tab', { name: 'Workflow', exact: true });
  await expect(workflow).toBeInViewport({ ratio: 1 });
  await workflow.click();
  await expect(page.locator('.ag-root')).toBeHidden();
  await expect(page.getByRole('list', { name: 'Workflow steps' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Use template', exact: true })).toBeInViewport({ ratio: 1 });
  await page.getByRole('tab', { name: 'Table', exact: true }).click();
  await expect(page.getByRole('columnheader').first()).toBeVisible();
  await expect(page.getByRole('gridcell').first()).toBeVisible();

  await page.route('**/templates/*/preview', async route => {
    const response = await route.fetch();
    const preview = await response.json();
    preview.tableData.data = [];
    preview.tableData.pagination.total = 0;
    await route.fulfill({ response, json: preview });
  });
  await page.reload();
  await expect(page.getByText('No sample rows yet')).toBeVisible();
  await expect(page.getByRole('columnheader').nth(1)).toBeVisible();
  await workflow.click();
  await expect(page.getByRole('list', { name: 'Workflow steps' })).toBeVisible();
});
