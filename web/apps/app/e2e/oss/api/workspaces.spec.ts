import { randomUUID } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { Bin, api, body, createSecondWorkspace, expectRefused } from '../helpers';

// API-workspaces-01: create, read, update, list and delete a workspace, and a call to a
// workspace the account does not belong to. A second user cannot be created on a self-host
// server (sign-ups close after the first account), so "another workspace" here is a workspace
// id the account has no membership in. The create body needs the organisation id, which
// `GET /users/me` lists next to each workspace (entities/requests/workspace_request.go;
// create answers 201 with `{ message, data }`).

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('API-workspaces-01 create, read, rename, list and delete a workspace', async ({ request }) => {
  const created = await createSecondWorkspace(request, bin);
  test.skip('refused' in created, 'refused' in created ? created.refused : '');
  if ('refused' in created) return;
  const http = api(request);
  const id = created.workspaceId;

  const read = await body<{ id: string; name: string; role?: string }>(await http.get(`/workspaces/${id}`));
  expect(read.id).toBe(id);

  const renamed = `${read.name}-renamed`;
  expect((await body<{ name: string }>(await http.put(`/workspaces/${id}`, { name: renamed }))).name).toBe(renamed);
  expect((await body<{ name: string }>(await http.get(`/workspaces/${id}`))).name).toBe(renamed);

  const listed = await body<Array<{ id: string }>>(await http.get('/workspaces'));
  expect(listed.map((w) => w.id)).toContain(id);

  await body(await http.del(`/workspaces/${id}`));
  const after = await body<Array<{ id: string }>>(await http.get('/workspaces'));
  expect(after.map((w) => w.id)).not.toContain(id);
  expect([403, 404]).toContain((await http.get(`/workspaces/${id}`)).status());
});

// The seeded system workspace exists (db/seeds/0001_system_organization.sql) and the seed adds
// no members, so the QA account is a real non-member. The membership middleware answers 403
// for it (middleware/workspace_member.go: "not a member"); a missing membership check would
// answer 200 here. A second user cannot be created on a self-host server (sign-ups close after
// the first account), so this is the one real workspace the account does not belong to.
const SYSTEM_WORKSPACE = '00000000-0000-4000-8000-000000000002';

test('API-workspaces-01 an existing workspace the account is not a member of answers 403', async ({ request }) => {
  const http = api(request);
  // A refusal must not carry workspace data: `"slug"` and `"scheduledAt"` appear only in those bodies.
  const read = await http.get(`/workspaces/${SYSTEM_WORKSPACE}`);
  expect(read.status()).toBe(403);
  expect(await read.text()).not.toContain('"slug"');
  const rename = await http.put(`/workspaces/${SYSTEM_WORKSPACE}`, { name: 'taken over' });
  expect(rename.status()).toBe(403);
  const schedules = await http.get(`/workspaces/${SYSTEM_WORKSPACE}/schedules`);
  expect(schedules.status()).toBe(403);
  expect(await schedules.text()).not.toContain('"scheduledAt"');
  expect((await body<Array<{ id: string }>>(await http.get('/workspaces'))).map((w) => w.id)).not.toContain(
    SYSTEM_WORKSPACE
  );
});

test('API-workspaces-01 a workspace id that does not exist is refused', async ({ request }) => {
  const http = api(request);
  const missing = randomUUID();
  await expectRefused(await http.get(`/workspaces/${missing}`), '"slug"');
  await expectRefused(await http.put(`/workspaces/${missing}`, { name: 'taken over' }), '"slug"');
});
