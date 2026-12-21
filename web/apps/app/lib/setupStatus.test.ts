import { afterEach, beforeEach, expect, test } from 'vitest';
import hostedFixture from './__fixtures__/config.hosted.json';
import ossFixture from './__fixtures__/config.oss.json';
import type { Capabilities } from './capabilities';
import {
  type FrontendServices,
  frontendServices,
  setupRows,
} from './setupStatus';

const oss = ossFixture as Capabilities;
const hosted = hostedFixture as Capabilities;

const feOff: FrontendServices = {
  sentry: false,
  posthog: false,
  growthbook: false,
  knock: false,
  arcjet: false,
  betterstack: false,
  agGridEnterprise: false,
};

const COMMUNITY_NOTE =
  'Community grid. Paste, copy and Run rows menus are limited.';
const CONFIG_OFF_NOTE = 'Could not read /config. Showing defaults.';

const IDS = [
  'config',
  'auth',
  'billing',
  'richapi',
  'email',
  'services.storage',
  'services.email',
  'services.analytics',
  'services.featureFlags',
  'services.tracing',
  'integrations.hubspot',
  'integrations.pipedrive',
  'integrations.gohighlevel',
  'sentry',
  'posthog',
  'growthbook',
  'knock',
  'arcjet',
  'betterstack',
  'agGridEnterprise',
] as const;

test('oss fixture with every frontend service off lists 20 rows', () => {
  const rows = setupRows(oss, 'backend', feOff, 'local');
  expect(rows).toHaveLength(20);
  expect(rows.map((row) => row.id)).toEqual([...IDS]);

  const config = rows.find((row) => row.id === 'config');
  expect(config).toMatchObject({
    group: 'Server',
    label: 'Backend config',
    on: true,
    note: '',
  });

  const billing = rows.find((row) => row.id === 'billing');
  expect(billing).toMatchObject({ label: 'Billing', on: false, note: '' });

  const auth = rows.find((row) => row.id === 'auth');
  expect(auth).toMatchObject({
    label: 'Sign-in',
    on: true,
    note: 'Email and password on this server',
  });

  const grid = rows.find((row) => row.id === 'agGridEnterprise');
  expect(grid).toMatchObject({
    group: 'Frontend services',
    on: false,
    note: COMMUNITY_NOTE,
  });

  expect(rows.find((row) => row.id === 'services.storage')?.group).toBe(
    'Backend services'
  );
  expect(rows.find((row) => row.id === 'integrations.hubspot')?.group).toBe(
    'Integrations'
  );
});

test('hosted fixture with a local build marks sign-in off', () => {
  const rows = setupRows(hosted, 'backend', feOff, 'local');
  const auth = rows.find((row) => row.id === 'auth');
  expect(auth).toMatchObject({
    on: false,
    note: 'The backend says clerk but this build uses local. Rebuild with the matching NEXT_PUBLIC_TEXAU_EDITION.',
  });
});

test('a default source marks backend config off', () => {
  const rows = setupRows(oss, 'default', feOff, 'local');
  const config = rows.find((row) => row.id === 'config');
  expect(config).toMatchObject({ on: false, note: CONFIG_OFF_NOTE });
});

test('a matching clerk build names Clerk, and an enterprise licence drops the community note', () => {
  const clerk = setupRows(hosted, 'backend', feOff, 'clerk');
  expect(clerk.find((row) => row.id === 'auth')).toMatchObject({
    on: true,
    note: 'Clerk',
  });

  const licensed = setupRows(
    oss,
    'backend',
    { ...feOff, agGridEnterprise: true },
    'local'
  );
  expect(licensed.find((row) => row.id === 'agGridEnterprise')).toMatchObject({
    on: true,
    note: '',
  });
});

const SENTRY_KEYS = [
  'NEXT_PUBLIC_SENTRY_DSN',
  'NEXT_PUBLIC_SENTRY_ENABLED',
] as const;

const savedSentry: Partial<
  Record<(typeof SENTRY_KEYS)[number], string | undefined>
> = {};

beforeEach(() => {
  for (const key of SENTRY_KEYS) {
    savedSentry[key] = process.env[key];
    delete process.env[key];
  }
});

afterEach(() => {
  for (const key of SENTRY_KEYS) {
    const value = savedSentry[key];
    if (value === undefined) {
      delete process.env[key];
    } else {
      process.env[key] = value;
    }
  }
});

const DSN = 'https://example.ingest.sentry.io/1';

function sentryOn(): boolean {
  return (
    setupRows(oss, 'backend', frontendServices(), 'local').find(
      (row) => row.id === 'sentry'
    )?.on === true
  );
}

test('sentry is on when a DSN is set and the flag is unset', () => {
  process.env.NEXT_PUBLIC_SENTRY_DSN = DSN;
  expect(sentryOn()).toBe(true);
});

test('sentry is on when the flag is the string true and a DSN is set', () => {
  process.env.NEXT_PUBLIC_SENTRY_DSN = DSN;
  process.env.NEXT_PUBLIC_SENTRY_ENABLED = 'true';
  expect(sentryOn()).toBe(true);
});

test('sentry is off when the flag is not true, even with a DSN', () => {
  process.env.NEXT_PUBLIC_SENTRY_DSN = DSN;
  process.env.NEXT_PUBLIC_SENTRY_ENABLED = 'false';
  expect(sentryOn()).toBe(false);

  process.env.NEXT_PUBLIC_SENTRY_ENABLED = 'TRUE';
  expect(sentryOn()).toBe(false);
});

test('sentry is off when no DSN is set', () => {
  process.env.NEXT_PUBLIC_SENTRY_ENABLED = 'true';
  expect(sentryOn()).toBe(false);
});
