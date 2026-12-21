import { expect, test, type Page } from '@playwright/test';
import {
  Bin,
  addEchoColumn,
  addTextColumn,
  api,
  body,
  cell,
  createTable,
  createWorkbook,
  getColumns,
  getRows,
  openTable,
  seedColumn,
  typeIntoCell,
  uniqueName,
} from './helpers';

const bin = new Bin();
let workbookId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('columns')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

async function blankTable(page: Page, label: string): Promise<string> {
  const { tableId } = await createTable(page, workbookId, `${label}-${Date.now()}`, { blank: true });
  return tableId;
}

test('UI-tbl-08 add a text column from the header menu and rename it', async ({ page }) => {
  const tableId = await blankTable(page, 'add-column');
  await openTable(page, workbookId, tableId);
  expect(await getColumns(page, tableId)).toHaveLength(0);

  // The add-column button is the last header cell (col-id "actions"), same handle routes.spec.ts uses.
  await page.locator('.ag-header-cell[col-id="actions"] button').click();
  await page.getByRole('menuitem', { name: 'Text', exact: true }).click();

  await expect.poll(async () => (await getColumns(page, tableId)).length).toBe(1);
  const [created] = await getColumns(page, tableId);
  await openTable(page, workbookId, tableId);

  // Double-clicking the header title swaps it for an input (title "Double-click to rename").
  const header = page.locator(`.ag-header-cell[col-id="${created.id}"]`);
  await header.getByTitle('Double-click to rename').dblclick();
  const rename = header.locator('input');
  await rename.fill('Company');
  await page.keyboard.press('Enter');

  await expect.poll(async () => (await getColumns(page, tableId))[0]?.displayName).toBe('Company');
  await expect(page.locator('.ag-header-cell', { hasText: 'Company' })).toBeVisible();
});

test('UI-tbl-11 a formula column follows its input after the input is edited', async ({ page }) => {
  const tableId = await blankTable(page, 'formula');
  const sourceId = await addTextColumn(page, tableId, 'Source');
  await seedColumn(page, tableId, sourceId, ['first']);

  // Created through the API: the formula editor is a Slate editor that turns {{Name}} into
  // badges, so the id-based formula the backend stores is posted directly. The UI covers the
  // value updating, which is the behaviour under test.
  const echoId = await addEchoColumn(page, tableId, sourceId, {
    run_settings: {
      auto_trigger: true,
      depends_on: [sourceId],
      run_conditions: null,
      trigger_columns: [sourceId],
    },
  });

  await openTable(page, workbookId, tableId);
  // A new derived column has not run yet: run it from the toolbar.
  await page.getByRole('button', { name: /^Run( |$)/ }).first().click();
  // Scoped to the popover (role="dialog"): the toolbar trigger carries the same label, and
  // clicking it would close the popover. Waits out the disabled "Checking the run" state.
  const start = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?[\d,]+ rows?$/ });
  await expect(start).toBeEnabled({ timeout: 30_000 });
  await start.click();
  await expect(await cell(page, 0, 'Echo')).toContainText('echo-first', { timeout: 60_000 });

  // Editing the input updates the formula cell (auto_trigger is on).
  await typeIntoCell(page, await cell(page, 0, 'Source'), 'second');
  await expect(await cell(page, 0, 'Echo')).toContainText('echo-second', { timeout: 60_000 });
  await expect
    .poll(async () => (await getRows(page, tableId)).rows[0]?.[echoId]?.value, { timeout: 60_000 })
    .toBe('echo-second');
});

test('UI-tbl-14 delete a column', async ({ page }) => {
  const tableId = await blankTable(page, 'delete-column');
  const keepId = await addTextColumn(page, tableId, 'Keep');
  const dropId = await addTextColumn(page, tableId, 'Drop');
  await openTable(page, workbookId, tableId);

  const header = page.locator(`.ag-header-cell[col-id="${dropId}"]`);
  // The header menu trigger is FieldTypeDropdown's icon-only Button, labelled via triggerLabel
  // (21b7bf51 added the label).
  await header.getByRole('button', { name: 'Column options' }).click();
  await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();
  await page.getByRole('button', { name: 'Delete column', exact: true }).click();

  await expect.poll(async () => (await getColumns(page, tableId)).map((c) => c.id)).toEqual([keepId]);
  await expect(page.locator(`.ag-header-cell[col-id="${dropId}"]`)).toHaveCount(0);
});

