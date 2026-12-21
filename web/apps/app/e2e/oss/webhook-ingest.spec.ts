import { expect, test, type Page } from '@playwright/test';
import {
  Bin,
  addTextColumn,
  api,
  backendOrigin,
  body,
  cell,
  createTable,
  createWorkbook,
  getRows,
  openTable,
  uniqueName,
} from './helpers';

// Journey: a user sets up an incoming webhook in the table panel (Actions -> Sources ->
// Incoming webhook), copies the URL, and an outside system posts rows to it. wrong-secret
// rejection is covered in webhooks.spec.ts, so it is not repeated here.

const bin = new Bin();
test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

async function openIncomingWebhook(page: Page) {
  await page.getByRole('button', { name: 'Actions' }).click();
  await page.getByRole('radio', { name: 'Sources' }).click();
  await page.getByText('Incoming webhook').click();
  await expect(page.getByLabel('Sample JSON')).toBeVisible();
}

async function newTable(page: Page, columns: string[]) {
  const { workbookId } = await createWorkbook(page, uniqueName('whk'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'Inbound', { blank: true });
  const ids: string[] = [];
  for (const name of columns) ids.push(await addTextColumn(page, tableId, name));
  await openTable(page, workbookId, tableId);
  return { workbookId, tableId, ids };
}

/** Maps the sample key "email" to the existing column, sets a bearer secret and creates the webhook. */
async function createWebhookInUi(page: Page, secret: string) {
  await openIncomingWebhook(page);
  await page.getByLabel('Sample JSON').fill('{"email":"a@b.co"}');
  await page.getByRole('button', { name: 'Add as column' }).click();
  await page.locator('[data-radix-popper-content-wrapper]').getByRole('button', { name: /Email/ }).click();
  await page.getByText('Authentication', { exact: true }).click();
  await page.getByRole('combobox').click();
  await page.getByRole('option', { name: 'Bearer token' }).click();
  await page.locator('#webhook-secret').fill(secret);
  await page.getByRole('button', { name: /Create webhook/ }).click();
  await expect(page.getByText('Your Webhook URL')).toBeVisible();
  const url = page.locator('input[readonly]').first();
  await expect(url).toHaveValue(/\/webhooks\//);
  return url.inputValue();
}

test('UI-WHK-01 a webhook made in the panel adds a row live and ignores a repeated idempotency key', async ({ page, request }) => {
  test.setTimeout(180_000);
  const { tableId, ids } = await newTable(page, ['Email']);
  const secret = `qa-secret-${Date.now()}-0123456789`;
  const endpoint = await createWebhookInUi(page, secret);
  const hookId = endpoint.split('/webhooks/')[1];
  bin.also((h) => h.del(`/workspaces/${h.workspaceId}/webhooks/${hookId}`));
  expect(new URL(endpoint).origin).toBe(backendOrigin);

  const headers = { 'X-Webhook-Signature': secret };
  const address = `lead-${Date.now()}@example.com`;
  const first = await request.post(endpoint, { headers, data: { email: address, idempotency_key: 'k-1' } });
  expect(first.status()).toBe(202);

  // The row appears in the open grid without a reload.
  await page.getByRole('button', { name: 'Close' }).first().click();
  await expect(await cell(page, 0, 'Email')).toContainText(address, { timeout: 60_000 });
  expect((await getRows(page, tableId)).rows[0][ids[0]]?.value).toBe(address);

  // Same key again: accepted as a duplicate, no second row. A new key adds one, which proves
  // the queue was still flowing, so a missing second row is not just slowness.
  const repeat = await request.post(endpoint, { headers, data: { email: `dup-${address}`, idempotency_key: 'k-1' } });
  expect(repeat.status()).toBeLessThan(300);
  const other = await request.post(endpoint, { headers, data: { email: `next-${address}`, idempotency_key: 'k-2' } });
  expect(other.status()).toBe(202);
  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 60_000 }).toBe(2);
  const values = (await getRows(page, tableId)).rows.map((r: any) => r[ids[0]]?.value);
  expect(values).not.toContain(`dup-${address}`);
});

test('UI-WHK-02 the webhook panel keeps its place after the user adds a column from the JSON tree', async ({ page }) => {
  await newTable(page, []);
  await openIncomingWebhook(page);
  await page.getByLabel('Sample JSON').fill('{"email":"a@b.co"}');
  await page.getByRole('button', { name: 'Add as column' }).click();
  await page.getByPlaceholder('Column name').fill('Email');
  await page.getByRole('button', { name: 'Create column' }).click();
  await expect(page.getByRole('columnheader', { name: 'Email' })).toBeVisible();
  // The user expects to still be on the mapping step, with the new mapping listed.
  await expect(page.getByLabel('Sample JSON')).toHaveValue(/email/);
  await expect(page.getByRole('button', { name: /Create webhook/ })).toBeVisible();
});


test('UI-WHK-03 after Create webhook the panel shows the new webhook URL', async ({ page }) => {
  await newTable(page, ['Email']);
  expect(new URL(await createWebhookInUi(page, `qa-secret-${Date.now()}-0123456789`)).origin).toBe(backendOrigin);
});


test('[QA14] a deleted and restored table no longer accepts webhook deliveries', async ({ page, request }) => {
  const { tableId, ids } = await newTable(page, ['Email']);
  const secret = `qa-secret-${Date.now()}-0123456789`;
  const endpoint = await createWebhookInUi(page, secret);
  expect(new URL(endpoint).origin).toBe(backendOrigin);
  const headers = { 'X-Webhook-Signature': secret };
  const send = (email: string) => request.post(endpoint, { headers, data: { email } });
  expect((await send('before-delete@example.test')).status()).toBe(202);
  await expect.poll(async () => (await getRows(page, tableId)).total).toBe(1);

  const http = api(request);
  await body(await http.del(`/workspaces/${http.workspaceId}/tables/${tableId}`));
  expect([403, 404]).toContain((await send('after-delete@example.test')).status());
  await body(await http.put(`/workspaces/${http.workspaceId}/tables/restore/${tableId}`));
  expect([403, 404]).toContain((await send('after-restore@example.test')).status());

  const result = await getRows(page, tableId);
  expect(result.total).toBe(1);
  expect(result.rows[0][ids[0]]?.value).toBe('before-delete@example.test');
});
