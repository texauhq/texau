import { randomUUID } from 'node:crypto';
import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import {
  Bin,
  addTextColumn,
  api,
  body,
  cell,
  createTable,
  createWorkbook,
  getRows,
  openTable,
  secondSession,
  seedColumn,
  setCell,
  typeIntoCell,
  uniqueName,
} from './helpers';

// Two browsers on one table. Browser A is the saved session (the `page` fixture); browser B is
// a second context with its own sign-in (`secondSession`), so each holds a different token.
// Edits go through the grid the way a user makes them; the checks read the other browser's
// grid, never a reload, except where a test says so. Events travel over the table's SSE stream
// (`GET /tables/:id/subscribe`); each page waits for that stream before anything is written, or
// an early write would be missed and the test would be flaky for the wrong reason.
//
// The file runs serially on one worker: B is signed in once (the login route allows a burst of
// 5, then one per 12 s) and shared by the tests, each of which builds its own table.

test.describe.configure({ mode: 'serial' });

/** The time the plan gives a write to reach the other browser. */
const PROPAGATION = { timeout: 3_000 };

const bin = new Bin();
let workbookId = '';
let contextB: BrowserContext;
let pageB: Page;

test.beforeAll(async ({ playwright, browser }) => {
  test.setTimeout(300_000);
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('concurrent')));
    bin.workbook(workbookId);
  } finally {
    await ctx.dispose();
  }
  ({ context: contextB, page: pageB } = await secondSession(browser));
});

test.afterAll(async ({ playwright }) => {
  await contextB?.close();
  await bin.empty(playwright);
});

type Fixture = { tableId: string; nameId: string; otherId: string; rowId: string };

/** A blank table with Name and Other text columns and one row whose Name is `start`. */
async function twoColumnTable(page: Page, label: string): Promise<Fixture> {
  const { tableId } = await createTable(page, workbookId, `${label}-${Date.now()}`, { blank: true });
  const nameId = await addTextColumn(page, tableId, 'Name');
  const otherId = await addTextColumn(page, tableId, 'Other');
  const rows = await seedColumn(page, tableId, nameId, ['start']);
  return { tableId, nameId, otherId, rowId: rows[0].id };
}

/** Opens the table and returns once the page's SSE stream is connected. */
async function openLive(page: Page, tableId: string): Promise<void> {
  const connected = page.waitForResponse(
    (res) => new URL(res.url()).pathname.endsWith(`/tables/${tableId}/subscribe`) && res.status() === 200,
    { timeout: 30_000 }
  );
  await openTable(page, workbookId, tableId);
  await connected;
}

async function openBoth(pageA: Page, tableId: string): Promise<void> {
  await openLive(pageA, tableId);
  await openLive(pageB, tableId);
}

const textOf = async (page: Page, column: string, row = 0): Promise<string> =>
  (await (await cell(page, row, column)).innerText()).trim();

test('UI-conc-01 an edit in A shows in B within 3 s without a reload', async ({ page }) => {
  const { tableId } = await twoColumnTable(page, 'conc-visible');
  await openBoth(page, tableId);
  await expect(await cell(pageB, 0, 'Name')).toContainText('start');

  await typeIntoCell(page, await cell(page, 0, 'Name'), 'from A');
  await expect(await cell(pageB, 0, 'Name')).toContainText('from A', PROPAGATION);
});

test('UI-conc-02 edits to different cells of one row, made together, both survive', async ({ page }) => {
  const { tableId } = await twoColumnTable(page, 'conc-different');
  await openBoth(page, tableId);

  const nameInA = await cell(page, 0, 'Name');
  const otherInB = await cell(pageB, 0, 'Other');
  await Promise.all([typeIntoCell(page, nameInA, 'name by A'), typeIntoCell(pageB, otherInB, 'other by B')]);

  for (const view of [page, pageB]) {
    await expect(await cell(view, 0, 'Name')).toContainText('name by A', PROPAGATION);
    await expect(await cell(view, 0, 'Other')).toContainText('other by B', PROPAGATION);
  }
});

