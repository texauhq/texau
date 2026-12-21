import { clerkSetup, setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';

const SETTINGS_TABS = [
  '/settings/profile',
  '/settings/members',
  '/settings/billing',
  '/settings/integrations',
  '/settings/webhooks',
  '/settings/schedules',
  '/settings/prompts',
] as const;

const MONTHS = 'Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec';

function volatileMasks(page: Page): Locator[] {
  return [
    page.getByText(new RegExp(`(?:${MONTHS})\\s+\\d{1,2},\\s+\\d{1,2}:\\d{2}\\s*[AP]M`)),
    page.getByText(/\b\d+\s+(?:second|minute|hour|day|week)s?\s+ago\b/),
    page.getByText(/\bJust now\b/),
    page.getByText(/~\s*\d[\d,]*\s*\/\s*row/),
    page.getByText(/\d[\d,]*\s+credits?\b/i),
    page.getByText(/\d[\d,]*\s+used\s*\/\s*\d[\d,]*\s+total/),
    page.getByText(/\d[\d,]*\s+actions?\b/i),
    page.getByTestId('credits-volatile'),
    page.locator('p.font-semibold.text-2xl'),
    page.getByRole('button', { name: 'View credit details' }),
  ];
}

async function shot(page: Page, name: string): Promise<void> {
  await page.evaluate(() => document.fonts.ready);
  await expect(page).toHaveScreenshot(`${name}.png`, {
    mask: volatileMasks(page),
    animations: 'disabled',
    caret: 'hide',
    fullPage: true,
  });
}

async function signedOutPage(browser: Browser, baseURL: string | undefined): Promise<Page> {
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  await context.addCookies([
    {
      name: 'tx-v3-force',
      value: '0',
      url: baseURL ?? 'http://localhost:3001',
    },
  ]);
  return context.newPage();
}

test.describe.configure({ mode: 'serial' });

test.beforeAll(async () => {
  await clerkSetup();
});

test.beforeEach(async ({ page }, testInfo) => {
  if (testInfo.title.includes('signed out')) return;
  await setupClerkTestingToken({ page });
});

test('workbooks', async ({ page }) => {
  await page.goto('/workbooks');
  await expect(page.getByText('E2E Smoke')).toBeVisible();
  await shot(page, 'workbooks');
});

test('open E2E Smoke workbook', async ({ page }) => {
  await page.goto('/workbooks');
  await page.getByText('E2E Smoke').click();
  await expect(page.locator('.ag-root')).toBeVisible();
  await shot(page, 'workbook');
});

for (const route of SETTINGS_TABS) {
  const name = route.slice(1).replace(/\//g, '-');
  test(route, async ({ page }) => {
    await page.goto(route);
    await expect(page.getByRole('navigation').getByRole('link', { name: 'Profile' })).toBeVisible();
    await shot(page, name);
  });
}

test('/select-workspace', async ({ page }) => {
  await page.goto('/select-workspace');
  await page.waitForURL(/\/(select-workspace|workbooks)/);
  const path = new URL(page.url()).pathname;
  if (path === '/workbooks' || path.startsWith('/workbooks/')) return;
  await shot(page, 'select-workspace');
});

test('sign-in signed out', async ({ browser, baseURL }) => {
  const page = await signedOutPage(browser, baseURL);
  try {
    await setupClerkTestingToken({ page });
    await page.goto('/sign-in');
    await expect(page).toHaveURL(/\/sign-in/);
    await shot(page, 'sign-in');
  } finally {
    await page.context().close();
  }
});

test('sign-up signed out', async ({ browser, baseURL }) => {
  const page = await signedOutPage(browser, baseURL);
  try {
    await setupClerkTestingToken({ page });
    await page.goto('/sign-up');
    await expect(page).toHaveURL(/\/sign-up/);
    await shot(page, 'sign-up');
  } finally {
    await page.context().close();
  }
});

test('add column dialog', async ({ page }) => {
  await page.goto('/workbooks');
  await page.getByText('E2E Smoke').click();
  const addColumn = page.locator('.ag-header-cell[col-id="actions"] button');
  await expect(addColumn).toBeVisible();
  await addColumn.scrollIntoViewIfNeeded();
  await addColumn.click();
  await expect(page.getByRole('menu')).toBeVisible();
  await shot(page, 'add-column');
});
