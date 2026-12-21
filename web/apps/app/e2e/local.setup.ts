import fs from 'node:fs';
import path from 'node:path';
import { expect, test as setup } from '@playwright/test';

// Auth setup for the self-host edition (E2E_AUTH=local). It signs up through the API
// (a rerun on a warm stack finds the user already there and signs in instead), signs in
// through the real form, completes first-run onboarding so later specs start at
// /workbooks in a workspace named QA, and saves the session.

const apiUrl = (process.env.E2E_API_URL || 'http://localhost:8080/api/v1').replace(/\/$/, '');
const email = process.env.E2E_EMAIL || 'qa@example.com';
const password = process.env.E2E_PASSWORD || 'correct horse battery';
const workspaceName = 'QA';
const authFile = path.join(__dirname, '.auth', 'oss.json');

setup.describe.configure({ mode: 'serial' });

setup('create the account if it is missing', async ({ request }) => {
  const res = await request.post(`${apiUrl}/auth/signup`, {
    data: { email, password, name: 'QA Tester' },
  });
  const status = res.status();
  if (res.ok()) {
    return;
  }
  // 409: the email is taken (a rerun). 403: sign-ups are closed once a first user exists,
  // which also hides whether the email is taken. Either way the sign-in step below is the
  // real check: it fails loudly if the account is not usable.
  // 429: the per-IP auth limiter (5 attempts, one more every 12 s) is drained by the previous run.
  if (status === 409 || status === 403 || status === 429) {
    return;
  }
  throw new Error(`signup returned HTTP ${status}: ${(await res.text()).slice(0, 300)}`);
});

setup('sign in, finish onboarding, save the session', async ({ page, context }) => {
  await page.goto('/sign-in');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  // A back-to-back suite run can find the per-IP login limiter drained (HTTP 429): wait for it
  // to refill (one attempt per 12 s) and submit again.
  for (let attempt = 0; attempt < 6; attempt++) {
    const login = page.waitForResponse((res) => res.url().endsWith('/auth/login') && res.request().method() === 'POST');
    await page.getByRole('button', { name: 'Sign in' }).click();
    if ((await login).status() !== 429) {
      break;
    }
    await page.waitForTimeout(13_000);
  }
  await expect(page).not.toHaveURL(/\/sign-in/, { timeout: 30_000 });

  await reachWorkbooks(page);
  // On a fresh stack the app stores the active workspace a moment after /workbooks renders;
  // the specs read it from the saved session (helpers.savedSession), so wait for it.
  await page.waitForFunction(() => window.localStorage.getItem('texau_active_workspace'), undefined, {
    timeout: 15_000,
  });

  fs.mkdirSync(path.dirname(authFile), { recursive: true });
  await context.storageState({ path: authFile });
});

// Walks first-run screens until the workbooks list shows. Each pass looks at the URL and
// does the one thing that screen needs; a warm stack skips most of them.
async function reachWorkbooks(page: import('@playwright/test').Page) {
  const onWorkbooks = () => /\/workbooks\/?$/.test(new URL(page.url()).pathname);

  for (let step = 0; step < 12 && !onWorkbooks(); step++) {
    const { pathname } = new URL(page.url());
    const before = page.url();

    if (pathname.startsWith('/about-you')) {
      await page.getByRole('button', { name: 'Skip' }).click();
    } else if (pathname.startsWith('/create-workspace')) {
      const name = page.locator('#workspace-name');
      await name.fill(workspaceName);
      const submit = page.getByRole('button', { name: /^(Create workspace|Continue)$/ });
      await expect(submit).toBeEnabled({ timeout: 15_000 });
      await submit.click();
      const skipKey = page.getByRole('link', { name: 'Continue without a key', exact: true });
      const start = page.getByRole('link', { name: 'Go to your workbooks' });
      await expect(skipKey.or(start)).toBeVisible({ timeout: 30_000 });
      if (await skipKey.isVisible()) await skipKey.click();
    } else if (pathname.startsWith('/select-workspace')) {
      const existing = page.getByText(workspaceName, { exact: true }).first();
      if (await existing.isVisible().catch(() => false)) {
        await existing.click();
      } else {
        await page.goto('/workbooks');
      }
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

    // Let the navigation this pass caused settle before reading the URL again.
    await page.waitForURL((url) => url.href !== before, { timeout: 5_000 }).catch(() => undefined);
    await page.waitForLoadState('domcontentloaded');
  }

  await expect(page).toHaveURL(/\/workbooks\/?$/, { timeout: 30_000 });
}
