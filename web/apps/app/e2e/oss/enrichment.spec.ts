import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import type { Action } from '@/services/types';
import { Bin, addRows, addTextColumn, api, apiUrl, body, columnIdOf, createTable, createWorkbook, getRows, openTable, uniqueName } from './helpers';
import {
  NO_KEY_MESSAGE,
  addColumnFromPanel,
  connectRichApi,
  emailIn,
  expectMappedEmailFinder,
  expectRunSettled,
  expectTryAndBilling,
  openEmailFinder,
  removeRichApi,
  rowText,
  runRow,
  seedPeopleTable,
  uncheckRunAfter,
} from './enrichment-helpers';

// Email finder from the column header. The two tests share a workspace key, so they run in order.

test.describe.configure({ mode: 'serial' });

const bin = new Bin();
let workbookId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('enr')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test.afterEach(async ({ page }, info) => {
  if (info.title.startsWith('UI-enr-02') && info.status !== 'skipped') {
    await removeRichApi(page);
  }
});

test('UI-enr-01 add email finder; a run with no key opens the Connect RichAPI dialog', async ({ page }) => {
  test.setTimeout(180_000);
  const http = api(page.request);
  const connections = await body<Array<{ packageKey: string }>>(await http.get(`/workspaces/${http.workspaceId}/integrations/connections`));
  test.skip(connections.some(({ packageKey }) => packageKey === 'richapi'), 'requires a workspace without a RichAPI connection');
  const tableId = await seedPeopleTable(page, workbookId);
  await openTable(page, workbookId, tableId);

  const side = await openEmailFinder(page);
  await expectMappedEmailFinder(side);
  await expectTryAndBilling(side);
  await uncheckRunAfter(side);
  await addColumnFromPanel(side);
  await openTable(page, workbookId, tableId);
  await expect(page.locator('.ag-header-cell', { hasText: 'Email' }).first()).toBeVisible();
  await expect(page.locator('.ag-header-cell', { hasText: 'Is Success' }).first()).toBeVisible();

  await runRow(page, 0);
  // The run is refused before a cell is written, so the key dialog opens by itself.
  const dialog = page.getByRole('dialog', { name: 'Connect RichAPI' });
  await expect(dialog).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText('Connect a RichAPI key to run enrichments. Nothing ran.')).toBeVisible();
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toBeHidden();

  const ran = await rowText(page, 0);
  expect(emailIn(ran)).toBe(false);
  await expectRunSettled(page, 0);
  const other = await rowText(page, 1);
  expect(other).not.toContain(NO_KEY_MESSAGE);
  expect(emailIn(other)).toBe(false);
});

test('UI-enr-02 a connected key finds an email on two rows', async ({ page }) => {
  test.skip(!process.env.E2E_RICHAPI_KEY, 'needs E2E_RICHAPI_KEY');
  test.setTimeout(300_000);
  const tableId = await seedPeopleTable(page, workbookId);
  await connectRichApi(page, process.env.E2E_RICHAPI_KEY ?? '');
  await openTable(page, workbookId, tableId);

  const side = await openEmailFinder(page);
  await expectMappedEmailFinder(side);
  await expectTryAndBilling(side);
  await side.getByRole('checkbox', { name: 'Run on 2 rows after adding' }).check();
  await addColumnFromPanel(side);
  await openTable(page, workbookId, tableId);

  const emailColumn = await columnIdOf(page, tableId, 'Email');
  await expect.poll(async () => {
    const { rows } = await getRows(page, tableId);
    return rows.filter(row => emailIn(String(row[emailColumn]?.value ?? ''))).length;
  }, { timeout: 60_000 }).toBe(2);
  const both = `${await rowText(page, 0)}\n${await rowText(page, 1)}`;
  expect(both).not.toContain(NO_KEY_MESSAGE);
  expect(await page.locator('.ag-row .animate-spin').count()).toBe(0);
  await expectRunSettled(page, 0);
  await expectRunSettled(page, 1);
});

test.describe('mock RichAPI balance', () => {
  test('[QA21] verifies allowance once on workspace load', async ({ page }) => {
    test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the headless QA mock stack');
    let calls = 0;
    page.on('request', (req) => {
      if (req.method() === 'POST' && req.url().endsWith('/integrations/test')) calls++;
    });
    await page.goto('/workbooks');
    await expect(page.getByRole('link', { name: /RichAPI balance: 9,500 credits left/i })).toBeVisible();
    expect(calls).toBe(1);
  });
});

