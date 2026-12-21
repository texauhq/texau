import { clerk, clerkSetup, setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test, type Browser, type Page } from '@playwright/test';

const RETURN_PATH = '/workbooks/e2e?view=2';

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

test('workbook return path survives sign-in', async ({ browser, baseURL }) => {
  const email = process.env.E2E_EMAIL;
  const password = process.env.E2E_PASSWORD;
  if (!email || !password) {
    throw new Error('E2E_EMAIL and E2E_PASSWORD are required.');
  }

  const page = await signedOutPage(browser, baseURL);
  try {
    await setupClerkTestingToken({ page });
    await page.goto(RETURN_PATH);
    await page.waitForURL(/\/sign-in/);
    const signInUrl = page.url();
    await clerk.signIn({
      page,
      signInParams: {
        strategy: 'password',
        identifier: email,
        password,
      },
    });
    await page.goto(signInUrl);
    await expect(page).toHaveURL(/\/workbooks\/e2e\?view=2$/);
  } finally {
    await page.context().close();
  }
});
