// @vitest-environment node
import { expect, test, vi } from 'vitest';
import hostedFixture from './__fixtures__/config.hosted.json';
import ossFixture from './__fixtures__/config.oss.json';
import {
  configUrl,
  defaultCapabilities,
  parseCapabilities,
} from './capabilities';
import { fetchCapabilities } from './capabilities.server';
import { authProvider } from './edition';

vi.mock('server-only', () => ({}));

const respond = (status: number, body: unknown) =>
  vi.fn(async () => Response.json(body, { status })) as unknown as typeof fetch;
const reject = (error: unknown) =>
  vi.fn(async () => {
    throw error;
  }) as unknown as typeof fetch;

test('fixtures parse', () => {
  expect(parseCapabilities(ossFixture)).toEqual(ossFixture);
  expect(parseCapabilities(hostedFixture)).toEqual(hostedFixture);
});

test('fixtures match the edition defaults', () => {
  expect(defaultCapabilities('oss')).toEqual(ossFixture);
  expect(defaultCapabilities('hosted')).toEqual(hostedFixture);
});

test('extra keys are ignored', () => {
  expect(parseCapabilities({ ...ossFixture, future: true })).toEqual(
    ossFixture
  );
});

test('bad payloads parse to null', () => {
  expect(parseCapabilities(null)).toBeNull();
  expect(parseCapabilities({ ...ossFixture, billingEnabled: 'no' })).toBeNull();
  expect(
    parseCapabilities({ ...ossFixture, auth: { provider: 'okta' } })
  ).toBeNull();
  const { services: _services, ...missing } = ossFixture;
  expect(parseCapabilities(missing)).toBeNull();
});

test('defaults per edition', () => {
  expect(defaultCapabilities('oss')).toMatchObject({
    billingEnabled: false,
    richApiRequired: true,
    auth: { provider: 'local' },
  });
  expect(defaultCapabilities('hosted')).toMatchObject({
    billingEnabled: true,
    richApiRequired: false,
    auth: { provider: 'clerk' },
  });
});

test('configUrl', () => {
  expect(configUrl('http://api:8080/api/v1/')).toBe(
    'http://api:8080/api/v1/config'
  );
  expect(configUrl('http://api:8080/api/v1')).toBe(
    'http://api:8080/api/v1/config'
  );
  expect(configUrl(undefined)).toBeNull();
  expect(configUrl('')).toBeNull();
});

test('authProvider follows the edition', () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  expect(authProvider()).toBe('local');
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'hosted');
  expect(authProvider()).toBe('clerk');
  vi.unstubAllEnvs();
  expect(authProvider()).toBe('clerk');
});

test('fetchCapabilities falls back on 500, network error, timeout and junk', async () => {
  for (const impl of [
    respond(500, {}),
    reject(new TypeError('fetch failed')),
    reject(new DOMException('t', 'TimeoutError')),
    respond(200, { nope: 1 }),
  ]) {
    await expect(
      fetchCapabilities('http://api/api/v1', 'oss', impl)
    ).resolves.toEqual({
      capabilities: defaultCapabilities('oss'),
      source: 'default',
    });
  }
});

test('fetchCapabilities returns backend values', async () => {
  const impl = respond(200, ossFixture);
  await expect(
    fetchCapabilities('http://api/api/v1', 'oss', impl)
  ).resolves.toEqual({ capabilities: ossFixture, source: 'backend' });
  expect(impl).toHaveBeenCalledWith(
    'http://api/api/v1/config',
    expect.objectContaining({ next: { revalidate: 300 } })
  );
});

test('no base URL means defaults without a fetch', async () => {
  const impl = vi.fn();
  await fetchCapabilities(undefined, 'hosted', impl);
  expect(impl).not.toHaveBeenCalled();
});

test('version defaults to dev when the server does not send it', () => {
  const { version: _version, ...withoutVersion } = ossFixture;
  expect(parseCapabilities(withoutVersion)?.version).toBe('dev');
});

test('version is kept when the server sends it', () => {
  expect(parseCapabilities({ ...ossFixture, version: '0.2.0' })?.version).toBe(
    '0.2.0'
  );
});

test('aiProviders defaults to empty and passes through', () => {
  expect(parseCapabilities(ossFixture)?.aiProviders).toEqual([]);
  expect(
    parseCapabilities({ ...ossFixture, aiProviders: ['perplexity'] })
      ?.aiProviders
  ).toEqual(['perplexity']);
});
