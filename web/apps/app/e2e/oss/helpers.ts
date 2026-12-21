import fs from 'node:fs';
import path from 'node:path';
import {
  expect,
  type APIRequestContext,
  type APIResponse,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
  type PlaywrightWorkerArgs,
} from '@playwright/test';

// Shared helpers for the self-host flow specs (project `oss`, E2E_AUTH=local).
//
// Setup and teardown go through the backend API with the session the sign-in setup saved,
// so each spec exercises one flow through the UI. Routes and payloads here were read from
// services/backend/router/router.go and the request structs under entities/requests.

const AUTH_FILE = path.join(__dirname, '..', '.auth', 'oss.json');
const SESSION_COOKIE = 'tx_session';
const WORKSPACE_KEY = 'texau_active_workspace';

export const apiUrl = (process.env.E2E_API_URL || 'http://localhost:8080/api/v1').replace(/\/$/, '');
/** Backend origin without /api/v1: the public webhook route lives here. */
export const backendOrigin = new URL(apiUrl).origin;
export const qaEmail = process.env.E2E_EMAIL || 'qa@example.com';
export const qaPassword = process.env.E2E_PASSWORD || 'correct horse battery';

type StorageState = {
  cookies: Array<{ name: string; value: string }>;
  origins: Array<{ localStorage: Array<{ name: string; value: string }> }>;
};

/** The token and workspace id the setup project saved for the QA account. */
export function savedSession(): { token: string; workspaceId: string } {
  let state: StorageState;
  try {
    state = JSON.parse(fs.readFileSync(AUTH_FILE, 'utf8')) as StorageState;
  } catch (err) {
    throw new Error(`cannot read ${AUTH_FILE}: run the oss-setup project first (${String(err)})`);
  }
  const token = state.cookies.find((c) => c.name === `__Host-${SESSION_COOKIE}`)?.value
    ?? state.cookies.find((c) => c.name === SESSION_COOKIE)?.value;
  const workspaceId = state.origins
    .flatMap((o) => o.localStorage)
    .find((entry) => entry.name === WORKSPACE_KEY)?.value;
  if (!token) {
    throw new Error(`no ${SESSION_COOKIE} cookie in ${AUTH_FILE}`);
  }
  if (!workspaceId) {
    throw new Error(`no ${WORKSPACE_KEY} in ${AUTH_FILE}: the setup did not reach /workbooks`);
  }
  return { token, workspaceId };
}

export type Api = {
  workspaceId: string;
  get(url: string): Promise<APIResponse>;
  post(url: string, data?: unknown): Promise<APIResponse>;
  put(url: string, data?: unknown): Promise<APIResponse>;
  patch(url: string, data?: unknown): Promise<APIResponse>;
  del(url: string, data?: unknown): Promise<APIResponse>;
};

/**
 * Wraps a request context so every call carries the QA session token and workspace id.
 * `workspaceId` overrides the saved workspace (for the cross-workspace API specs).
 */
export function api(request: APIRequestContext, workspaceOverride?: string): Api {
  const { token, workspaceId: savedWorkspaceId } = savedSession();
  const workspaceId = workspaceOverride ?? savedWorkspaceId;
  const headers = { Authorization: `Bearer ${token}`, 'X-Workspace-Id': workspaceId };
  const full = (url: string) => (url.startsWith('http') ? url : `${apiUrl}${url}`);
  return {
    workspaceId,
    get: (url) => request.get(full(url), { headers }),
    post: (url, data) => request.post(full(url), { headers, data }),
    put: (url, data) => request.put(full(url), { headers, data }),
    patch: (url, data) => request.patch(full(url), { headers, data }),
    del: (url, data) => request.delete(full(url), { headers, data }),
  };
}

/** Throws with the body when the response is not 2xx; returns the unwrapped `data` field. */
export async function body<T = any>(res: APIResponse): Promise<T> {
  const text = await res.text();
  if (!res.ok()) {
    throw new Error(`${res.url()} -> HTTP ${res.status()}: ${text.slice(0, 400)}`);
  }
  const parsed = text ? JSON.parse(text) : {};
  return (parsed && typeof parsed === 'object' && 'data' in parsed ? parsed.data : parsed) as T;
}

