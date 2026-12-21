// @vitest-environment node
import { readFileSync, readdirSync, statSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test, vi } from 'vitest';
import { authAliases } from '../../../apps/app/lib/authAliases';

vi.mock('server-only', () => ({}));

vi.mock('next/headers', () => ({
  cookies: async () => ({
    get: () => undefined,
  }),
  headers: async () => new Headers(),
}));

vi.mock('next/navigation', () => ({
  redirect: () => {
    throw new Error('REDIRECT');
  },
}));

const repoRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  '../../..'
);

const IMPORT_RE =
  /import\s+(type\s+)?\{([^}]*)\}\s+from\s+['"]@repo\/auth\/([^'"]+)['"]/g;

const SKIP_DIRS = new Set(['node_modules', 'e2e', '.next']);

const AS_SPLIT = /\s+as\s+/;
const IDENTIFIER = /^[A-Za-z_$][\w$]*$/;

function stripComments(text: string): string {
  return text.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
}

function exportName(specifier: string): string | null {
  const trimmed = specifier.trim();
  if (!trimmed || trimmed.startsWith('type ')) {
    return null;
  }
  const name = trimmed.split(AS_SPLIT)[0]?.trim();
  if (!name || !IDENTIFIER.test(name)) {
    return null;
  }
  return name;
}

function walk(dir: string, files: string[]): void {
  for (const entry of readdirSync(dir)) {
    if (SKIP_DIRS.has(entry)) {
      continue;
    }
    const full = path.join(dir, entry);
    if (statSync(full).isDirectory()) {
      walk(full, files);
      continue;
    }
    if (entry.endsWith('.ts') || entry.endsWith('.tsx')) {
      files.push(full);
    }
  }
}

function addImport(
  found: Map<string, Set<string>>,
  aliases: Record<string, string>,
  match: RegExpMatchArray
): void {
  if (match[1]) {
    return;
  }
  const sub = match[3];
  if (!sub || !aliases[`@repo/auth/${sub}`]) {
    return;
  }
  const names = found.get(sub) ?? new Set<string>();
  for (const part of (match[2] ?? '').split(',')) {
    const name = exportName(part);
    if (name) {
      names.add(name);
    }
  }
  found.set(sub, names);
}

function importsBySubpath(): Map<string, Set<string>> {
  const files: string[] = [];
  walk(path.join(repoRoot, 'apps/app'), files);
  walk(path.join(repoRoot, 'packages/design-system'), files);
  walk(path.join(repoRoot, 'packages/feature-flags'), files);

  const aliases = authAliases('oss');
  const found = new Map<string, Set<string>>();
  for (const file of files) {
    const text = stripComments(readFileSync(file, 'utf8'));
    for (const match of text.matchAll(IMPORT_RE)) {
      addImport(found, aliases, match);
    }
  }
  return found;
}

function target(sub: string): string {
  const rel = authAliases('oss')[`@repo/auth/${sub}`];
  if (!rel) {
    throw new Error(`no oss alias for @repo/auth/${sub}`);
  }
  return path.resolve(repoRoot, rel);
}

test('oss aliases export every auth name the app imports', async () => {
  const found = importsBySubpath();
  for (const [sub, names] of found) {
    const mod = await import(target(sub));
    for (const name of names) {
      expect(mod, `${sub} → ${name}`).toHaveProperty(name);
    }
  }
  expect(found.size).toBeGreaterThanOrEqual(4);
});
