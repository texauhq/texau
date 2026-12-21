import { expect, test, type APIRequestContext } from '@playwright/test';
import { connectRichApi, removeRichApi, richApiRow } from './enrichment-helpers';
import { WORKSPACE_STORAGE_KEY } from '@/types/workspace';
import type { Action } from '@/services/types';
import { Bin, api, apiUrl, body, createSecondWorkspace, createTable, createWorkbook, openTable, uniqueName } from './helpers';

// Run serially: all tests in this file share the workspace's RichAPI key state.
test.describe.configure({ mode: 'serial' });

const bin = new Bin();
let workbookId = '';
let tableId = '';

test.beforeAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  try {
    ({ workbookId } = await createWorkbook(ctx, uniqueName('integrations')));
    bin.workbook(workbookId);
    ({ tableId } = await createTable(ctx, workbookId, 'Leads', { blank: true }));
  } finally {
    await ctx.dispose();
  }
});

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

async function richApiConnectionId(request: APIRequestContext): Promise<string | null> {
  const http = api(request);
  const connections = await body<Array<{ id: string; packageKey: string }>>(
    await http.get(`/workspaces/${http.workspaceId}/integrations/connections`)
  );
  return (connections ?? []).find((conn) => conn.packageKey === 'richapi')?.id ?? null;
}

async function expectRichApiSelected(dialog: import('@playwright/test').Locator): Promise<void> {
  // With >1 unconnected provider, ApiKeyDialog renders a <select id="kp-p"> with RichAPI picked;
  // with 1 unconnected provider, it renders <p id="kp-p">RichAPI</p>.
  const picker = dialog.locator('#kp-p');
  await expect(picker).toBeVisible();
  if ((await picker.evaluate((el) => el.tagName)) === 'SELECT') {
    await expect(picker.locator('option:checked')).toHaveText('RichAPI');
  } else {
    await expect(picker).toHaveText('RichAPI');
  }
  await expect(dialog.getByRole('link', { name: 'Get a RichAPI key' })).toHaveAttribute('href', 'https://richapi.ai/?utm_source=texau-v3');
}

test('UI-int-01 Connect RichAPI banner opens the key dialog with RichAPI selected and refuses an empty key', async ({
  page,
}) => {
  test.skip((await richApiConnectionId(page.request)) !== null, 'RichAPI is already connected in this workspace');
  await openTable(page, workbookId, tableId);

  const banner = page.getByRole('status').filter({ hasText: 'Connect RichAPI to enrich rows.' });
  await expect(banner).toBeVisible({ timeout: 20_000 });

  await banner.getByRole('button', { name: 'Connect RichAPI' }).click();
  await expect(page).toHaveURL(new RegExp(`/workbooks/${workbookId}/${tableId}`));

  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible({ timeout: 20_000 });
  await expect(dialog.getByRole('heading', { name: 'Connect RichAPI' })).toBeVisible();
  await expect(dialog.getByRole('link', { name: 'Get a RichAPI key' })).toHaveAttribute(
    'href',
    'https://richapi.ai/?utm_source=texau-v3'
  );

  const saveBtn = dialog.getByRole('button', { name: 'Save and test' });
  await expect(saveBtn).toBeEnabled();
  await saveBtn.click();

  await expect(dialog.getByText('Paste a key first. Nothing was saved.')).toBeVisible();
});

test('UI-int-02 saving a fake RichAPI key is tested against the provider and refused', async ({ page }) => {
  test.skip((await richApiConnectionId(page.request)) !== null, 'RichAPI is already connected in this workspace');
  await page.goto('/settings/integrations?add=1');

  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible({ timeout: 20_000 });
  await expectRichApiSelected(dialog);

  const draft = 'rk_fake_invalid_key_for_e2e';
  const field = dialog.getByLabel('API key');
  await field.fill(draft);
  await dialog.getByRole('button', { name: 'Save and test' }).click();

  // Backend probes RichAPI before saving (services/backend/services/integration_service.go:978);
  // a fake key is rejected and never persisted.
  await expect(dialog.getByText(/RichAPI did not accept this key\.|The server could not save the key/)).toBeVisible({
    timeout: 30_000,
  });
  await expect(dialog.getByText('Nothing was saved.')).toBeVisible();

  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await dialog.getByRole('button', { name: 'Keep editing' }).click();
  await expect(field).toHaveValue(draft);
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await dialog.getByRole('button', { name: 'Discard key' }).click();
  await expect(dialog).toHaveCount(0);
  await expect(richApiRow(page)).toHaveCount(0);
});

