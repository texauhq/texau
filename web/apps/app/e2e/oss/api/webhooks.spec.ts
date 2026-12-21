import { expect, test } from '@playwright/test';
import {
  Bin,
  addTextColumn,
  api,
  body,
  createSecondWorkspace,
  createTable,
  createWorkbook,
  expectRefused,
  uniqueName,
} from '../helpers';

// API-workspace-webhooks-01: configure an incoming webhook (create, read, update, list, events,
// delete) and a cross-workspace call. The delivery itself (POST /webhooks/:id) is covered by
// e2e/oss/webhooks.spec.ts. Bodies are from entities/requests/webhook_request.go; responses
// are `{ message, data }` and the lists `{ data, pagination }` (handlers/webhooks.go).

const bin = new Bin();
let tableId = '';
let emailId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    const { workbookId } = await createWorkbook(ctx, uniqueName('api-webhooks'));
    bin.workbook(workbookId);
    ({ tableId } = await createTable(ctx, workbookId, 'Inbound', { blank: true }));
    emailId = await addTextColumn(ctx, tableId, 'Email');
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

// The backend wants a bearer secret of at least 16 characters.
const newSecret = () => `api-secret-${Date.now()}-0123456789`;

const create = (request: Parameters<typeof api>[0], secret: string) => {
  const http = api(request);
  return http.post(`/workspaces/${http.workspaceId}/webhooks`, {
    tableInstanceId: tableId,
    type: 'INCOMING',
    auth: { type: 'bearer', secret },
    bodyMapping: { email: emailId },
  });
};

test('API-workspace-webhooks-01 create, read, update, list, read events and delete a webhook', async ({ request }) => {
  const http = api(request);
  const base = `/workspaces/${http.workspaceId}/webhooks`;

  const hook = await body<{ id: string; isActive: boolean }>(await create(request, newSecret()));
  bin.also((h) => h.del(`${base}/${hook.id}`));
  expect(hook.isActive).toBe(true);

  expect((await body<{ id: string }>(await http.get(`${base}/${hook.id}`))).id).toBe(hook.id);

  const paused = await body<{ isActive: boolean }>(await http.put(`${base}/${hook.id}`, { isActive: false }));
  expect(paused.isActive).toBe(false);
  expect((await body<{ isActive: boolean }>(await http.get(`${base}/${hook.id}`))).isActive).toBe(false);

  expect((await body<Array<{ id: string }>>(await http.get(base))).map((w) => w.id)).toContain(hook.id);

  // No delivery has arrived, so the event list is empty but the call answers with a list.
  expect(await body<unknown[]>(await http.get(`${base}/${hook.id}/events`))).toEqual([]);

  await body(await http.del(`${base}/${hook.id}`));
  expect((await http.get(`${base}/${hook.id}`)).status()).toBe(404);
  expect((await body<Array<{ id: string }>>(await http.get(base))).map((w) => w.id)).not.toContain(hook.id);
});

test('API-workspace-webhooks-01 a webhook is not reachable through another workspace', async ({ request }) => {
  const http = api(request);
  const base = `/workspaces/${http.workspaceId}/webhooks`;
  // The bearer secret is never returned (even to the owner), so it cannot prove "no data". The
  // mapped column id is: the owner's read carries it, a refusal must not.
  const hook = await body<{ id: string }>(await create(request, newSecret()));
  bin.also((h) => h.del(`${base}/${hook.id}`));

  const second = await createSecondWorkspace(request, bin);
  test.skip('refused' in second, 'refused' in second ? second.refused : '');
  if ('refused' in second) return;
  const other = api(request, second.workspaceId);
  const theirs = `/workspaces/${second.workspaceId}/webhooks`;
  const secret = emailId;
  expect(await (await http.get(`${base}/${hook.id}`)).text()).toContain(secret);

  await expectRefused(await other.get(`${theirs}/${hook.id}`), secret);
  await expectRefused(await other.put(`${theirs}/${hook.id}`, { isActive: false }), secret);
  await expectRefused(await other.get(`${theirs}/${hook.id}/events`), secret);
  expect((await body<Array<{ id: string }>>(await other.get(theirs))).map((w) => w.id)).not.toContain(hook.id);
  expect((await body<{ isActive: boolean }>(await http.get(`${base}/${hook.id}`))).isActive).toBe(true);
});
