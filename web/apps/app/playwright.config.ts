import path from 'node:path';
import { defineConfig, devices } from '@playwright/test';

// E2E_AUTH=local runs the self-host suite (local sign-in, projects oss-setup and oss) against a
// running stack, by default `make up` on :3000. Anything else keeps the Clerk projects.
const localAuth = process.env.E2E_AUTH === 'local';
const baseURL =
  process.env.E2E_BASE_URL || (localAuth ? 'http://localhost:3000' : 'http://localhost:3001');
const authDir = path.join(__dirname, 'e2e/.auth');

const browser = {
  ...devices['Desktop Chrome'],
};

export default defineConfig({
  testDir: './e2e',
  snapshotPathTemplate: '{snapshotDir}/{testFileDir}/{testFileName}-snapshots/{arg}-{projectName}{ext}',
  fullyParallel: true,
  metadata: process.env.QA_RELEASE_SHA ? { qaCommit: process.env.QA_RELEASE_SHA } : {},
  forbidOnly: !!process.env.CI,
  timeout: 90_000,
  expect: {
    timeout: 15_000,
  },
  reporter: [
    ['list'],
    ['html', { open: 'never', outputFolder: 'playwright-report' }],
  ],
  use: {
    baseURL,
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },
  projects: localAuth
    ? [
        {
          name: 'oss-setup',
          testMatch: /local\.setup\.ts/,
          retries: 0,
        },
        {
          name: 'oss',
          testDir: './e2e/oss',
          dependencies: ['oss-setup'],
          testMatch: /.*\.spec\.ts/,
          retries: process.env.CI ? 2 : 0,
          use: {
            ...browser,
            storageState: path.join(authDir, 'oss.json'),
          },
        },
      ]
    : [
        {
          name: 'setup',
          testMatch: /global\.setup\.ts/,
          retries: 0,
        },
        {
          name: 'flag-off',
          dependencies: ['setup'],
          testMatch: /.*\.spec\.ts/,
          testIgnore: /[\\/]oss[\\/]/,
          retries: process.env.CI ? 2 : 0,
          use: {
            ...browser,
            storageState: path.join(authDir, 'flag-off.json'),
          },
        },
        {
          name: 'flag-on',
          dependencies: ['setup'],
          testMatch: /.*\.spec\.ts/,
          testIgnore: [/routes\.spec\.ts/, /[\\/]oss[\\/]/],
          retries: process.env.CI ? 2 : 0,
          use: {
            ...browser,
            storageState: path.join(authDir, 'flag-on.json'),
          },
        },
      ],
  webServer: process.env.E2E_BASE_URL || localAuth
    ? undefined
    : {
        command: 'pnpm --filter app dev',
        url: 'http://localhost:3001',
        reuseExistingServer: false,
        timeout: 180_000,
      },
});
