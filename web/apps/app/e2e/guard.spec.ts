import { clerkSetup, setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test, type Browser, type Page } from '@playwright/test';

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

test.beforeAll(async () => {
  await clerkSetup();
});

test('signed-out select-workspace goes to sign-in', async ({ browser, baseURL }) => {
  const page = await signedOutPage(browser, baseURL);
  try {
    await setupClerkTestingToken({ page });
    await page.goto('/select-workspace');
    await expect(page).toHaveURL(/\/sign-in\?redirect_url=%2Fselect-workspace$/);
  } finally {
    await page.context().close();
  }
});

test('signed-out invite accept goes to sign-in', async ({ browser, baseURL }) => {
  const page = await signedOutPage(browser, baseURL);
  try {
    await setupClerkTestingToken({ page });
    await page.goto('/invite/accept');
    await expect(page).toHaveURL(/\/sign-in\?redirect_url=%2Finvite%2Faccept$/);
  } finally {
    await page.context().close();
  }
});