for (const { name, actionId, outputs } of [
  { name: 'slack-list-channels', actionId: '019e0019-0003-7000-8000-000000000004', outputs: ['channel_id', 'name'] },
  { name: 'smartlead-list-campaigns', actionId: '019bea47-b6e2-7ee4-8fa7-73110819dabc', outputs: ['campaign_id', 'unique_name', 'status'] },
  { name: 'reply-get-all-campaigns', actionId: '019c22bb-da9b-7253-b752-3432c681d409', outputs: ['campaign_id', 'campaign_name', 'campaign_status'] },
  { name: 'heyreach-get-all-campaigns', actionId: '019c1e19-32b0-7dc9-949a-95ee7807c1de', outputs: ['campaign_id', 'campaign_name', 'campaign_status'] },
]) {
  test(`QA07 creates and edits ${name} with empty inputs`, async ({ page }) => {
    const tableId = await blankTable(page, 'optional-inputs');
    const http = api(page.request);
    const endpoint = `/tables/${tableId}/columns`;
    const create = {
      displayName: name,
      columnType: 'processor',
      dataType: 'json',
      actionId,
      processorConfig: {
        input_mapping: {},
        output_mapping: Object.fromEntries(outputs.map(output => [output, true])),
      },
    };

    const rejected = await http.post(endpoint, {
      ...create,
      processorConfig: { ...create.processorConfig, output_mapping: {} },
    });
    expect(rejected.status()).toBe(400);
    expect(await rejected.json()).toMatchObject({ code: 'VALIDATION_FAILED', field: 'output_mapping' });
    expect(await getColumns(page, tableId)).toHaveLength(0);

    const response = await http.post(endpoint, create);
    const column = await body<{
      id: string;
      processorConfig: { input_mapping: object; output_mapping: Record<string, unknown> };
    }>(response);
    expect(response.status()).toBe(201);
    expect(column.processorConfig.input_mapping).toEqual({});

    const partial = await body<typeof column>(await http.patch(`${endpoint}/${column.id}`, {
      processorConfig: { output_mapping: { [outputs[0]]: false } },
    }));
    expect(partial.processorConfig.output_mapping).toEqual(column.processorConfig.output_mapping);

    const processorConfig = name === 'slack-list-channels'
      ? { input_mapping: {}, output_mapping: { channel_id: column.processorConfig.output_mapping.channel_id, name: true, is_private: false } }
      : { input_mapping: {} };
    const updated = await body<typeof column>(
      await http.patch(`${endpoint}/${column.id}`, { processorConfig }),
    );
    expect(updated.processorConfig.input_mapping).toEqual({});
    const table = await body<{ columns: Array<typeof column> }>(await http.get(`/tables/${tableId}`));
    const saved = table.columns.find(c => c.id === column.id);
    expect(saved?.processorConfig.input_mapping).toEqual({});
    expect(saved?.processorConfig.output_mapping).toEqual(column.processorConfig.output_mapping);
    expect((await getColumns(page, tableId)).filter(c => c.columnType === 'processor').map(c => c.id)).toEqual([column.id]);
  });
}