type Source = Page | APIRequestContext;
const requestOf = (source: Source): APIRequestContext => ('request' in source ? source.request : source);

// The random tail: with fullyParallel each worker runs a spec's beforeAll, and two workers can
// start in the same millisecond (the server refuses a duplicate workbook name).
export function uniqueName(spec: string): string {
  return `qa-${spec}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
}

/** The workbook and table name inputs cut text at 15 characters (NAME_MAX in WorkbooksList.tsx, MAX_TABLE_NAME_LENGTH in the workbook layout). */
const UI_NAME_MAX = 15;

/**
 * A unique name that survives the UI's 15-character name inputs, for specs that type a name
 * into the create or rename dialogs (`uniqueName` is ~30 characters and would be cut, so a
 * later search for the full name finds nothing). `spare` is the number of characters the spec
 * appends afterwards (a rename suffix); the call throws if the result would not fit.
 */
export function shortName(tag: string, spare = 0): string {
  const name = `${tag}-${Date.now().toString(36)}`;
  if (name.length + spare > UI_NAME_MAX) {
    throw new Error(`shortName ${name} (+${spare}) is longer than the ${UI_NAME_MAX}-character UI limit`);
  }
  return name;
}

/** A workbook with no default table, so the spec controls what the first table holds. */
export async function createWorkbook(source: Source, name: string): Promise<{ workbookId: string }> {
  const http = api(requestOf(source));
  const created = await body<{ id: string }>(
    await http.post('/workbooks?createDefaultTable=false', { workspaceId: http.workspaceId, name })
  );
  return { workbookId: created.id };
}

/** `blank` skips the default column and row the backend adds to a new table. */
export async function createTable(
  source: Source,
  workbookId: string,
  name: string,
  opts: { blank?: boolean } = {}
): Promise<{ tableId: string }> {
  const http = api(requestOf(source));
  const created = await body<{ id: string }>(
    await http.post('/tables', {
      workspaceId: http.workspaceId,
      workbookId,
      name,
      ...(opts.blank ? { createDefaults: false } : {}),
    })
  );
  return { tableId: created.id };
}

export async function openTable(page: Page, workbookId: string, tableId: string): Promise<void> {
  await page.goto(`/workbooks/${workbookId}/${tableId}`);
  await expect(page.locator('.ag-root')).toBeVisible({ timeout: 30_000 });
}

export type ApiColumn = { id: string; displayName: string; columnType: string; dataType: string };

export async function getColumns(source: Source, tableId: string): Promise<ApiColumn[]> {
  const table = await body<{ columns?: ApiColumn[] }>(await api(requestOf(source)).get(`/tables/${tableId}`));
  return table.columns ?? [];
}

export async function columnIdOf(source: Source, tableId: string, displayName: string): Promise<string> {
  const column = (await getColumns(source, tableId)).find((c) => c.displayName === displayName);
  if (!column) {
    throw new Error(`table ${tableId} has no column named ${displayName}`);
  }
  return column.id;
}

export async function addTextColumn(
  source: Source,
  tableId: string,
  displayName: string,
  dataType: 'text' | 'number' = 'text'
): Promise<string> {
  const column = await body<{ id: string }>(
    await api(requestOf(source)).post(`/tables/${tableId}/columns`, {
      displayName,
      columnType: 'static',
      dataType,
    })
  );
  return column.id;
}

/**
 * A derived text column that reads `sourceId`: its value is "echo-" followed by the source cell.
 * The formula validator only accepts `+` between numbers (internal/formula/validator), so the
 * text is joined with CONCAT. `extra` is merged into `derivedConfig` (for example `run_settings`).
 */
export async function addEchoColumn(
  source: Source,
  tableId: string,
  sourceId: string,
  extra: Record<string, unknown> = {},
  displayName = 'Echo'
): Promise<string> {
  const column = await body<{ id: string }>(
    await api(requestOf(source)).post(`/tables/${tableId}/columns`, {
      displayName,
      columnType: 'derived',
      dataType: 'text',
      derivedConfig: { formula: `CONCAT("echo-", {{${sourceId}}})`, ...extra },
    })
  );
  return column.id;
}

/**
 * A blank table a schedule can be attached to: the server refuses a schedule on a table whose
 * columns are all static (services/scheduled_job.go), so it gets a text column and a derived one.
 */
export async function createRunnableTable(
  source: Source,
  workbookId: string,
  name: string
): Promise<{ tableId: string }> {
  const { tableId } = await createTable(source, workbookId, name, { blank: true });
  const sourceId = await addTextColumn(source, tableId, 'Name');
  await addEchoColumn(source, tableId, sourceId);
  return { tableId };
}

export async function addRows(source: Source, tableId: string, count: number): Promise<void> {
  await body(await api(requestOf(source)).post(`/tables/${tableId}/rows`, { count }));
}

export type ApiRow = { id: string } & Record<string, any>;

export async function getRows(
  source: Source,
  tableId: string,
  query = 'page=1&limit=100'
): Promise<{ rows: ApiRow[]; total: number }> {
  const res = await api(requestOf(source)).get(`/tables/${tableId}/data?${query}`);
  const text = await res.text();
  if (!res.ok()) {
    throw new Error(`GET /tables/${tableId}/data -> HTTP ${res.status()}: ${text.slice(0, 300)}`);
  }
  const parsed = JSON.parse(text) as { data: ApiRow[]; pagination: { total: number } };
  return { rows: parsed.data, total: parsed.pagination.total };
}

export async function setCell(
  source: Source,
  tableId: string,
  rowId: string,
  columnId: string,
  value: unknown
): Promise<void> {
  await body(await api(requestOf(source)).patch(`/tables/${tableId}/cell`, { rowId, columnId, value }));
}

/** Fills the first `values.length` rows of a column, creating rows when the table has fewer. */
export async function seedColumn(source: Source, tableId: string, columnId: string, values: unknown[]): Promise<ApiRow[]> {
  let { rows } = await getRows(source, tableId);
  if (rows.length < values.length) {
    await addRows(source, tableId, values.length - rows.length);
    rows = (await getRows(source, tableId)).rows;
  }
  for (const [i, value] of values.entries()) {
    await setCell(source, tableId, rows[i].id, columnId, value);
  }
  return rows;
}

/**
 * One call per workbook: the bulk route answers 404 for the whole batch when any id is already
 * gone (a spec that deleted its own workbook), which would leave the others behind.
 */
export async function deleteWorkbooks(source: Source, workbookIds: string[]): Promise<void> {
  const http = api(requestOf(source));
  for (const id of new Set(workbookIds)) {
    await http.del('/workbooks', { workbookIds: [id] }).catch(() => undefined);
  }
}

/**
 * Remembers what a spec created so `afterAll` can remove it. Spec files create their own
 * instance: files in one worker run one after another, so ids never cross specs.
 */
export class Bin {
  private workbooks: string[] = [];
  private extra: Array<(http: Api) => Promise<unknown>> = [];

  workbook(id: string): string {
    this.workbooks.push(id);
    return id;
  }

  /** Registers a cleanup call (a schedule, a webhook) that runs before the workbooks go. */
  also(fn: (http: Api) => Promise<unknown>): void {
    this.extra.push(fn);
  }

  async empty(playwright: PlaywrightWorkerArgs['playwright']): Promise<void> {
    const ctx = await playwright.request.newContext();
    try {
      const http = api(ctx);
      for (const fn of this.extra) {
        await fn(http).catch(() => undefined);
      }
      await deleteWorkbooks(ctx, this.workbooks).catch(() => undefined);
    } finally {
      await ctx.dispose();
    }
  }
}

/**
 * A cell locator in either grid area (the first column is pinned left). AG Grid marks rows with `row-index` and
 * cells with `col-id`, which is the column id; the header cell with the same visible name gives
 * the id, so this works for any column. Async because the id comes from the rendered header.
 */
export async function cell(page: Page, rowIndex: number, columnName: string): Promise<Locator> {
  // The header text sits inside a wrapper, so match on the header cell's text content.
  const header = page.locator('.ag-header-cell[col-id]', { hasText: columnName }).first();
  await expect(header).toBeVisible();
  const colId = await header.getAttribute('col-id');
  if (!colId) {
    throw new Error(`header ${columnName} has no col-id`);
  }
  return page.locator(`.ag-row[row-index="${rowIndex}"] [col-id="${colId}"]`);
}

/** Types into a grid cell the way a user does: double-click, replace the text, Enter. */
export async function typeIntoCell(page: Page, target: Locator, text: string): Promise<void> {
  await target.dblclick();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type(text);
  await page.keyboard.press('Enter');
}

/**
 * Creates a second workspace for the QA account (POST /workspaces) so a spec can address the
 * saved workspace's resources through another workspace's id. The account is a member of both,
 * so what is tested is that a resource is scoped to its own workspace. Returns null when the
 * server refuses to create one (a plan limit), so the caller can skip with that reason.
 * `bin` removes the workspace afterwards.
 */
export async function createSecondWorkspace(
  request: APIRequestContext,
  bin: Bin
): Promise<{ workspaceId: string } | { refused: string }> {
  const http = api(request);
  // GET /users/me: data.Workspace lists the account's workspaces, each with its `orgId`.
  const me = await body<{ Workspace?: Array<{ id: string; orgId: string }> }>(await http.get('/users/me'));
  const orgId = me.Workspace?.find((w) => w.id === http.workspaceId)?.orgId;
  if (!orgId) {
    throw new Error(`GET /users/me lists no workspace matching ${http.workspaceId} with an orgId`);
  }
  const res = await http.post('/workspaces', { organisationId: orgId, name: uniqueName('second-ws') });
  if (res.status() === 402 || res.status() === 403) {
    return { refused: `POST /workspaces answered HTTP ${res.status()}: a second workspace is not available` };
  }
  const created = await body<{ id: string }>(res);
  bin.also((h) => h.del(`/workspaces/${created.id}`));
  return { workspaceId: created.id };
}

/** The response of a call that addressed another workspace's resource: 403 or 404, and none of its data. */
export async function expectRefused(res: APIResponse, secret: string): Promise<void> {
  expect([403, 404], `${res.url()} answered HTTP ${res.status()}`).toContain(res.status());
  expect(await res.text()).not.toContain(secret);
}

/**
 * The error banner of the auth forms (`Banner` in AuthFrame.tsx: `role="alert"` around a
 * `<strong>` title). A bare `getByRole('alert')` also matches the empty route announcer that
 * Next.js adds to every page, so the banner is told apart by its title element.
 */
export function errorBanner(page: Page): Locator {
  return page.getByRole('alert').filter({ has: page.locator('strong') });
}

const SIGN_IN_ATTEMPTS = 5;
/** Backoff before retrying a rate-limited sign-in: the limiter refills one token per 12 s. */
const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * Submits the sign-in form once and reports what the server said: `in` (left /sign-in),
 * `rejected` (401 banner, "do not match") or `limited` (429 banner, "Too many tries").
 * Any other banner is an unexpected failure and throws with its text.
 */
async function submitSignIn(page: Page, email: string, password: string): Promise<'in' | 'rejected' | 'limited'> {
  // Keep any ?redirect_url=... the app already placed on the sign-in URL.
  if (!new URL(page.url()).pathname.startsWith('/sign-in')) {
    await page.goto('/sign-in');
  }
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  const banner = errorBanner(page);
  return Promise.race([
    page.waitForURL((url) => !url.pathname.startsWith('/sign-in'), { timeout: 20_000 }).then(() => 'in' as const),
    banner.waitFor({ timeout: 20_000 }).then(async () => {
      const text = (await banner.textContent()) ?? '';
      if (/Too many tries/.test(text)) {
        return 'limited' as const;
      }
      if (/do not match/.test(text)) {
        return 'rejected' as const;
      }
      throw new Error(`sign-in failed with an unexpected banner: ${text.trim()}`);
    }),
  ]);
}

/**
 * Signs in through the real form. The login route allows a burst of 5, then one per 12 s, per
 * IP, so a 429 ("Too many tries") is waited out with a growing, bounded backoff. Throws when
 * the credentials are rejected or the limit does not clear, instead of failing later.
 */
export async function signInThroughForm(page: Page, email: string, password: string): Promise<void> {
  for (let attempt = 1; attempt <= SIGN_IN_ATTEMPTS; attempt++) {
    const outcome = await submitSignIn(page, email, password);
    if (outcome === 'in') {
      return;
    }
    if (outcome === 'rejected') {
      throw new Error(`sign-in for ${email} was rejected: wrong credentials`);
    }
    await sleep(Math.min(13_000 * attempt, 40_000));
  }
  throw new Error(`sign-in for ${email} stayed rate limited after ${SIGN_IN_ATTEMPTS} attempts`);
}

/**
 * Submits a wrong password and returns once the server rejected the credentials (401). A 429
 * is not a rejection: it is waited out and the attempt repeated, so the caller can assert the
 * "do not match" banner without the limiter making it flaky. Throws if the sign-in succeeded.
 */
export async function submitWrongPassword(page: Page, email: string, password: string): Promise<void> {
  for (let attempt = 1; attempt <= SIGN_IN_ATTEMPTS; attempt++) {
    const outcome = await submitSignIn(page, email, password);
    if (outcome === 'rejected') {
      return;
    }
    if (outcome === 'in') {
      throw new Error(`sign-in for ${email} succeeded with a password that should be wrong`);
    }
    await sleep(Math.min(13_000 * attempt, 40_000));
  }
  throw new Error(`sign-in for ${email} stayed rate limited after ${SIGN_IN_ATTEMPTS} attempts`);
}

/**
 * A second browser session for the QA account: a fresh context that keeps only the saved
 * active-workspace entry (localStorage), then signs in through the form so it holds its own
 * token, separate from the saved session the `page` fixture uses. Goes through the 429-aware
 * sign-in. The caller closes the context.
 */
export async function secondSession(browser: Browser): Promise<{ context: BrowserContext; page: Page }> {
  const saved = JSON.parse(fs.readFileSync(AUTH_FILE, 'utf8')) as StorageState;
  const context = await browser.newContext({
    storageState: { cookies: [], origins: saved.origins as never },
  });
  const page = await context.newPage();
  await signInThroughForm(page, qaEmail, qaPassword);
  return { context, page };
}

/**
 * Walks first-run screens (about-you, create-workspace) for an account with no workspace yet
 * until the workbooks list shows. Mirrors the loop in local.setup.ts, which is not exported
 * because importing a setup file would register its tests.
 */
export async function finishOnboarding(page: Page, workspaceName: string): Promise<void> {
  const onWorkbooks = () => /\/workbooks\/?$/.test(new URL(page.url()).pathname);
  for (let step = 0; step < 12 && !onWorkbooks(); step++) {
    const { pathname } = new URL(page.url());
    const before = page.url();
    if (pathname.startsWith('/about-you')) {
      await page.getByRole('button', { name: 'Skip' }).click();
    } else if (pathname.startsWith('/create-workspace')) {
      await page.locator('#workspace-name').fill(workspaceName);
      const submit = page.getByRole('button', { name: /^(Create workspace|Continue)$/ });
      await expect(submit).toBeEnabled({ timeout: 15_000 });
      await submit.click();
      const skipKey = page.getByRole('link', { name: 'Continue without a key', exact: true });
      const start = page.getByRole('link', { name: 'Go to your workbooks' });
      await expect(skipKey.or(start)).toBeVisible({ timeout: 30_000 });
      if (await skipKey.isVisible()) await skipKey.click();
    } else if (pathname.startsWith('/onboarding') || pathname.startsWith('/landing')) {
      const link = page.getByRole('link', { name: 'Go to your workbooks' });
      if (await link.isVisible().catch(() => false)) {
        await link.click();
      } else {
        await page.goto('/workbooks');
      }
    } else {
      await page.goto('/workbooks');
    }
    // Wait for the navigation this pass caused (or give up after 5 s and look again).
    await page.waitForURL((url) => url.href !== before, { timeout: 5_000 }).catch(() => undefined);
    await page.waitForLoadState('domcontentloaded');
  }
  await expect(page).toHaveURL(/\/workbooks\/?$/, { timeout: 30_000 });
}