test('UI-conc-03 edits to the same cell, made together, end with one value everywhere', async ({ page }) => {
  const { tableId, nameId, rowId } = await twoColumnTable(page, 'conc-same');
  await openBoth(page, tableId);

  const waitForEdit = (editor: Page, value: string) => editor.waitForResponse((response) => {
    const request = response.request();
    if (request.method() !== 'PATCH' || !new URL(response.url()).pathname.endsWith(`/tables/${tableId}/cell`)) return false;
    const payload = request.postDataJSON();
    return payload?.rowId === rowId && payload.columnId === nameId && payload.value === value;
  });
  const nameInA = await cell(page, 0, 'Name');
  const nameInB = await cell(pageB, 0, 'Name');
  const [writeA, writeB] = await Promise.all([
    waitForEdit(page, 'same by A'),
    waitForEdit(pageB, 'same by B'),
    typeIntoCell(page, nameInA, 'same by A'),
    typeIntoCell(pageB, nameInB, 'same by B'),
  ]);
  expect(writeA.ok(), `Browser A PATCH returned ${writeA.status()}`).toBe(true);
  expect(writeB.ok(), `Browser B PATCH returned ${writeB.status()}`).toBe(true);

  // With both writes committed, both pages must settle on the server's winning value.
  let winner = '';
  await expect
    .poll(async () => {
      winner = String((await getRows(page, tableId)).rows[0]?.[nameId]?.value ?? '');
      const [a, b] = [await textOf(page, 'Name'), await textOf(pageB, 'Name')];
      return ['same by A', 'same by B'].includes(winner) && a === winner && b === winner;
    }, PROPAGATION)
    .toBe(true);

  // A reload of either page shows it too.
  await page.reload();
  await pageB.reload();
  await expect(await cell(page, 0, 'Name')).toContainText(winner);
  await expect(await cell(pageB, 0, 'Name')).toContainText(winner);
});

test('UI-conc-04 an open editor keeps its text when the cell changes remotely, then wins on commit', async ({
  page,
  request,
}) => {
  const { tableId, nameId, otherId, rowId } = await twoColumnTable(page, 'conc-editor');
  await openBoth(page, tableId);

  // B opens the editor on the cell and types, without committing.
  const nameInB = await cell(pageB, 0, 'Name');
  await nameInB.dblclick();
  const editor = nameInB.locator('input');
  await expect(editor).toBeVisible();
  await pageB.keyboard.press('ControlOrMeta+A');
  await pageB.keyboard.type('typed by B');

  // Writes made with A's session token: the Name cell B is editing, then a different cell. Both
  // events travel B's one SSE stream in order, so once B's grid shows the second, B has already
  // handled the first, and its open editor is what is under test.
  await setCell(request, tableId, rowId, nameId, 'set by A');
  await setCell(request, tableId, rowId, otherId, 'delivered');
  await expect(await cell(pageB, 0, 'Other')).toContainText('delivered', PROPAGATION);
  await expect(await cell(page, 0, 'Name')).toContainText('set by A', PROPAGATION);
  await expect(editor).toHaveValue('typed by B');

  // Committing wins: both grids end on B's text.
  await pageB.keyboard.press('Enter');
  await expect(await cell(pageB, 0, 'Name')).toContainText('typed by B', PROPAGATION);
  await expect(await cell(page, 0, 'Name')).toContainText('typed by B', PROPAGATION);
  expect((await getRows(page, tableId)).rows[0]?.[nameId]?.value).toBe('typed by B');
});

