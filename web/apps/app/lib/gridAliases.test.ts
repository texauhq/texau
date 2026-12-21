import { existsSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from 'vitest';
import { gridAliases } from './gridAliases';

const repoRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  '../../..'
);

test('a licence key keeps the real ag-grid-enterprise package', () => {
  expect(gridAliases('some-licence-key')).toEqual({});
});

test('no licence key swaps ag-grid-enterprise for a stub that exists', () => {
  for (const key of [undefined, '', '   ']) {
    const aliases = gridAliases(key);
    expect(Object.keys(aliases)).toEqual(['ag-grid-enterprise']);
    const target = aliases['ag-grid-enterprise'];
    expect(target).toBeDefined();
    expect(existsSync(path.resolve(repoRoot, target as string))).toBe(true);
  }
});