test('[QA08] labels the Slack channels limit for the full import', async ({ request }) => {
  const http = api(request);
  const action = await body<Action>(await http.get('/actions/019e0019-0003-7000-8000-000000000004'));
  const limit = action.inputParameterSchema.find((input) => input.name === 'limit');
  expect(limit?.displayName).toBe('Total Record Limit');
  expect(limit?.description).toContain('across all pages');
});

test('[QA08] saves all 500 Slack channels and caps a separate import at 205', async ({ request }) => {
  const mockLog = process.env.QA_MOCK_LOG;
  test.skip(!process.env.QA_COMPOSE_PROJECT || !mockLog || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  test.setTimeout(180_000);
  const http = api(request);
  const me = await body<{ Workspace: { id: string; orgId: string }[] }>(await http.get('/users/me'));
  const organizationId = me.Workspace.find((workspace) => workspace.id === http.workspaceId)?.orgId;
  expect(organizationId).toBeTruthy();

  const integration = `/workspaces/${http.workspaceId}/integrations`;
  const packageId = '019e0019-0000-7000-8000-000000000003';
  const connections = await body<{ id: string }[]>(await http.get(`${integration}/connections?packageId=${packageId}`));
  const existing = connections[0];
  const connection = existing ?? await body<{ id: string }>(await http.post(`${integration}/connect/api-key`, {
    packageId,
    keyName: uniqueName('Slack paging'),
    credentials: { Authorization: 'mock-slack-token' },
  }));
  const actionId = '019e0019-0003-7000-8000-000000000004';
  try {
    for (const limit of [500, 205]) {
      const before = (await readFile(mockLog!, 'utf8')).length;
      const { tableId } = await createTable(request, workbookId, `Slack channels ${limit}`, { blank: true });
      const column = await body<{ id: string }>(await http.post(`/tables/${tableId}/columns`, {
        displayName: 'Slack Channels',
        columnType: 'datasource',
        dataType: 'json',
        actionId,
        accountId: connection.id,
        datasourceConfig: {
          action_id: actionId,
          account_id: connection.id,
          input_mapping: { types: 'private_channel', exclude_archived: 'true', limit: String(limit) },
          output_mapping: { channel_id: true },
          run_settings: { auto_trigger: false },
        },
      }));
      const table = await body<{ columns: { id: string; datasourceConfig?: { output_mapping: Record<string, string> } }[] }>(await http.get(`/tables/${tableId}`));
      const childId = table.columns.find((item) => item.id === column.id)?.datasourceConfig?.output_mapping.channel_id;
      expect(childId).toBeTruthy();
      await body(await http.post(`/tables/${tableId}/run`, { organizationId, targetType: 'column', jobType: 'column_execution', columnIds: [column.id] }));
      await expect.poll(async () => (await getRows(request, tableId)).total, { timeout: 60_000 }).toBe(limit);

      const ids = new Set<string>();
      for (let page = 1; page <= Math.ceil(limit / 100); page++) {
        const { rows } = await getRows(request, tableId, `page=${page}&limit=100`);
        for (const row of rows) ids.add(row[childId!].value);
      }
      expect(ids).toEqual(new Set(Array.from({ length: limit }, (_, index) => `CQA${index + 1}`)));
      const calls = (await readFile(mockLog!, 'utf8')).slice(before).trim().split('\n')
        .map((line) => JSON.parse(line) as { host: string; path: string; query: string; status: number })
        .filter((entry) => entry.host === 'slack.com' && entry.path === '/api/conversations.list')
        .map((entry) => new URLSearchParams(entry.query))
        .filter((query) => query.get('types') === 'private_channel');
      expect(calls.map((query) => query.get('cursor'))).toEqual(
        Array.from({ length: Math.ceil(limit / 100) }, (_, index) => index ? `qa-slack-${index * 100}` : null)
      );
      expect(calls.map((query) => Number(query.get('limit')))).toEqual(limit === 500 ? [100, 100, 100, 100, 100] : [100, 100, 5]);
    }
  } finally {
    if (!existing) await body(await http.del(`${integration}/connections/${connection.id}`));
  }
});

test('[QA09] opens a renamed output table by its saved ID', async ({ page }) => {
  test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  const http = api(page.request);
  const packageId = '019e0019-0000-7000-8000-000000000003';
  const integration = `/workspaces/${http.workspaceId}/integrations`;
  const connections = await body<{ id: string }[]>(await http.get(`${integration}/connections?packageId=${packageId}`));
  const existing = connections[0];
  const connection = existing ?? await body<{ id: string }>(await http.post(`${integration}/connect/api-key`, {
    packageId,
    keyName: uniqueName('Slack target'),
    credentials: { Authorization: 'mock-slack-token' },
  }));
  try {
    const { tableId } = await createTable(page, workbookId, uniqueName('Slack source'), { blank: true });
    await addRows(page, tableId, 1);
    await openTable(page, workbookId, tableId);
    await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
    await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
    const picker = page.locator('[data-panel="open"]');
    await expect(picker.getByLabel('Search actions')).toBeFocused();
    await picker.getByLabel('Search actions').fill('List Channels Slack');
    const actionId = '019e0019-0003-7000-8000-000000000004';
    await picker.locator(`[data-action-id="${actionId}"]`).click();
    await picker.getByRole('button', { name: 'Create New Table' }).click();
    await picker.getByRole('button', { name: 'Add output fields' }).click();
    await picker.getByRole('button', { name: 'Channel Name' }).click();
    await picker.getByRole('button', { name: 'Topic', exact: true }).click();
    await expect(picker.getByText('3 selected')).toBeVisible();
    await picker.getByRole('button', { name: 'Add column', exact: true }).click();
    await expect(picker).toBeHidden();

    type SavedAction = { actionId?: string; processorConfig?: { output_mapping: Record<string, { tableInstanceId: string; columnId: string }> } };
    const source = await body<{ columns: SavedAction[] }>(await http.get(`/tables/${tableId}`));
    const mapping = source.columns.find(column => column.actionId === actionId)?.processorConfig?.output_mapping;
    expect(Object.keys(mapping ?? {}).sort()).toEqual(['channel_id', 'name', 'topic']);
    const targetId = mapping!.channel_id.tableInstanceId;
    expect(Object.values(mapping!).every(field => field.tableInstanceId === targetId)).toBe(true);
    await openTable(page, workbookId, tableId);
    const targetTab = page.locator(`[role="tab"][data-table-id="${targetId}"]`);
    await expect(targetTab).toHaveCount(1);

    await targetTab.getByRole('button', { name: /^Sheet options/ }).click();
    await page.getByRole('menuitem', { name: 'Rename', exact: true }).click();
    const rename = page.getByRole('dialog', { name: 'Rename table' });
    await rename.getByPlaceholder('Table name').fill('List Channels');
    await rename.getByRole('button', { name: 'Save' }).click();
    await expect(targetTab.getByRole('button', { name: 'List Channels', exact: true })).toBeVisible();

    await runRow(page, 0);
    const link = page.getByRole('link', { name: 'Go to table' });
    await expect(link).toHaveAttribute('href', `/workbooks/${workbookId}/${targetId}`, { timeout: 60_000 });
    await expect(page.getByRole('button', { name: 'Open result: See result' }).first()).toBeVisible();
    await link.click();
    await expect(page).toHaveURL(new RegExp(`/workbooks/${workbookId}/${targetId}$`));
    await expect(targetTab).toHaveAttribute('aria-selected', 'true');
    await page.reload();
    await expect(targetTab).toHaveCount(1);
    await expect(targetTab.getByRole('button', { name: 'List Channels', exact: true })).toBeVisible();
  } finally {
    if (!existing) await body(await http.del(`${integration}/connections/${connection.id}`));
  }
});

test('Pipedrive Search All Persons accepts a column in Term', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, uniqueName('Terms'), { blank: true });
  await addTextColumn(page, tableId, 'Search name');
  await openTable(page, workbookId, tableId);
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  const panel = page.locator('[data-panel="open"]');
  await panel.getByLabel('Search actions').fill('Search All Persons');
  await panel.getByRole('button', { name: /Search All Persons \(Pipedrive\)/ }).first().click();
  const term = panel.getByRole('textbox', { name: 'Value for Term' });
  await term.click();
  await expect(term).toBeFocused();
  await term.press('Slash');
  await page.locator('div[data-index]').filter({ hasText: /^Search name$/ }).click({ timeout: 5000 });
  await expect(term.getByRole('button', { name: 'Remove Search name' })).toBeVisible();
});

test('Attio Add List Entry accepts typing in List', async ({ page }) => {
  const { tableId } = await createTable(page, workbookId, uniqueName('Attio list'), { blank: true });
  await addTextColumn(page, tableId, 'Attio record ID');
  await openTable(page, workbookId, tableId);
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  const panel = page.locator('[data-panel="open"]');
  await panel.getByLabel('Search actions').fill('Add List Entry');
  await panel.getByRole('button', { name: /^Add List Entry \(Attio\)/ }).click();

  const list = panel.getByRole('textbox', { name: 'Value for List', exact: true });
  await list.click();
  await list.pressSequentially('demo-list', { timeout: 10_000 });
  await panel.getByRole('textbox', { name: 'Value for Parent Object', exact: true }).click();
  await expect(list).toHaveText('demo-list');
});
