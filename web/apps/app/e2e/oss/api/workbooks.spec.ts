import { expect, test } from '@playwright/test';
import { Bin, api, body, createSecondWorkspace, expectRefused, uniqueName } from '../helpers';

// API-workbooks-01: create, read, update, delete and one cross-workspace call, through the
// session token and the saved workspace. Routes and bodies are from router.go,
// entities/requests/workbook_request.go and handlers/workbook_handler.go (responses are
// `{ message, data }`, the list is `{ data, pagination }`).

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('API-workbooks-01 create, read, rename, list and delete a workbook', async ({ request }) => {
  const http = api(request);
  const name = uniqueName('api-wb');

  const created = await body<{ id: string; name: string }>(
    await http.post('/workbooks?createDefaultTable=false', { workspaceId: http.workspaceId, name })
  );
  bin.workbook(created.id);
  expect(created.name).toBe(name);

  const read = await body<{ id: string; name: string }>(await http.get(`/workbooks/${created.id}`));
  expect(read).toMatchObject({ id: created.id, name });

  const renamed = `${name}-renamed`;
  const updated = await body<{ name: string }>(await http.patch(`/workbooks/${created.id}`, { name: renamed }));
  expect(updated.name).toBe(renamed);
  expect((await body<{ name: string }>(await http.get(`/workbooks/${created.id}`))).name).toBe(renamed);

  const listed = await body<Array<{ id: string }>>(
    await http.get(`/workbooks?search=${encodeURIComponent(renamed)}`)
  );
  expect(listed.map((w) => w.id)).toContain(created.id);

  await body(await http.del('/workbooks', { workbookIds: [created.id] }));
  expect((await http.get(`/workbooks/${created.id}`)).status()).toBe(404);
  const after = await body<Array<{ id: string }>>(await http.get(`/workbooks?search=${encodeURIComponent(renamed)}`));
  expect(after.map((w) => w.id)).not.toContain(created.id);
});

test('API-workbooks-01 a workbook is not reachable through another workspace', async ({ request }) => {
  const http = api(request);
  const name = uniqueName('api-wb-scope');
  const wb = await body<{ id: string }>(
    await http.post('/workbooks?createDefaultTable=false', { workspaceId: http.workspaceId, name })
  );
  bin.workbook(wb.id);

  const second = await createSecondWorkspace(request, bin);
  test.skip('refused' in second, 'refused' in second ? second.refused : '');
  if ('refused' in second) return;
  const other = api(request, second.workspaceId);

  await expectRefused(await other.get(`/workbooks/${wb.id}`), name);
  await expectRefused(await other.patch(`/workbooks/${wb.id}`, { name: 'taken over' }), name);
  // The workbook is untouched and absent from the other workspace's list.
  expect((await body<{ name: string }>(await http.get(`/workbooks/${wb.id}`))).name).toBe(name);
  const theirs = await body<Array<{ id: string }>>(await other.get('/workbooks'));
  expect(theirs.map((w) => w.id)).not.toContain(wb.id);
});
