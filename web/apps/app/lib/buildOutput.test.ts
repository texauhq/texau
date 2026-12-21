import { existsSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from 'vitest';
import { standaloneConfig } from './buildOutput';

test('standaloneConfig is empty unless NEXT_OUTPUT is standalone', () => {
  expect(standaloneConfig({})).toEqual({});
});

test('standaloneConfig traces files from the monorepo root', () => {
  const config = standaloneConfig({ NEXT_OUTPUT: 'standalone' });
  expect(config.output).toBe('standalone');
  expect(config.outputFileTracingRoot).toEqual(expect.any(String));
  expect(
    existsSync(
      path.join(String(config.outputFileTracingRoot), 'pnpm-workspace.yaml')
    )
  ).toBe(true);
});
