import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import {
  apiPrefetchOrigin,
  appHost,
  assetUrl,
  legacyAssetUrl,
  resolveAssetUrl,
  supportEmail,
  webhookBaseUrl,
} from './publicUrls';

const KEYS = [
  'NEXT_PUBLIC_TEXAU_EDITION',
  'NEXT_PUBLIC_WEBHOOK_URL',
  'NEXT_PUBLIC_APP_URL',
  'NEXT_PUBLIC_API_URL',
  'NEXT_PUBLIC_ASSETS_URL',
  'NEXT_PUBLIC_LEGACY_ASSETS_URL',
  'NEXT_PUBLIC_SUPPORT_EMAIL',
] as const;

const saved: Partial<Record<(typeof KEYS)[number], string | undefined>> = {};

beforeEach(() => {
  for (const key of KEYS) {
    saved[key] = process.env[key];
    delete process.env[key];
  }
});

afterEach(() => {
  for (const key of KEYS) {
    const value = saved[key];
    if (value === undefined) {
      delete process.env[key];
    } else {
      process.env[key] = value;
    }
  }
});

test('webhookBaseUrl hosted uses the API origin, or /webhooks when unset', () => {
  expect(webhookBaseUrl()).toBe('/webhooks');
  process.env.NEXT_PUBLIC_API_URL = 'https://api.acme.io/api/v1';
  expect(webhookBaseUrl()).toBe('https://api.acme.io/webhooks');
});

test('webhookBaseUrl oss uses the API origin', () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  process.env.NEXT_PUBLIC_API_URL = 'http://10.0.0.5:8080/api/v1';
  expect(webhookBaseUrl()).toBe('http://10.0.0.5:8080/webhooks');
});

test('webhookBaseUrl prefers NEXT_PUBLIC_WEBHOOK_URL in both editions', () => {
  process.env.NEXT_PUBLIC_WEBHOOK_URL = 'https://hooks.acme.io/in';
  expect(webhookBaseUrl()).toBe('https://hooks.acme.io/in');
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  process.env.NEXT_PUBLIC_API_URL = 'http://10.0.0.5:8080/api/v1';
  expect(webhookBaseUrl()).toBe('https://hooks.acme.io/in');
});

test('webhookBaseUrl oss without a usable API URL is /webhooks', () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  expect(webhookBaseUrl()).toBe('/webhooks');
  process.env.NEXT_PUBLIC_API_URL = 'not a url';
  expect(webhookBaseUrl()).toBe('/webhooks');
});

test('appHost with nothing set is the page host in a browser and empty on the server', () => {
  expect(appHost()).toBe(`${window.location.host}/`);
  vi.stubGlobal('window', undefined);
  expect(appHost()).toBe('');
  vi.unstubAllGlobals();
});

test('appHost is the host of NEXT_PUBLIC_APP_URL with a trailing slash', () => {
  process.env.NEXT_PUBLIC_APP_URL = 'https://gtm.acme.io';
  expect(appHost()).toBe('gtm.acme.io/');
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  process.env.NEXT_PUBLIC_APP_URL = 'http://10.0.0.5:3000';
  expect(appHost()).toBe('10.0.0.5:3000/');
});

test('assetUrl uses the hosted bucket unless overridden', () => {
  expect(assetUrl('templates/email-validator.png')).toBe(
    'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/templates/email-validator.png'
  );
  process.env.NEXT_PUBLIC_ASSETS_URL = 'https://cdn.acme.io/';
  expect(assetUrl('logo.svg')).toBe('https://cdn.acme.io/logo.svg');
});

test('assetUrl oss does not fall back to the TexAu bucket', () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  expect(assetUrl('logo.svg')).toBe('/assets/logo.svg');
  expect(assetUrl('logo.svg')).not.toMatch(/amazonaws|texau/i);
  process.env.NEXT_PUBLIC_ASSETS_URL = 'https://cdn.acme.io/';
  expect(assetUrl('logo.svg')).toBe('https://cdn.acme.io/logo.svg');
  process.env.NEXT_PUBLIC_ASSETS_URL = '';
  expect(assetUrl('logo.svg')).toBe('/assets/logo.svg');
});

