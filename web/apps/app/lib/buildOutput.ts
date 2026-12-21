import { existsSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import type { NextConfig } from 'next';

// apps/app/lib -> monorepo root (pnpm-workspace.yaml).
const repoRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  '../../..'
);

// Hosted (Vercel) never sets NEXT_OUTPUT, so the returned config stays empty.
export function standaloneConfig(
  env: Record<string, string | undefined>
): Pick<NextConfig, 'output' | 'outputFileTracingRoot'> {
  if (env.NEXT_OUTPUT !== 'standalone') {
    return {};
  }
  return {
    output: 'standalone',
    outputFileTracingRoot: repoRoot,
  };
}

export const hasHostedSource = existsSync(path.join(repoRoot, 'apps/app/ee/billing'));
