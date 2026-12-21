import fs from 'node:fs/promises';
import { clerkSetup, setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test, type Page } from '@playwright/test';

const TOOLS_BASE_URL = process.env.E2E_TOOLS_URL || 'http://localhost:3002';

test.describe.configure({ mode: 'serial' });

test.beforeAll(async () => {
  await clerkSetup();
});

test.beforeEach(async ({ page }) => {
  await setupClerkTestingToken({ page });
});

async function mockToolsApi(page: Page): Promise<void> {
  await page.route('**/api/v1/tools/test-package', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        statusCode: 200,
        latencyMs: 42,
        request: {
          method: 'GET',
          url: 'https://api.example.com/v1/me',
          headers: { Authorization: 'Bearer ***' },
        },
        response: {
          headers: { 'content-type': 'application/json' },
          isJson: true,
          body: { account: 'acme-qa', plan: 'pro' },
        },
      }),
    });
  });

  await page.route('**/api/v1/tools/parse-curl', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        method: 'POST',
        url: 'https://api.example.com/v1/enrich',
        headers: {
          Authorization: 'Bearer {{api_key}}',
          'Content-Type': 'application/json',
        },
        query: {},
        body: { domain: '{{domain}}' },
        secretWarnings: [],
      }),
    });
  });

  await page.route('**/api/v1/tools/test-action', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        statusCode: 200,
        latencyMs: 55,
        request: {
          method: 'POST',
          url: 'https://api.example.com/v1/enrich',
          headers: { Authorization: 'Bearer ***' },
        },
        response: {
          headers: { 'content-type': 'application/json' },
          isJson: true,
          body: {
            data: {
              email: 'ada@acme.example',
              confidence: 98,
            },
          },
        },
      }),
    });
  });

  await page.route('**/api/v1/tools/validate', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        valid: true,
        errors: [],
        warnings: [],
        outboundHosts: ['api.example.com'],
      }),
    });
  });
}

async function mockAdminBuilderApi(page: Page): Promise<void> {
  await page.route('**/api/v1/config', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        capabilities: { actionBuilderAI: false },
      }),
    });
  });

  await page.route('**/api/v1/admin/packages*', async (route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ data: [] }),
    });
  });

  await page.route('**/api/v1/admin/actions*', async (route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ data: [] }),
    });
  });

  await page.route('**/api/v1/waterfall-templates*', async (route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ data: [] }),
    });
  });

  await page.route('**/api/v1/admin/bundles/import*', async (route) => {
    if (route.request().method() !== 'POST') {
      await route.fallback();
      return;
    }

    const reqUrl = new URL(route.request().url());
    const dryRun = reqUrl.searchParams.get('dryRun') !== 'false';
    const rawBody = route.request().postData() ?? '';

    if (rawBody.includes('sk_live_')) {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          valid: false,
          dryRun,
          outboundHosts: ['api.example.com'],
          errors: [
            {
              path: 'packages[0].testConfig.headers.Authorization',
              code: 'literal_secret_detected',
              message:
                'Literal secret detected in header Authorization; use a {{api_key}} placeholder instead.',
              severity: 'error',
            },
          ],
          warnings: [],
          items: [
            {
              kind: 'package',
              key: 'leaked-secret-pkg',
              action: 'invalid',
              errors: [
                {
                  path: 'packages[0].testConfig.headers.Authorization',
                  code: 'literal_secret_detected',
                  message:
                    'Literal secret detected in header Authorization; use a {{api_key}} placeholder instead.',
                  severity: 'error',
                },
              ],
            },
          ],
        }),
      });
      return;
    }

    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        valid: true,
        dryRun,
        outboundHosts: ['api.example.com'],
        errors: [],
        warnings: [],
        items: [
          { kind: 'package', key: 'acme-enrichment', action: 'create' },
          { kind: 'action', key: 'acme-find-email', action: 'create' },
          { kind: 'waterfall', key: 'acme-email-waterfall', action: 'create' },
        ],
      }),
    });
  });
}

