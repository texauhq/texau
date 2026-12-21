import { expect, test } from '@playwright/test';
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

// Incoming webhook: POST /webhooks/:endpoint_id on the backend origin (not under /api/v1). The
// endpoint id is the webhook config id. A bearer secret travels in X-Webhook-Signature. The
// webhook is created through the API (the modal on the table is covered by unit tests), so this
// spec tests the part a user depends on: the endpoint rejects a bad caller and a good call adds
// a row that shows up in the grid.

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('UI-tbl-30 a bearer-secret webhook rejects a call without the secret and adds a row with it', async ({
  page,
  request,
}) => {
  test.setTimeout(150_000);
  const { workbookId } = await createWorkbook(page, uniqueName('webhooks'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(page, workbookId, 'Inbound', { blank: true });
  const emailId = await addTextColumn(page, tableId, 'Email');

  const http = api(page.request);
  const secret = `qa-secret-${Date.now()}-0123456789`; // the backend wants at least 16 characters
  const hook = await body<{ id: string }>(
    await http.post(`/workspaces/${http.workspaceId}/webhooks`, {
      tableInstanceId: tableId,
      type: 'INCOMING',
      auth: { type: 'bearer', secret },
      bodyMapping: { email: emailId },
    })
  );
  bin.also((h) => h.del(`/workspaces/${h.workspaceId}/webhooks/${hook.id}`));

  const endpoint = `${backendOrigin}/webhooks/${hook.id}`;
  const address = `lead-${Date.now()}@example.com`;

  // No secret: refused, and nothing is stored.
  const refused = await request.post(endpoint, { data: { email: address } });
  expect(refused.status()).toBe(401);
  // A wrong secret is refused the same way.
  const wrong = await request.post(endpoint, {
    headers: { 'X-Webhook-Signature': `${secret}-nope` },
    data: { email: address },
  });
  expect(wrong.status()).toBe(401);
  expect((await getRows(page, tableId)).total).toBe(0);

  // The right secret: accepted for processing.
  const accepted = await request.post(endpoint, {
    headers: { 'X-Webhook-Signature': secret },
    data: { email: address },
  });
  expect(accepted.status()).toBe(202);

  // Processing is queued (RabbitMQ consumer), so wait for the row through the API first.
  await expect.poll(async () => (await getRows(page, tableId)).total, { timeout: 60_000 }).toBe(1);
  expect((await getRows(page, tableId)).rows[0][emailId]?.value).toBe(address);

  await openTable(page, workbookId, tableId);
  await expect(await cell(page, 0, 'Email')).toContainText(address);
});
