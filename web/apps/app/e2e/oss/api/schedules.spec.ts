import { expect, test } from '@playwright/test';
import {
  Bin,
  api,
  body,
  createRunnableTable,
  createSecondWorkspace,
  createWorkbook,
  expectRefused,
  uniqueName,
} from '../helpers';

// API-workspace-schedules-01: create, read, update, list, history, delete and a cross-workspace
// call. The create body is the one the UI sends (mode `once`, a future `scheduledAt`, a UTC
// timezone); responses are `{ message, data }` and the list is `{ data, pagination }`
// (handlers/scheduled_jobs.go, entities/requests/scheduled_job_request.go).

const bin = new Bin();
let tableId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    const { workbookId } = await createWorkbook(ctx, uniqueName('api-schedules'));
    bin.workbook(workbookId);
    ({ tableId } = await createRunnableTable(ctx, workbookId, 'Scheduled'));
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

const inDays = (days: number) => {
  const at = new Date(Date.now() + days * 86_400_000);
  at.setUTCHours(10, 0, 0, 0);
  return at.toISOString();
};

const create = (request: Parameters<typeof api>[0], name: string) => {
  const http = api(request);
  return http.post(`/workspaces/${http.workspaceId}/schedules`, {
    name,
    tableInstanceId: tableId,
    mode: 'once',
    scheduledAt: inDays(3),
    userTimezone: 'UTC',
  });
};

test('API-workspace-schedules-01 create, read, update, list, history and delete a schedule', async ({ request }) => {
  const http = api(request);
  const base = `/workspaces/${http.workspaceId}/schedules`;
  const name = `api-sched-${Date.now()}`;

  const job = await body<{ id: string; name: string }>(await create(request, name));
  bin.also((h) => h.del(`${base}/${job.id}`));
  expect(job.name).toBe(name);

  expect(await body<{ id: string; name: string }>(await http.get(`${base}/${job.id}`))).toMatchObject({
    id: job.id,
    name,
  });

  const renamed = `${name}-renamed`;
  expect((await body<{ name: string }>(await http.put(`${base}/${job.id}`, { name: renamed }))).name).toBe(renamed);
  expect((await body<{ name: string }>(await http.get(`${base}/${job.id}`))).name).toBe(renamed);

  const listed = await body<Array<{ id: string }>>(await http.get(base));
  expect(listed.map((j) => j.id)).toContain(job.id);

  // A schedule that has not run has no history yet, but the call answers with a list.
  expect(Array.isArray(await body(await http.get(`${base}/${job.id}/history`)))).toBe(true);

  await body(await http.del(`${base}/${job.id}`));
  expect((await http.get(`${base}/${job.id}`)).status()).toBe(404);
  const after = await body<Array<{ id: string }>>(await http.get(base));
  expect(after.map((j) => j.id)).not.toContain(job.id);
});

test('API-workspace-schedules-01 a schedule is not reachable through another workspace', async ({ request }) => {
  const http = api(request);
  const base = `/workspaces/${http.workspaceId}/schedules`;
  const name = `api-sched-scope-${Date.now()}`;
  const job = await body<{ id: string }>(await create(request, name));
  bin.also((h) => h.del(`${base}/${job.id}`));

  const second = await createSecondWorkspace(request, bin);
  test.skip('refused' in second, 'refused' in second ? second.refused : '');
  if ('refused' in second) return;
  const other = api(request, second.workspaceId);
  const theirs = `/workspaces/${second.workspaceId}/schedules`;

  await expectRefused(await other.get(`${theirs}/${job.id}`), name);
  await expectRefused(await other.put(`${theirs}/${job.id}`, { name: 'taken over' }), name);
  expect((await body<Array<{ id: string }>>(await other.get(theirs))).map((j) => j.id)).not.toContain(job.id);
  expect((await body<{ name: string }>(await http.get(`${base}/${job.id}`))).name).toBe(name);
});
