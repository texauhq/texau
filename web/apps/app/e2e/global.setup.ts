import fs from 'node:fs';
import path from 'node:path';
import { clerk, clerkSetup } from '@clerk/testing/playwright';
import { test as setup } from '@playwright/test';

setup.describe.configure({ mode: 'serial' });

const authDir = path.join(__dirname, '.auth');
const authFile = path.join(authDir, 'user.json');

setup('global setup', async () => {
  await clerkSetup();
});

setup('authenticate and save state', async ({ page, context, baseURL }) => {
  const email = process.env.E2E_EMAIL;
  const password = process.env.E2E_PASSWORD;
  if (!email || !password) {
    throw new Error('E2E_EMAIL and E2E_PASSWORD are required.');
  }

  await page.goto('/sign-in');
  await clerk.signIn({
    page,
    signInParams: {
      strategy: 'password',
      identifier: email,
      password,
    },
  });

  await page.goto('/');
  await page.waitForURL(/\/(select-workspace|workbooks)/);

  fs.mkdirSync(authDir, { recursive: true });
  await context.storageState({ path: authFile });

  const origin = baseURL ?? 'http://localhost:3001';
  await context.addCookies([{ name: 'tx-v3-force', value: '0', url: origin }]);
  await context.storageState({ path: path.join(authDir, 'flag-off.json') });
  await context.addCookies([{ name: 'tx-v3-force', value: '1', url: origin }]);
  await context.storageState({ path: path.join(authDir, 'flag-on.json') });
});