test('happy path: build package, action, 2-step waterfall, export bundle, and import in app', async ({
  page,
}) => {
  await mockToolsApi(page);
  await mockAdminBuilderApi(page);

  // 1. Open Integration Tools site and create package with /me testConfig
  await page.goto(TOOLS_BASE_URL);
  await page.evaluate(() => window.localStorage.clear());
  await page.reload();

  await page.getByRole('button', { name: 'Create First Package' }).click();
  await page.getByLabel('Package Key').fill('acme-enrichment');
  await page.getByLabel('Display Name').fill('Acme Enrichment');
  await page
    .getByLabel('Test Endpoint URL')
    .fill('https://api.example.com/v1/me');
  await page
    .getByLabel('Ephemeral API Key (in-memory only, never persisted)')
    .fill('ephemeral_test_key_do_not_persist');

  await page.getByRole('button', { name: 'Test API Key' }).click();
  await expect(page.getByText('Connection Verified (HTTP 200)')).toBeVisible();

  // Confirm ephemeral key was never written to localStorage
  const storedAfterPkgTest = await page.evaluate(() =>
    window.localStorage.getItem('texau.tools.workingBundle.v1')
  );
  expect(storedAfterPkgTest ?? '').not.toContain(
    'ephemeral_test_key_do_not_persist'
  );

  // 2. Create action from cURL, run live test, click leaf in ResponseTree, validate
  await page.getByRole('button', { name: /Action Studio/ }).click();
  await page.getByRole('button', { name: 'Create First Action' }).click();

  await page
    .getByPlaceholder(/curl -X POST/)
    .fill(
      `curl -X POST https://api.example.com/v1/enrich -H "Authorization: Bearer {{api_key}}" -H "Content-Type: application/json" -d '{"domain":"{{domain}}"}'`
    );
  await page.getByRole('button', { name: 'Parse cURL via Go API' }).click();

  await page.getByLabel('Action Key').fill('acme-find-email');
  await page.getByLabel('Display Name').fill('Acme Find Email');
  await page
    .getByLabel('Ephemeral API Key (in-memory only)')
    .fill('ephemeral_action_key_do_not_persist');

  await page.getByRole('button', { name: 'Run Live Action Test' }).click();
  await expect(page.getByText('HTTP Success (200)')).toBeVisible();

  const responseTree = page.getByTestId('response-tree');
  await expect(responseTree).toBeVisible();
  await responseTree
    .getByRole('button', { name: 'Add output $.data.email' })
    .click();

  await page.getByRole('button', { name: 'Validate via Go API' }).click();
  await expect(page.getByText('Valid', { exact: true })).toBeVisible();

  // 3. Create 2-step waterfall in Waterfall Studio
  await page.getByRole('button', { name: /Waterfall Studio/ }).click();
  await page.getByRole('button', { name: 'Create First Waterfall' }).click();
  await page.getByLabel('Template Key').fill('acme-email-waterfall');
  await page.getByLabel('Template Name').fill('Acme Email Waterfall');

  const addButtons = page.getByRole('button', { name: 'Add', exact: true });
  await expect(addButtons.first()).toBeVisible();
  await addButtons.nth(0).click();
  await addButtons.nth(0).click();
  await expect(page.getByText('3. Ordered Action Sequence (2)')).toBeVisible();

  // 4. Export *.texau-bundle.json from Bundle Export & Push tab
  await page.getByRole('button', { name: /Bundle Export & Push/ }).click();

  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page
      .getByRole('button', { name: /Download acme-enrichment\.texau-bundle\.json/ })
      .click(),
  ]);

  expect(download.suggestedFilename()).toBe('acme-enrichment.texau-bundle.json');
  const downloadPath = await download.path();
  expect(downloadPath).toBeTruthy();
  const exportedText = await fs.readFile(downloadPath as string, 'utf8');
  const exportedBundle = JSON.parse(exportedText) as {
    format: string;
    version: number;
    packages: Array<{ packageKey: string }>;
    actions: Array<{ actionKey: string }>;
    waterfalls: Array<{ templateKey: string; actionSequence: string[] }>;
  };

  expect(exportedBundle.format).toBe('texau.integration-bundle');
  expect(exportedBundle.version).toBe(1);
  expect(exportedBundle.packages[0]?.packageKey).toBe('acme-enrichment');
  expect(exportedBundle.actions[0]?.actionKey).toBe('acme-find-email');
  expect(exportedBundle.waterfalls[0]?.templateKey).toBe('acme-email-waterfall');
  expect(exportedBundle.waterfalls[0]?.actionSequence).toHaveLength(2);
  expect(exportedText).not.toContain('ephemeral_test_key_do_not_persist');
  expect(exportedText).not.toContain('ephemeral_action_key_do_not_persist');

  // 5. Import bundle in web/apps/app (Settings > Integrations > Builder)
  await page.goto('/settings/integrations/builder');
  await expect(
    page.getByRole('heading', { name: /Integration & Action Builder/ })
  ).toBeVisible();

  await page.getByRole('button', { name: 'Import Bundle' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();

  await dialog.getByLabel('Bundle JSON').fill(exportedText);
  await dialog.getByRole('button', { name: 'Validate Dry Run' }).click();

  // Verify dry-run diff + outbound hosts before committing
  await expect(dialog.getByText('Dry-Run Preview')).toBeVisible();
  await expect(dialog.getByText('Ready to commit')).toBeVisible();
  await expect(dialog.getByText('Outbound Hosts')).toBeVisible();
  await expect(dialog.getByText('api.example.com')).toBeVisible();
  await expect(dialog.getByText('acme-enrichment')).toBeVisible();
  await expect(dialog.getByText('acme-find-email')).toBeVisible();
  await expect(dialog.getByText('acme-email-waterfall')).toBeVisible();

  const commitBtn = dialog.getByRole('button', { name: 'Commit Import' });
  await expect(commitBtn).toBeEnabled();
  await commitBtn.click();
  await expect(dialog).toHaveCount(0);

  // 6. Verify "Open a table with this action" CTA
  const openTableCta = page.getByRole('link', {
    name: 'Open a table with this action',
  });
  await expect(openTableCta).toBeVisible();
  await expect(openTableCta).toHaveAttribute(
    'href',
    '/workbooks?actionKey=acme-find-email'
  );
});

