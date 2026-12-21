import { expect, test } from '@playwright/test';
import {
  Bin,
  addRows,
  addTextColumn,
  api,
  body,
  createSecondWorkspace,
  createTable,
  createWorkbook,
  expectRefused,
  getRows,
  setCell,
  uniqueName,
} from '../helpers';

// API-tables-01: the table, its columns, rows and cells. Routes are from router.go
// (`/tables/...`, scoped by X-Workspace-Id) and `DELETE /workspaces/:ws/tables/:id`. The table
// responses are `{ message, data }`; the data endpoint is `{ data: rows, pagination }`.

const bin = new Bin();
let workbookId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('api-tables')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

test('API-tables-01 create a table, add a column and rows, edit a cell, rename and delete it', async ({ request }) => {
  const http = api(request);
  const name = `api-table-${Date.now()}`;
  const { tableId } = await createTable(request, workbookId, name, { blank: true });

  const read = await body<{ id: string; name: string }>(await http.get(`/tables/${tableId}`));
  expect(read).toMatchObject({ id: tableId, name });

  const columnId = await addTextColumn(request, tableId, 'Name');
  await addRows(request, tableId, 2);
  const { rows, total } = await getRows(request, tableId);
  expect(total).toBe(2);

  await setCell(request, tableId, rows[0].id, columnId, 'hello');
  expect((await getRows(request, tableId)).rows.find((r) => r.id === rows[0].id)?.[columnId]?.value).toBe('hello');

  const renamed = `${name}-renamed`;
  const updated = await body<{ name: string }>(await http.patch(`/tables/${tableId}`, { name: renamed }));
  expect(updated.name).toBe(renamed);
  expect((await body<{ name: string }>(await http.get(`/tables/${tableId}`))).name).toBe(renamed);

  await body(await http.del(`/workspaces/${http.workspaceId}/tables/${tableId}`));
  expect((await http.get(`/tables/${tableId}`)).status()).toBe(404);
});

test('API-tables-01 a table and its rows are not reachable through another workspace', async ({ request }) => {
  const http = api(request);
  const name = `api-table-scope-${Date.now()}`;
  const { tableId } = await createTable(request, workbookId, name, { blank: true });
  const columnId = await addTextColumn(request, tableId, 'Name');
  await addRows(request, tableId, 1);
  const marker = `marker-${Date.now()}`;
  const [row] = (await getRows(request, tableId)).rows;
  await setCell(request, tableId, row.id, columnId, marker);

  const second = await createSecondWorkspace(request, bin);
  test.skip('refused' in second, 'refused' in second ? second.refused : '');
  if ('refused' in second) return;
  const other = api(request, second.workspaceId);

  // Positive control: the same header reaches this workspace's own routes, so the refusals
  // below come from scoping and not from a role, read-only or entitlement answer.
  expect((await other.get('/workbooks')).ok()).toBe(true);

  await expectRefused(await other.get(`/tables/${tableId}`), name);
  await expectRefused(await other.get(`/tables/${tableId}/data?page=1&limit=10`), marker);
  await expectRefused(await other.patch(`/tables/${tableId}/cell`, { rowId: row.id, columnId, value: 'overwritten' }), marker);
  await expectRefused(await other.patch(`/tables/${tableId}`, { name: 'taken over' }), name);
  // DeleteTable scopes by workspace and rolls back when no row matches (data/table_repo.go), so a
  // foreign delete is safe to try; it must be refused, and the table must survive.
  await expectRefused(await other.del(`/workspaces/${second.workspaceId}/tables/${tableId}`), name);
  // Nothing changed for the owner.
  expect((await getRows(request, tableId)).rows[0]?.[columnId]?.value).toBe(marker);
  expect((await body<{ name: string }>(await http.get(`/tables/${tableId}`))).name).toBe(name);
});


test('[QA13] an admin can restore a table and its stored cell under a live workbook', async ({ request }) => {
  const http = api(request);
  const { tableId } = await createTable(request, workbookId, uniqueName('restore-table'), { blank: true });
  const column = await addTextColumn(request, tableId, 'Name');
  await addRows(request, tableId, 1);
  const [row] = (await getRows(request, tableId)).rows;
  await setCell(request, tableId, row.id, column, 'keep this cell');
  await body(await http.del(`/workspaces/${http.workspaceId}/tables/${tableId}`));
  expect((await http.get(`/tables/${tableId}`)).status()).toBe(404);

  const restore = await http.put(`/workspaces/${http.workspaceId}/tables/restore/${tableId}`);
  expect(restore.status()).toBe(200);
  const saved = await getRows(request, tableId);
  expect(saved.total).toBe(1);
  expect(saved.rows[0]).toMatchObject({ id: row.id, [column]: { value: 'keep this cell' } });
});
