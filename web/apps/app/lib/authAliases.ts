import type { Edition } from './edition';

const OSS_ALIASES: Record<string, string> = {
  '@repo/auth/client': './packages/auth/local/client.tsx',
  '@repo/auth/server': './packages/auth/local/server.ts',
  '@repo/auth/middleware': './packages/auth/local/middleware.ts',
  '@repo/auth/proxy': './packages/auth/local/middleware.ts',
  '@repo/auth/provider': './packages/auth/local/provider.tsx',
  '@repo/auth/components/sign-in':
    './packages/auth/local/components/sign-in.tsx',
  '@repo/auth/components/sign-up':
    './packages/auth/local/components/sign-up.tsx',
};

export function authAliases(edition: Edition): Record<string, string> {
  if (edition !== 'oss') {
    return {};
  }
  return { ...OSS_ALIASES };
}
