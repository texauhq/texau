// @vitest-environment node
import { keys as authKeys } from '@repo/auth/keys';
import { keys as coreKeys } from '@repo/next-config/keys';
import { afterEach, beforeEach, expect, test } from 'vitest';

const HOSTED_FULL = {
  CLERK_SECRET_KEY: 'sk_test_x',
  NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY: 'pk_test_x',
  NEXT_PUBLIC_CLERK_SIGN_IN_URL: '/sign-in',
  NEXT_PUBLIC_CLERK_SIGN_UP_URL: '/sign-up',
  NEXT_PUBLIC_CLERK_AFTER_SIGN_IN_URL: '/sign-in/after',
  NEXT_PUBLIC_CLERK_AFTER_SIGN_UP_URL: '/sign-up/after',
  NEXT_PUBLIC_PRIVACY_PATH: '/privacy',
  NEXT_PUBLIC_TERMS_PATH: '/terms',
  NEXT_PUBLIC_HELP_PATH: '/help',
  NEXT_PUBLIC_DEFAULT_TEMPLATE_PREVIEW_IMAGE: 'https://img.example/a.png',
  NEXT_PUBLIC_DEFAULT_TEMPLATE_VIDEO_URL: 'https://video.example/a.mp4',
  NEXT_PUBLIC_APP_URL: 'http://localhost:3000',
  NEXT_PUBLIC_WEB_URL: 'https://web.example',
};

const saved = { ...process.env };

function setEnv(values: Record<string, string>) {
  for (const key of Object.keys(process.env)) delete process.env[key];
  Object.assign(process.env, { NODE_ENV: 'test' }, values);
}

beforeEach(() => {
  delete process.env.SKIP_ENV_VALIDATION;
});

afterEach(() => {
  for (const key of Object.keys(process.env)) delete process.env[key];
  Object.assign(process.env, saved);
});

test('oss validates with no Clerk, web or template vars', () => {
  setEnv({
    NEXT_PUBLIC_TEXAU_EDITION: 'oss',
    NEXT_PUBLIC_APP_URL: 'http://localhost:3000',
    NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1',
  });
  expect(() => authKeys()).not.toThrow();
  expect(() => coreKeys()).not.toThrow();
});

test('oss still requires NEXT_PUBLIC_API_URL', () => {
  setEnv({
    NEXT_PUBLIC_TEXAU_EDITION: 'oss',
    NEXT_PUBLIC_APP_URL: 'http://localhost:3000',
  });
  expect(() => coreKeys()).toThrow();
});

test('hosted still requires CLERK_SECRET_KEY and NEXT_PUBLIC_WEB_URL', () => {
  setEnv({ NEXT_PUBLIC_APP_URL: 'http://localhost:3000' });
  expect(() => authKeys()).toThrow();
  expect(() => coreKeys()).toThrow();
});

test('hosted with a full Clerk set validates', () => {
  setEnv({ ...HOSTED_FULL });
  expect(() => authKeys()).not.toThrow();
  expect(() => coreKeys()).not.toThrow();
});

test('NEXT_PUBLIC_FORMULAS_API_URL is gone from the schema', () => {
  setEnv({ ...HOSTED_FULL, NEXT_PUBLIC_FORMULAS_API_URL: 'https://x.example' });
  expect('NEXT_PUBLIC_FORMULAS_API_URL' in coreKeys()).toBe(false);
});
