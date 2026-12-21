import { setupClerkTestingToken } from '@clerk/testing/playwright';
import { expect, test } from '@playwright/test';

test.use({ viewport: { width: 390, height: 844 } });

// Flag-off matches every spec. Skip there so only flag-on checks the rail.
test.beforeEach(({ }, testInfo) => {
  test.skip(testInfo.project.name !== 'flag-on', 'flag-on project only');
});

for (const path of ['/workbooks', '/settings'] as const) {
  test(`${path} fits a 390px viewport`, async ({ page }) => {
    await setupClerkTestingToken({ page });
    await page.goto(path);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
      390
    );
  });
}
