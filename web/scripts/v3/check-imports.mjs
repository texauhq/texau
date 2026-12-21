import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, extname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = join(here, '../..');

const SOURCE_EXT = new Set([
  '.ts',
  '.tsx',
  '.js',
  '.jsx',
  '.mjs',
  '.cjs',
  '.mts',
  '.cts',
]);

const SKIP_DIRS = new Set([
  'node_modules',
  '.next',
  '.git',
  'dist',
  '.turbo',
  'coverage',
  '.cache',
  'out',
  'build',
  'storybook-static',
]);

const CLERK_SPECIFIER =
  /(?:\bfrom\s*|\bimport\s*\(\s*|\brequire\s*\(\s*|\bimport\s+)['"](@clerk\/[^'"]+)['"]/g;

const GRID_SPECIFIER =
  /(?:\bfrom\s*|\bimport\s*\(\s*|\brequire\s*\(\s*|\bimport\s+)['"](ag-grid-enterprise(?:\/[^'"]*)?)['"]/g;

const STRIPE_SPECIFIER =
  /(?:\bfrom\s*|\bimport\s*\(\s*|\brequire\s*\(\s*|\bimport\s+)['"]((?:stripe|@stripe\/[^'"/]+)(?:\/[^'"]*)?)['"]/g;

const GRID_ALLOWED = new Set([
  'packages/design-system/components/ui/AGDataGrid/modules.ts',
  'packages/next-config/index.ts',
]);

function isAllowed(specifier) {
  return (
    specifier === '@clerk/testing' || specifier.startsWith('@clerk/testing/')
  );
}

function isAuthPackage(file) {
  const rel = repoPath(file);
  return rel === 'packages/auth' || rel.startsWith('packages/auth/');
}

function stripLineComment(line) {
  let quote = null;
  for (let i = 0; i < line.length - 1; i += 1) {
    const char = line[i];
    if (quote) {
      if (char === '\\') {
        i += 1;
        continue;
      }
      if (char === quote) {
        quote = null;
      }
      continue;
    }
    if (char === '"' || char === "'" || char === '`') {
      quote = char;
      continue;
    }
    if (char === '/' && line[i + 1] === '/') {
      return line.slice(0, i);
    }
  }
  return line;
}

function withoutComments(text) {
  const withoutBlocks = text.replace(/\/\*[\s\S]*?\*\//g, '');
  return withoutBlocks
    .split('\n')
    .map((line) => stripLineComment(line))
    .join('\n');
}

function sourceFiles(dir) {
  if (!existsSync(dir)) {
    return [];
  }
  if (statSync(dir).isFile()) {
    return [dir];
  }
  const files = [];
  const walk = (current) => {
    for (const entry of readdirSync(current, { withFileTypes: true })) {
      const path = join(current, entry.name);
      if (entry.isDirectory()) {
        if (!SKIP_DIRS.has(entry.name)) {
          walk(path);
        }
        continue;
      }
      if (SOURCE_EXT.has(extname(entry.name))) {
        files.push(path);
      }
    }
  };
  walk(dir);
  return files;
}

function repoPath(file) {
  return relative(repoRoot, file).split('\\').join('/');
}

function clerkImports(text) {
  const found = [];
  for (const match of withoutComments(text).matchAll(CLERK_SPECIFIER)) {
    const specifier = match[1];
    if (specifier && !isAllowed(specifier)) {
      found.push(specifier);
    }
  }
  return found;
}

function isPaymentsPackage(file) {
  const rel = repoPath(file);
  return rel === 'packages/payments' || rel.startsWith('packages/payments/');
}

function specifiers(text, pattern) {
  const found = [];
  for (const match of withoutComments(text).matchAll(pattern)) {
    if (match[1]) {
      found.push(match[1]);
    }
  }
  return found;
}

function pushHits(hits, rel, specifiers) {
  if (specifiers.length > 0) {
    hits.push(`${rel}: ${specifiers.join(', ')}`);
  }
}

function report(message, hits) {
  if (hits.length === 0) {
    return;
  }
  console.error(message);
  for (const hit of hits) {
    console.error(hit);
  }
}

function main() {
  const clerkHits = [];
  const gridHits = [];
  const stripeHits = [];
  for (const file of sourceFiles(repoRoot)) {
    const text = readFileSync(file, 'utf8');
    const rel = repoPath(file);
    if (!isAuthPackage(file)) {
      pushHits(clerkHits, rel, clerkImports(text));
    }
    if (!GRID_ALLOWED.has(rel)) {
      pushHits(gridHits, rel, specifiers(text, GRID_SPECIFIER));
    }
    if (!isPaymentsPackage(file)) {
      pushHits(stripeHits, rel, specifiers(text, STRIPE_SPECIFIER));
    }
  }
  report('Import from @repo/auth.', clerkHits);
  report('Import ag-grid-enterprise only from the grid module seam.', gridHits);
  report('Import Stripe only from @repo/payments.', stripeHits);
  if (clerkHits.length > 0 || gridHits.length > 0 || stripeHits.length > 0) {
    process.exit(1);
  }
}

main();