test('adversarial import: literal secret in bundle flags invalid and blocks Commit', async ({
  page,
}) => {
  await mockAdminBuilderApi(page);

  await page.goto('/settings/integrations/builder');
  await page.getByRole('button', { name: 'Import Bundle' }).click();

  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();

  const adversarialBundle = {
    format: 'texau.integration-bundle',
    version: 1,
    packages: [
      {
        packageKey: 'leaked-secret-pkg',
        displayName: 'Leaked Secret Package',
        allowedHosts: ['api.example.com'],
        authConfig: { type: 'api_key' },
        testConfig: {
          endpoint: 'https://api.example.com/v1/me',
          method: 'GET',
          headers: {
            Authorization: ['Bearer', ['sk', 'live', '1234567890abcdef1234567890'].join('_')].join(' '),
          },
        },
      },
    ],
    actions: [],
    waterfalls: [],
  };

  await dialog
    .getByLabel('Bundle JSON')
    .fill(JSON.stringify(adversarialBundle, null, 2));
  await dialog.getByRole('button', { name: 'Validate Dry Run' }).click();

  await expect(dialog.getByText('Dry-Run Preview')).toBeVisible();
  await expect(dialog.getByText('Invalid', { exact: true })).toBeVisible();
  await expect(dialog.getByText('invalid', { exact: true })).toBeVisible();
  await expect(
    dialog.getByText(/Literal secret detected in header Authorization/i)
  ).toBeVisible();

  const commitBtn = dialog.getByRole('button', { name: 'Commit Import' });
  await expect(commitBtn).toBeDisabled();
});