test('UI-int-03 saving a real RichAPI key lists it on Integrations and deleting it removes it', async ({ page }) => {
  const realKey = process.env.E2E_RICHAPI_KEY;
  test.skip(!realKey, 'needs E2E_RICHAPI_KEY');
  test.skip((await richApiConnectionId(page.request)) !== null, 'RichAPI is already connected in this workspace');

  bin.also(async (http) => {
    const connections = await body<Array<{ id: string; packageKey: string }>>(
      await http.get(`/workspaces/${http.workspaceId}/integrations/connections`)
    );
    for (const conn of connections ?? []) {
      if (conn.packageKey === 'richapi') {
        await http.del(`/workspaces/${http.workspaceId}/integrations/connections/${conn.id}`).catch(() => undefined);
      }
    }
  });

  await openTable(page, workbookId, tableId);
  const banner = page.getByRole('status').filter({ hasText: 'Connect RichAPI to enrich rows.' });
  await expect(banner).toBeVisible({ timeout: 20_000 });
  await banner.getByRole('button', { name: 'Connect RichAPI' }).click();

  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible({ timeout: 20_000 });
  await dialog.getByLabel('API key').fill(realKey as string);
  await dialog.getByRole('button', { name: 'Save and test' }).click();
  await expect(dialog).toHaveCount(0, { timeout: 30_000 });
  await expect(banner).toHaveCount(0, { timeout: 20_000 });

  await page.goto('/settings/integrations');
  const row = richApiRow(page);
  await expect(row).toBeVisible({ timeout: 20_000 });

  await row.getByRole('button', { name: 'Manage' }).click();
  await page.getByRole('menuitem', { name: 'Remove', exact: true }).click();
  const removeDialog = page.getByRole('dialog', { name: 'Remove the RichAPI key?' });
  await expect(removeDialog).toBeVisible();
  const confirmRemove = removeDialog.getByRole('button', { name: 'Remove key' });
  await expect(confirmRemove).toBeEnabled({ timeout: 15_000 });
  await confirmRemove.click();

  await expect(removeDialog).toHaveCount(0, { timeout: 20_000 });
  await expect(richApiRow(page)).toHaveCount(0);
});

test('[QA20] concurrent connections keep one verified Lemlist key per workspace', async ({ request }) => {
  test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  const first = await createSecondWorkspace(request, bin);
  const second = await createSecondWorkspace(request, bin);
  if ('refused' in first) throw new Error(first.refused);
  if ('refused' in second) throw new Error(second.refused);

  const firstApi = api(request, first.workspaceId);
  const firstPath = `/workspaces/${first.workspaceId}/integrations`;
  const providers = await body<Array<{ id: string; packageKey: string }>>(await firstApi.get(`${firstPath}/providers`));
  const provider = providers.find(({ packageKey }) => packageKey === 'lemlist-package');
  expect(provider).toBeTruthy();
  const data = { packageId: provider!.id, credentials: { api_key: 'mock-lemlist-key' } };
  const responses = await Promise.all(Array.from({ length: 5 }, () => firstApi.post(`${firstPath}/connect/api-key`, data)));
  expect(responses.map(res => res.status()).sort()).toEqual([201, 409, 409, 409, 409]);

  type Connection = { id: string; lastVerifiedAt: string };
  const connections = async () => body<Connection[]>(
    await firstApi.get(`${firstPath}/connections?packageId=${provider!.id}`)
  );
  const initial = await connections();
  expect(initial).toHaveLength(1);
  const [connection] = initial;
  for (let count = 0; count < 2; count++) {
    const result = await body<{ ok: boolean }>(await firstApi.post('/integrations/test', {
      workspaceId: first.workspaceId, connectionId: connection.id,
    }));
    expect(result.ok).toBe(true);
  }
  const tested = await connections();
  expect(tested).toHaveLength(1);
  expect(tested[0].id).toBe(connection.id);
  expect(Date.parse(tested[0].lastVerifiedAt)).toBeGreaterThan(Date.parse(connection.lastVerifiedAt));

  const secondApi = api(request, second.workspaceId);
  const secondPath = `/workspaces/${second.workspaceId}/integrations`;
  const independent = await body<Connection>(await secondApi.post(`${secondPath}/connect/api-key`, data));
  expect(independent.id).not.toBe(connection.id);
  expect(await connections()).toHaveLength(1);
});