test('resolveAssetUrl rewrites a TexAu bucket URL only in oss', () => {
  const bucket =
    'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/packages/fullenrich.svg';
  expect(resolveAssetUrl(bucket)).toBe(bucket);
  expect(resolveAssetUrl('')).toBe('');
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  expect(resolveAssetUrl(bucket)).toBe('/assets/packages/fullenrich.svg');
  expect(resolveAssetUrl('https://cdn.brandfetch.io/icon.png')).toBe(
    'https://cdn.brandfetch.io/icon.png'
  );
  expect(resolveAssetUrl('')).toBe('');
  process.env.NEXT_PUBLIC_ASSETS_URL = 'https://cdn.acme.io';
  expect(resolveAssetUrl(bucket)).toBe(
    'https://cdn.acme.io/packages/fullenrich.svg'
  );
});

test('legacyAssetUrl uses the v2 bucket unless overridden', () => {
  expect(legacyAssetUrl('platforms/logos/hunter.svg')).toBe(
    'https://assets-of-v2.s3.amazonaws.com/platforms/logos/hunter.svg'
  );
  process.env.NEXT_PUBLIC_LEGACY_ASSETS_URL = 'https://legacy.acme.io';
  expect(legacyAssetUrl('platforms/logos/smartlead.jpg')).toBe(
    'https://legacy.acme.io/platforms/logos/smartlead.jpg'
  );
});

test('legacyAssetUrl oss does not fall back to the TexAu bucket', () => {
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  expect(legacyAssetUrl('platforms/logos/hunter.svg')).toBe(
    '/assets/platforms/logos/hunter.svg'
  );
  expect(legacyAssetUrl('platforms/logos/hunter.svg')).not.toMatch(
    /amazonaws|texau/i
  );
  process.env.NEXT_PUBLIC_LEGACY_ASSETS_URL = 'https://legacy.acme.io';
  expect(legacyAssetUrl('platforms/logos/smartlead.jpg')).toBe(
    'https://legacy.acme.io/platforms/logos/smartlead.jpg'
  );
});

test('supportEmail is null when NEXT_PUBLIC_SUPPORT_EMAIL is unset, in both editions', () => {
  expect(supportEmail()).toBeNull();
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  expect(supportEmail()).toBeNull();
});

test('supportEmail prefers NEXT_PUBLIC_SUPPORT_EMAIL in both editions', () => {
  process.env.NEXT_PUBLIC_SUPPORT_EMAIL = 'help@acme.io';
  expect(supportEmail()).toBe('help@acme.io');
  process.env.NEXT_PUBLIC_TEXAU_EDITION = 'oss';
  expect(supportEmail()).toBe('help@acme.io');
});

test('blank env vars count as unset', () => {
  process.env.NEXT_PUBLIC_WEBHOOK_URL = '';
  process.env.NEXT_PUBLIC_SUPPORT_EMAIL = '';
  process.env.NEXT_PUBLIC_ASSETS_URL = '';
  process.env.NEXT_PUBLIC_APP_URL = '';
  expect(webhookBaseUrl()).toBe('/webhooks');
  expect(supportEmail()).toBeNull();
  expect(assetUrl('a.png')).toBe(
    'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/a.png'
  );
  expect(appHost()).toBe(`${window.location.host}/`);
});

describe('apiPrefetchOrigin', () => {
  test('returns the origin of a cross-origin API URL', () => {
    expect(
      apiPrefetchOrigin('https://api.acme.io/api/v1', 'https://app.acme.io')
    ).toBe('https://api.acme.io');
  });

  test('returns null for the page origin, a relative URL, unset or malformed values', () => {
    expect(
      apiPrefetchOrigin('https://app.acme.io/api/v1', 'https://app.acme.io/')
    ).toBeNull();
    expect(apiPrefetchOrigin('/api/v1', 'https://app.acme.io')).toBeNull();
    expect(apiPrefetchOrigin(undefined, 'https://app.acme.io')).toBeNull();
    expect(apiPrefetchOrigin('not a url', 'https://app.acme.io')).toBeNull();
  });

  test('still returns the API origin when the app URL is unset or malformed', () => {
    expect(apiPrefetchOrigin('http://localhost:8080/api/v1', undefined)).toBe(
      'http://localhost:8080'
    );
    expect(apiPrefetchOrigin('http://localhost:8080/api/v1', 'nope')).toBe(
      'http://localhost:8080'
    );
  });
});
