import { hasHostedSource } from './lib/buildOutput';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';
import react from '../../packages/testing/node_modules/@vitejs/plugin-react';

// Tests assume the default edition. `build` depends on `test` in turbo.json, so an
// OSS deploy (NEXT_PUBLIC_TEXAU_EDITION=oss) would otherwise run them as OSS.
// Tests that need an edition stub it themselves.
delete process.env.NEXT_PUBLIC_TEXAU_EDITION;

const appRoot = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire(path.join(appRoot, 'package.json'));
const reactDir = path.dirname(require.resolve('react/package.json'));
const reactDomDir = path.dirname(require.resolve('react-dom/package.json'));

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: [
      ...(hasHostedSource
        ? [{ find: '@/billing', replacement: path.join(appRoot, 'ee/billing') }]
        : []),
      { find: '@', replacement: appRoot },
      { find: '@repo', replacement: path.resolve(appRoot, '../../packages') },
      { find: /^react-remove-scroll$/, replacement: path.resolve(appRoot, 'test-stubs/react-remove-scroll.tsx') },
      { find: /^react$/, replacement: reactDir },
      { find: /^react\/(.*)/, replacement: `${reactDir}/$1` },
      { find: /^react-dom$/, replacement: reactDomDir },
      { find: /^react-dom\/(.*)/, replacement: `${reactDomDir}/$1` },
    ],
  },
  test: {
    environment: 'jsdom',
    include: [
      '**/*.test.{ts,tsx}',
      '../../packages/auth/adapter.test.ts',
      '../../packages/auth/local/**/*.test.{ts,tsx}',
      '../../packages/design-system/components/ui/AGDataGrid/modules.test.ts',
      '../../packages/design-system/components/ui/badge.test.tsx',
      '../../packages/design-system/components/ui/button.test.tsx',
      '../../packages/design-system/components/ui/command.test.tsx',
      '../../packages/design-system/components/ui/input.test.tsx',
      '../../packages/design-system/lib/utils.test.ts',
      '../../packages/design-system/styles/no-drift.test.ts',
      '../../packages/design-system/styles/tokens.test.ts',
      '../../scripts/v3/shadcn-codemod.test.mjs',
      '../../packages/{notifications,security,observability,analytics}/**/*.test.{ts,tsx}',
    ],
    exclude: [
      'e2e/**',
      '**/node_modules/**',
      // tinyglobby does not apply **/node_modules/** to ../ includes.
      '../../packages/**/node_modules/**',
    ],
    server: {
      deps: {
        inline: [/@radix-ui\//, /@floating-ui\/react-dom/, /cmdk/],
      },
    },
  },
});
