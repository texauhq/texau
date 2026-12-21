import { existsSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from 'vitest';
import { authAliases } from './authAliases';

const repoRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  '../../..'
);

const OSS_KEYS = [
  '@repo/auth/client',
  '@repo/auth/components/sign-in',
  '@repo/auth/components/sign-up',
  '@repo/auth/middleware',
  '@repo/auth/provider',
  '@repo/auth/proxy',
  '@repo/auth/server',
] as const;

test('hosted has no auth aliases', () => {
  expect(authAliases('hosted')).toEqual({});
});

test('oss aliases the seven auth entry points to files that exist', () => {
  const aliases = authAliases('oss');
  expect(Object.keys(aliases).sort()).toEqual([...OSS_KEYS].sort());
  expect(aliases['@repo/auth/client']).toBe('./packages/auth/local/client.tsx');
  expect(aliases['@repo/auth/server']).toBe('./packages/auth/local/server.ts');
  expect(aliases['@repo/auth/middleware']).toBe(
    './packages/auth/local/middleware.ts'
  );
  expect(aliases['@repo/auth/proxy']).toBe(
    './packages/auth/local/middleware.ts'
  );
  expect(aliases['@repo/auth/provider']).toBe(
    './packages/auth/local/provider.tsx'
  );
  expect(aliases['@repo/auth/components/sign-in']).toBe(
    './packages/auth/local/components/sign-in.tsx'
  );
  expect(aliases['@repo/auth/components/sign-up']).toBe(
    './packages/auth/local/components/sign-up.tsx'
  );
  for (const value of Object.values(aliases)) {
    expect(existsSync(path.resolve(repoRoot, value))).toBe(true);
  }
});
