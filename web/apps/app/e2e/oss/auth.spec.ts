import { expect, test, type Browser, type Page } from '@playwright/test';
import {
  Bin,
  apiUrl,
  createTable,
  createWorkbook,
  errorBanner,
  finishOnboarding,
  qaEmail,
  qaPassword,
  signInThroughForm,
  submitWrongPassword,
  uniqueName,
} from './helpers';

// Auth flows against the local sign-in. Every test that signs in or out uses a fresh browser
// context, never the saved session: signing out revokes the token it used, and a password
// change ends every other session of that account, so either would break the specs that run
// in parallel with the shared QA session. The password change therefore runs on a throwaway
// account created through the sign-up API (skipped when sign-ups are closed).

// The login route allows a burst of 5, then one attempt per 12 s per IP. The file runs
// serially so its own sign-ins never overlap, and the helpers wait out a 429 instead of
// failing on it. Tests that do not test sign-in (forgot-password, the setup of the deep
// link) use no sign-in at all; the rest each need one because the flow is the subject.
test.describe.configure({ mode: 'serial' });

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

async function signedOutPage(browser: Browser): Promise<Page> {
  const ctx = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  return ctx.newPage();
}

async function authCapabilities(page: Page) {
  const res = await page.request.get(`${apiUrl}/config`);
  return (await res.json()) as { allowSignup?: boolean; emailEnabled?: boolean };
}

test('UI-auth-15 sign out ends the session, then sign in works again', async ({ browser }) => {
  test.setTimeout(240_000);
  const page = await signedOutPage(browser);
  try {
    await signInThroughForm(page, qaEmail, qaPassword);
    await page.goto('/workbooks');
    await page.getByRole('button', { name: /^Account menu/ }).click();
    await page.getByRole('menuitem', { name: 'Sign out' }).click();
    await expect(page).toHaveURL(/\/sign-in/, { timeout: 30_000 });

    // The protected page now bounces back to sign-in.
    await page.goto('/workbooks');
    await expect(page).toHaveURL(/\/sign-in/);

    await signInThroughForm(page, qaEmail, qaPassword);
    await expect(page).not.toHaveURL(/\/sign-in/);
  } finally {
    await page.context().close();
  }
});

test('UI-auth-01 a wrong password shows the error and stays on sign-in', async ({ browser }) => {
  const page = await signedOutPage(browser);
  try {
    // Waits out a 429 and returns only once the server rejected the credentials.
    await submitWrongPassword(page, qaEmail, `${qaPassword}-wrong`);
    await expect(errorBanner(page)).toContainText('do not match');
    await expect(page).toHaveURL(/\/sign-in/);
  } finally {
    await page.context().close();
  }
});

test('A1 and A4 password visibility works from the keyboard on a narrow screen', async ({ browser }) => {
  const page = await signedOutPage(browser);
  try {
    await page.setViewportSize({ width: 320, height: 480 });
    await page.goto('/sign-in');
    const skip = page.getByRole('link', { name: 'Skip to main content' });
    await page.keyboard.press('Tab');
    await expect(skip).toBeFocused();
    await skip.press('Enter');
    const main = page.getByRole('main');
    await expect(main).toHaveAttribute('id', 'main-content');
    await expect(main).toBeFocused();
    const password = page.getByLabel('Password', { exact: true });
    const show = page.getByRole('button', { name: 'Show password' });
    await password.fill('keyboard fixture');
    await password.press('Tab');
    await expect(show).toBeFocused();
    await show.press('Enter');
    await expect(password).toHaveAttribute('type', 'text');
    await expect(show).toBeFocused();
    await show.press('Space');
    await expect(password).toHaveAttribute('type', 'password');
    await expect(errorBanner(page)).toHaveCount(0);
    await expect(page.locator('form [aria-invalid="true"]')).toHaveCount(0);
    await expect(page).toHaveURL(/\/sign-in/);
  } finally {
    await page.context().close();
  }
});