test('UI-conc-05 a write made with the session token shows in row history with the user name', async ({
  page,
  request,
}) => {
  const { tableId, nameId, rowId } = await twoColumnTable(page, 'conc-history');
  await openTable(page, workbookId, tableId);

  // GET /users/me is `{ data: { firstName, lastName } }`; the history label is the trimmed
  // "first last" (services/cell_history.go userLabel), and the page falls back to the actor type.
  const me = await body<{ firstName?: string; lastName?: string }>(await api(request).get('/users/me'));
  const apiLabel = `${me.firstName ?? ''} ${me.lastName ?? ''}`.trim();
  const label = apiLabel || 'user';

  await setCell(request, tableId, rowId, nameId, 'history value');
  // The history response is `{ items, page, limit, total }`, newest first.
  await expect
    .poll(
      async () => {
        const history = await body<{ items: Array<{ newValue: unknown; actor: { type: string; label: string } }> }>(
          await api(request).get(`/tables/${tableId}/rows/${rowId}/history`)
        );
        const item = history.items.find((entry) => entry.newValue === 'history value');
        return item ? `${item.actor.type}:${item.actor.label}` : null;
      },
      { timeout: 15_000 }
    )
    .toBe(`user:${apiLabel}`);

  // Self-host has no grid context menu: the pinned serial cell shows a hover button
  // (AGSerialColumn.tsx "Row history") that opens the row history dialog (openRowHistory.ts).
  const serial = page.locator('.ag-pinned-left-cols-container .ag-row[row-index="0"]');
  await serial.hover();
  await serial.getByRole('button', { name: 'Row history' }).click();
  const line = page.getByRole('dialog').getByRole('listitem').filter({ hasText: 'history value' });
  await expect(line).toBeVisible();
  await expect(line).toContainText(label);
});

test('UI-conc-06 an edit in B clears a failed status and its error in A without a reload', async ({ page }) => {
  const { tableId, nameId } = await twoColumnTable(page, 'conc-failed');
  const message = 'Injected failure text';

  // A real failed cell needs the workflow service. Instead, A's data responses are rewritten
  // so the Name cell reads `failed` with an error text; the SSE stream stays real. Rewriting
  // stops before B edits, so anything A shows afterwards came from the event.
  let inject = true;
  let dataFetches = 0;
  const isData = (pathname: string) => pathname.endsWith(`/tables/${tableId}/data`);
  page.on('request', (req) => {
    if (req.method() === 'GET' && isData(new URL(req.url()).pathname)) {
      dataFetches++;
    }
  });
  await page.route(
    (url) => isData(url.pathname),
    async (route) => {
      if (!inject || route.request().method() !== 'GET') {
        await route.fallback();
        return;
      }
      const response = await route.fetch();
      const json = (await response.json()) as { data: Array<Record<string, any>> };
      for (const row of json.data) {
        row[nameId] = { ...(row[nameId] ?? {}), status: 'failed', userErrorMessage: message };
      }
      await route.fulfill({ response, json });
    }
  );

  await openBoth(page, tableId);
  const nameInA = await cell(page, 0, 'Name');
  await expect(nameInA).toContainText(message);

  inject = false;
  const fetchesBefore = dataFetches;
  await typeIntoCell(pageB, await cell(pageB, 0, 'Name'), 'fixed by B');

  await expect(nameInA).toContainText('fixed by B', PROPAGATION);
  await expect(nameInA).not.toContainText(message);
  // No refetch and no navigation: the status and error cleared from the event itself.
  expect(dataFetches).toBe(fetchesBefore);
});

test('UI-conc-07 after a bulk write raises the row version, later edits still reach the other browser', async ({
  page,
  request,
}) => {
  const { tableId, nameId, otherId, rowId } = await twoColumnTable(page, 'conc-bulk');
  await openBoth(page, tableId);

  // PATCH /tables/:id/cells/bulk (source `manual` is one of paste|fill|clear|manual). A bulk
  // write raises a row's version by its cell count, so only the ordering is relied on here.
  await body(
    await api(request).patch(`/tables/${tableId}/cells/bulk`, {
      clientRequestId: randomUUID(),
      source: 'manual',
      edits: [
        { rowId, columnId: nameId, value: 'bulk one' },
        { rowId, columnId: otherId, value: 'bulk two' },
      ],
    })
  );
  // The bulk event may be a row refresh rather than a cell patch, so allow it longer.
  const slower = { timeout: 15_000 };
  await expect(await cell(page, 0, 'Name')).toContainText('bulk one', slower);
  await expect(await cell(pageB, 0, 'Other')).toContainText('bulk two', slower);

  // A single edit after the bulk write still lands in the other browser.
  await typeIntoCell(pageB, await cell(pageB, 0, 'Name'), 'after bulk');
  await expect(await cell(page, 0, 'Name')).toContainText('after bulk', PROPAGATION);
});