test('[QA23] Smartlead and HeyReach campaign choices preserve provider IDs', async ({ request }) => {
  test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  const http = api(request);
  const connections = await body<Array<{ id: string; packageKey: string }>>(
    await http.get(`/workspaces/${http.workspaceId}/integrations/connections`)
  );
  for (const fixture of [
    { provider: 'SmartleadPackage', actionId: '019c2811-81b6-7834-a1e5-66cdd5bb4f97', label: 'Q4 Outbound Enterprise' },
    { provider: 'hey-reach-package', actionId: '019c27bd-9516-7c2e-ae4c-cc52a36f9421', label: 'LinkedIn Founders Q4' },
  ]) {
    const match = connections.find(({ packageKey }) => packageKey === fixture.provider);
    expect(match, fixture.provider).toBeTruthy();
    const result = await body<{ choices: Array<{ value: string; label: string }> }>(
      await http.get(`/actions/${fixture.actionId}/input-parameters/campaign_id/choices?accountId=${encodeURIComponent(match!.id)}`)
    );
    expect(result.choices).toContainEqual({ value: '1001', label: fixture.label });
  }
});

test('[QA28] offers the Slack member IDs action and retains the saved RichAPI action', async ({ page }) => {
  const http = api(page.request);
  const matches = await body<{ all: Action[] }>(await http.get('/actions?search=Slack%20Channel%20Members'));
  const nativeId = '019e0019-0003-7000-8000-000000000005';
  expect(matches.all.filter((action) => action.id === nativeId)).toHaveLength(1);
  const native = await body<Action>(await http.get(`/actions/${nativeId}`));
  expect(native.packageId).toBe('019e0019-0000-7000-8000-000000000003');
  expect(native.outputParameterSchema.map((output) => output.name)).toEqual(['member_id']);

  const legacy = await body<Action>(await http.get('/actions/019d423f-e783-7e2e-973e-b20bd1aa6600'));
  expect(legacy.actionKey).toBe('texau-slack-channel-members');
  expect(legacy.outputParameterSchema.map((output) => output.name)).toContain('real_name');

  await openTable(page, workbookId, tableId);
  await page.locator('.ag-header-cell[col-id="actions"]').getByRole('button', { name: 'Add column' }).click();
  await page.getByRole('menuitem', { name: 'Add enrichment' }).click();
  const picker = page.locator('[data-panel="open"]');
  await picker.getByLabel('Search actions').fill('Slack Channel Members');
  await expect(picker.getByRole('button', { name: /^Get Slack Channel Members \(IDs\)/ })).toHaveCount(1);
  await expect(picker.getByRole('button', { name: 'Get Slack Channel Members', exact: true })).toHaveCount(0);
});