test('A2 and A3 direct signup respects server policy and focuses the first missing field', async ({ browser }) => {
  const page = await signedOutPage(browser);
  try {
    const { allowSignup } = await authCapabilities(page);
    let requests = 0;
    await page.route('**/api/auth/signup', (route) => {
      requests++;
      return route.abort();
    });
    await page.goto('/sign-up?redirect_url=%2Fworkbooks');
    const submit = page.getByRole('button', { name: 'Create account' });
    if (allowSignup === false) {
      await expect(submit).toHaveCount(0);
      await expect(page.getByRole('link', { name: 'Sign in' })).toHaveAttribute(
        'href', '/sign-in?redirect_url=%2Fworkbooks'
      );
    } else {
      await expect(page.getByLabel('Password', { exact: true })).toHaveAccessibleDescription('At least 8 characters.');
      await submit.click();
      const first = page.getByLabel('First name');
      await expect(first).toBeFocused();
      await expect(first).toHaveAttribute('aria-invalid', 'true');
    }
    expect(requests).toBe(0);
  } finally {
    await page.context().close();
  }
});

test('UI-auth-05 recovery shows an email result only when email is available', async ({ browser }) => {
  const page = await signedOutPage(browser);
  try {
    const { emailEnabled } = await authCapabilities(page);
    let requests = 0;
    await page.route('**/api/auth/forgot', async (route) => {
      requests++;
      expect(route.request().postDataJSON()).toEqual({ email: 'recovery-fixture@example.com' });
      await route.fulfill({ json: { ok: true } });
    });
    await page.goto('/forgot-password');
    const submit = page.getByRole('button', { name: 'Send reset link' });
    if (emailEnabled) {
      await page.getByLabel('Email').fill('recovery-fixture@example.com');
      await submit.click();
      await expect(page.getByRole('status')).toContainText('Check your email');
      expect(requests).toBe(1);
    } else {
      await expect(submit).toHaveCount(0);
      await expect(page.getByRole('link', { name: 'Back to sign in' })).toBeVisible();
      expect(requests).toBe(0);
    }
  } finally {
    await page.context().close();
  }
});

test('UI-auth-09 a signed-out deep link returns there after sign-in', async ({ browser, request }) => {
  test.setTimeout(240_000);
  const { workbookId } = await createWorkbook(request, uniqueName('auth'));
  bin.workbook(workbookId);
  const { tableId } = await createTable(request, workbookId, 'Deep link');

  const page = await signedOutPage(browser);
  try {
    const target = `/workbooks/${workbookId}/${tableId}`;
    await page.goto(target);
    await expect(page).toHaveURL(/\/sign-in/);
    await signInThroughForm(page, qaEmail, qaPassword);
    await expect(page).toHaveURL(new RegExp(`${target}$`), { timeout: 30_000 });
  } finally {
    await page.context().close();
  }
});

test('UI-set-02 change the password, sign in with it, then restore the old one', async ({ browser, request }) => {
  test.setTimeout(300_000);
  const email = `qa-auth-${Date.now()}@example.com`;
  const original = 'original pass phrase 1';
  const changed = 'changed pass phrase 2';

  const signup = await request.post(`${apiUrl}/auth/signup`, {
    data: { email, password: original, name: 'QA Password' },
  });
  test.skip(!signup.ok(), `sign-up answered HTTP ${signup.status()}: a throwaway account is not available`);

  async function changePasswordInUi(page: Page, current: string, next: string): Promise<void> {
    await page.goto('/settings/profile');
    await page.getByLabel('Current password').fill(current);
    await page.getByLabel('New password', { exact: true }).fill(next);
    await page.getByLabel('Confirm new password').fill(next);
    const answered = page.waitForResponse((r) => r.url().includes('/change-password') && r.request().method() === 'POST');
    await page.getByRole('button', { name: 'Change password' }).click();
    expect((await answered).ok()).toBe(true);
  }

  // 1. Sign in with the original, finish first-run screens, change the password.
  const first = await signedOutPage(browser);
  try {
    await signInThroughForm(first, email, original);
    await finishOnboarding(first, 'QA Auth');
    await changePasswordInUi(first, original, changed);
  } finally {
    await first.context().close();
  }

  // 2. The old password no longer signs in; the new one does. Then change it back (the 2xx of
  // the change call is the check; signing in once more on a throwaway account adds nothing).
  const second = await signedOutPage(browser);
  try {
    await submitWrongPassword(second, email, original);
    await expect(errorBanner(second)).toContainText('do not match');

    await signInThroughForm(second, email, changed);
    await expect(second).not.toHaveURL(/\/sign-in/);
    await changePasswordInUi(second, changed, original);
  } finally {
    await second.context().close();
  }
});