test('[QA06] opens the formula reference and previews, validates and runs a signed multiplier', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  const tableId = await blankTable(page, 'signed-formula');
  const employees = await addTextColumn(page, tableId, 'Employees', 'number');
  await seedColumn(page, tableId, employees, [150]);
  await openTable(page, workbookId, tableId);
  await page.locator('.ag-header-cell[col-id="actions"] button').click();
  await page.getByRole('menuitem', { name: 'Formula column', exact: true }).click();

  const editor = page.getByRole('textbox', { name: 'Formula', exact: true });
  const help = page.getByRole('button', { name: 'How to write a formula' });
  await help.click();
  const reference = page.getByRole('region', { name: 'Formula reference' });
  const search = reference.getByRole('searchbox', { name: 'Search formula functions' });
  await expect(search).toBeFocused();
  const grid = await page.getByRole('grid').boundingBox();
  const docs = await reference.boundingBox();
  const field = await editor.boundingBox();
  expect(grid && docs && field && grid.x + grid.width <= docs.x && docs.x + docs.width <= field.x).toBe(true);
  await search.fill('length');
  await reference.getByRole('combobox', { name: 'Function', exact: true }).selectOption('LENGTH');
  await expect(reference.getByText('LENGTH(text)', { exact: true })).toBeVisible();
  await reference.getByRole('button', { name: 'Try in editor' }).click();
  await expect(editor).toHaveText('LENGTH("Maya")');
  await expect(page.getByTestId('formula-live-preview')).toHaveText('Preview (Row 1): 4');
  await expect(reference).toBeVisible();
  await reference.getByRole('button', { name: 'Close formula reference' }).click();
  await expect(reference).toBeHidden();
  await expect(help).toBeFocused();
  await expect(editor).toHaveText('LENGTH("Maya")');

  for (const [example, expected] of [[`{{${employees}}} * -1`, '-150'], [`CONCAT("ID-", {{${employees}}})`, 'ID-150']] as const) {
    await editor.fill(example);
    await expect(page.getByTestId('formula-live-preview')).toContainText(expected);
    await expect(page.getByText('Formula is valid', { exact: true })).toBeVisible();
  }

  const http = api(page.request);
  const formula = `{{${employees}}}* -1`;
  const validation = await body<{ valid: boolean }>(
    await http.post(`/tables/${tableId}/formula/validate`, { formula, table_id: tableId }),
  );
  expect(validation.valid).toBe(true);
  const column = await body<{ id: string }>(await http.post(`/tables/${tableId}/columns`, {
    displayName: 'Negative employees',
    columnType: 'derived',
    dataType: 'number',
    derivedConfig: { formula },
  }));
  await openTable(page, workbookId, tableId);
  await page.getByRole('button', { name: /^Run( |$)/ }).first().click();
  const start = page.getByRole('dialog').getByRole('button', { name: /^Run (.+ on )?[\d,]+ rows?$/ });
  await expect(start).toBeEnabled({ timeout: 30_000 });
  await start.click();
  await expect.poll(async () => (await getRows(page, tableId)).rows[0][column.id]?.value, {
    timeout: 60_000,
  }).toBe(-150);
  await expect(await cell(page, 0, 'Negative employees')).toContainText('-150');
});

test('[QA22] finds the same CRM and RichAPI actions from Add column and Actions', async ({ page }) => {
  const tableId = await blankTable(page, 'action-picker');
  await openTable(page, workbookId, tableId);

  const searches = [
    { term: 'Get All Persons Pipedrive', id: '019b34ca-c20a-7411-bd9b-70f08177ec3b' },
    { term: 'Enrich Profile', id: '019dde40-5c17-799e-8c9c-0e903f4bc14c' },
    { term: 'Slack Channel Members', id: '019e0019-0003-7000-8000-000000000005' },
  ];
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  const picker = page.locator('[data-panel="open"]');
  for (const { term, id } of searches) {
    await picker.getByLabel('Search actions').fill(term);
    await expect(picker.locator(`[data-action-id="${id}"]`)).toHaveCount(1);
  }
  await expect(picker.locator('[data-action-id="019d423f-e783-7e2e-973e-b20bd1aa6600"]')).toHaveCount(0);

  const memberCard = picker.locator('[data-action-key]').filter({
    has: page.locator('[data-action-id="019e0019-0003-7000-8000-000000000005"]'),
  });
  const star = memberCard.getByRole('button', { name: 'Add to favorites' });
  await star.click();
  await expect(memberCard.getByRole('button', { name: 'Remove from favorites' })).toHaveAttribute('aria-pressed', 'true');
  await expect(picker.getByLabel('Search actions')).toBeVisible();
  expect(await getColumns(page, tableId)).toHaveLength(0);
  await picker.getByRole('button', { name: 'Close', exact: true }).click();

  await page.getByRole('button', { name: 'Actions', exact: true }).click();
  for (const { term, id } of searches) {
    await page.getByLabel('Search actions').fill(term);
    await expect(page.locator(`[data-action-id="${id}"]`)).toHaveCount(1);
  }
  await expect(page.locator('[data-action-id="019d423f-e783-7e2e-973e-b20bd1aa6600"]')).toHaveCount(0);
});

