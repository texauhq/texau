import { expect, test } from '@playwright/test';

test('signed-in user lands on workbooks or the workspace picker', async ({ page }) => {
  await page.goto('/');
  await expect(page).toHaveURL(/\/(workbooks|select-workspace|create-workspace|onboarding)/);
});

test('signed-out visitor is sent to sign-in', async ({ browser }) => {
  // An explicit empty state: the project's saved session must not leak into this context.
  const ctx = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  try {
    const page = await ctx.newPage();
    await page.goto('/workbooks');
    await expect(page).toHaveURL(/\/sign-in/);
  } finally {
    await ctx.close();
  }
});