test('[QA25] declining HubSpot leaves the connection panel ready to retry', async ({ context, page, request }) => {
  test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  const workspace = await createSecondWorkspace(request, bin);
  if ('refused' in workspace) throw new Error(workspace.refused);
  await page.addInitScript(({ key, id }) => localStorage.setItem(key, id), {
    key: WORKSPACE_STORAGE_KEY, id: workspace.workspaceId,
  });

  await context.route('https://app.hubspot.com/**', async (route) => {
    const authorize = new URL(route.request().url());
    const callback = new URL(authorize.searchParams.get('redirect_uri') ?? '');
    expect(callback.href).toBe(`${apiUrl}/integrations/callback/HubspotPackage`);
    const state = authorize.searchParams.get('state');
    expect(Boolean(state)).toBe(true);
    callback.searchParams.set('error', 'access_denied');
    callback.searchParams.set('state', state!);
    await route.fulfill({ status: 302, headers: { location: callback.href } });
  });

  await page.goto('/settings/integrations?qa-referrer=synthetic');
  const [sameOrigin] = await Promise.all([
    page.waitForRequest(request => request.url().endsWith('/favicon.ico?qa-referrer-test=1')),
    page.evaluate(async () => { await fetch('/favicon.ico?qa-referrer-test=1'); }),
  ]);
  expect(await sameOrigin.headerValue('referer')).toBe(`${new URL(page.url()).origin}/`);
  const hubspot = page.getByRole('row').filter({ has: page.getByText('HubSpot', { exact: true }) });
  await hubspot.getByRole('button', { name: 'Connect', exact: true }).click();
  const panel = page.getByRole('dialog', { name: 'Connect HubSpot' });
  const connect = panel.getByRole('button', { name: 'Connect HubSpot', exact: true });
  const start = context.waitForEvent('response', { predicate: response => response.url().endsWith('/integrations/oauth/start') });
  const [popup] = await Promise.all([page.waitForEvent('popup'), connect.click()]);
  const started = await start;
  expect(await started.request().headerValue('origin')).toBe(new URL(page.url()).origin);
  expect(await started.request().headerValue('referer')).toBe(`${new URL(page.url()).origin}/`);
  expect(started.status()).toBe(200);
  await popup.waitForURL('**/oauth-status?error=access_denied');
  await expect(panel.getByText('Authorization was declined. You can try connecting again.')).toBeVisible();
  await expect(connect).toBeEnabled();
  await panel.getByRole('button', { name: 'Cancel', exact: true }).click();
  await expect(panel).toBeHidden();
  const http = api(request, workspace.workspaceId);
  const connections = await body<Array<{ packageKey: string }>>(
    await http.get(`/workspaces/${workspace.workspaceId}/integrations/connections`)
  );
  expect(connections.some(({ packageKey }) => packageKey === 'HubspotPackage')).toBe(false);
});

test('[QA108] each connected provider has one row and only API keys offer Replace', async ({ page }) => {
  const keys = ['Pipedrive', 'HubSpot'].map((providerName, index) => ({
    id: 'key-' + index, providerName, packageKey: providerName.toLowerCase(),
    packageId: 'package-' + index, keyName: providerName + ' account',
    authType: index ? 'oauth2' : 'api_key', isActive: true,
  }));
  await page.route('**/integrations/connections', route => route.fulfill({ json: { data: keys } }));
  await page.route('**/integrations/providers', route => route.fulfill({ json: { data: keys.map(key => ({
    id: key.packageId, packageKey: key.packageKey, displayName: key.providerName,
    description: '', categories: ['crm'], isConnected: true, isActive: true,
    connectionId: key.id, authConfig: { type: key.authType },
  })) } }));
  await page.goto('/settings/integrations');
  const pipedrive = page.getByRole('row').filter({ hasText: 'Pipedrive' });
  await expect(pipedrive).toBeVisible();
  await expect(page.getByText('Pipedrive account')).toBeVisible();
  await expect(page.getByText('Pipedrive', { exact: true })).toHaveCount(1, { timeout: 3000 });
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(pipedrive.getByRole('button', { name: 'Manage' })).toBeInViewport({ ratio: 1, timeout: 3000 });
  await pipedrive.getByRole('button', { name: 'Manage' }).click();
  await page.getByRole('menuitem', { name: 'Replace' }).click({ timeout: 5000 });
  await expect(page.getByLabel('Replace key', { exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('row').filter({ hasText: 'HubSpot' }).getByRole('button', { name: 'Manage' }).click();
  await expect(page.getByRole('menuitem', { name: 'Disconnect' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Replace' })).toHaveCount(0);
  await expect(page.getByText('HubSpot', { exact: true })).toHaveCount(1);
});

test('[QA108] replacing a saved RichAPI key keeps one connection and its usage controls', async ({ page }) => {
  test.skip(!process.env.QA_COMPOSE_PROJECT || new URL(apiUrl).hostname !== 'localhost', 'requires the recorded local mock stack');
  test.skip((await richApiConnectionId(page.request)) !== null, 'requires an empty workspace');
  try {
    await connectRichApi(page, 'mock-richapi-key');
    const before = await richApiConnectionId(page.request);
    expect(before).toBeTruthy();
    await connectRichApi(page, 'mock-richapi-key');
    await expect(richApiRow(page)).toHaveCount(1);
    expect(await richApiConnectionId(page.request)).toBe(before);
    await richApiRow(page).getByRole('button', { name: 'Manage' }).click();
    await page.getByRole('menuitem', { name: 'Test connection' }).click();
    await expect(richApiRow(page).getByRole('status')).toContainText('Key works.');
  } finally {
    await removeRichApi(page);
  }
  expect(await richApiConnectionId(page.request)).toBeNull();
});