test('[QA105] selecting a Reply.io campaign keeps the action panel usable', async ({ page }) => {
  const tableId = await blankTable(page, 'reply-campaign');
  await addTextColumn(page, tableId, 'Email');
  await openTable(page, workbookId, tableId);
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  const panel = page.locator('[data-panel="open"]');
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  await panel.getByLabel('Search actions').fill('Push Existing Contact');
  await panel.locator('[data-action-id="019c23a7-5fa1-704d-9008-7ac60da4a197"]').click();
  const campaign = panel.getByRole('combobox', { name: /Value for Campaign/i });
  await campaign.click();
  await page.getByRole('option', { name: 'Reply Enterprise Q4' }).click();
  await expect(campaign).toContainText('Reply Enterprise Q4');
  await panel.getByRole('combobox', { name: /Column for Email/i }).click();
  await page.getByRole('option', { name: 'Email', exact: true }).click();
  await expect(campaign).toContainText('Reply Enterprise Q4');
  expect(errors).toEqual([]);
});

test('[QA22] two copies of Remove Whitespace keep their inputs and run independently', async ({ page }) => {
  const tableId = await blankTable(page, 'action-copies');
  const http = api(page.request);
  const actionId = '019de73e-7299-793b-adb0-9cce6ea63632';
  const copies = [
    { name: 'First note', input: 'first   note' },
    { name: 'Second note', input: 'second    note' },
  ];
  for (const copy of copies) {
    const inputId = await addTextColumn(page, tableId, copy.name);
    await seedColumn(page, tableId, inputId, [copy.input]);
  }
  await openTable(page, workbookId, tableId);

  const picker = page.locator('[data-panel="open"]');
  for (const copy of copies) {
    await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
    await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
    await picker.getByLabel('Search actions').fill('Remove Whitespace');
    await picker.locator(`[data-action-id="${actionId}"]`).click();
    await expect(picker.getByText(/This table already uses Remove Whitespace/)).toHaveCount(copy === copies[0] ? 0 : 1);
    await picker.getByRole('combobox', { name: 'Column for Input Text' }).click();
    await page.getByRole('option', { name: copy.name, exact: true }).click();
    await picker.getByRole('button', { name: 'Add column', exact: true }).click();
    await expect(picker).toBeHidden();
    await page.getByRole('tab', { name: 'Table', exact: true }).click();
  }

  type ProcessorColumn = { id: string; actionId?: string; processorConfig?: { output_mapping: Record<string, string> } };
  const { columns } = await body<{ columns: ProcessorColumn[] }>(await http.get(`/tables/${tableId}`));
  const processors = columns.filter(column => column.actionId === actionId);
  expect(processors).toHaveLength(2);
  expect(new Set(processors.map(column => column.id)).size).toBe(2);
  expect(new Set(processors.map(column => column.processorConfig?.output_mapping.normalized_text)).size).toBe(2);

  await page.getByRole('button', { name: /^Run row/ }).first().click();
  await expect.poll(async () => {
    const { rows } = await getRows(page, tableId);
    return processors.map(column => rows[0]?.[column.processorConfig!.output_mapping.normalized_text]?.value).sort();
  }, { timeout: 60_000 }).toEqual(['first note', 'second note']);
});

test('[QA116] Select all columns waits for confirmation and supports cancel', async ({ page }) => {
  const tableId = await blankTable(page, 'bulk-delete');
  const input = await addTextColumn(page, tableId, 'First');
  await addEchoColumn(page, tableId, input);
  await openTable(page, workbookId, tableId);
  await page.getByRole('button', { name: /^Columns\b/ }).click();
  await page.getByRole('checkbox', { name: 'Select all columns' }).check();
  const remove = page.getByRole('button', { name: 'Delete 2 columns', exact: true });
  await remove.click();
  const confirmation = page.getByRole('alertdialog', { name: 'Delete columns?' });
  await confirmation.getByRole('button', { name: 'Cancel' }).click();
  await expect(confirmation).toBeHidden();
  expect(await getColumns(page, tableId)).toHaveLength(2);
  await remove.click();
  await confirmation.getByRole('button', { name: 'Delete 2 columns' }).click();
  await expect.poll(() => getColumns(page, tableId)).toHaveLength(0);
});
