import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, extname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = join(here, '../..');
const defaultDir = join(repoRoot, 'apps/app/.next');

const EXTENSIONS = new Set(['.js', '.html', '.json', '.rsc']);
const PATTERN = /@clerk\/|clerk\.accounts|clerk\.com|__clerk|ClerkProvider/g;
// Strings found only in the commercial ag-grid-enterprise package. A build
// without NEXT_PUBLIC_AG_GRID_LICENSE aliases that package to a stub
// (apps/app/lib/gridAliases.ts), so none of its code may appear.
const GRID_PATTERN = /Invalid License|trial license/g;
const checkGrid = !process.env.NEXT_PUBLIC_AG_GRID_LICENSE?.trim();

function isManifest(file) {
  return file.endsWith('package.json');
}

function walk(dir, files) {
  if (!existsSync(dir)) {
    return;
  }
  if (statSync(dir).isFile()) {
    if (EXTENSIONS.has(extname(dir)) && !isManifest(dir)) {
      files.push(dir);
    }
    return;
  }
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === 'cache') {
        continue;
      }
      walk(path, files);
      continue;
    }
    if (EXTENSIONS.has(extname(entry.name)) && !isManifest(entry.name)) {
      files.push(path);
    }
  }
}

function fileLabel(file) {
  const fromCwd = relative(process.cwd(), file);
  return fromCwd.startsWith('..') ? file : fromCwd;
}

function hitsIn(file) {
  const text = readFileSync(file, 'utf8');
  const seen = new Set();
  const hits = [];
  const matches = [...text.matchAll(PATTERN)];
  if (checkGrid) {
    matches.push(...text.matchAll(GRID_PATTERN));
  }
  for (const match of matches) {
    const value = match[0];
    if (!value || seen.has(value)) {
      continue;
    }
    seen.add(value);
    hits.push(`${fileLabel(file)}: ${value}`);
  }
  return hits;
}

function main() {
  const dir = resolve(process.argv[2] ?? defaultDir);
  if (!existsSync(dir)) {
    console.error(`missing bundle dir: ${dir}`);
    process.exit(1);
  }
  const files = [];
  walk(dir, files);
  const hits = files.flatMap(hitsIn);
  if (hits.length > 0) {
    for (const hit of hits) {
      console.log(hit);
    }
    process.exit(1);
  }
  console.log(
    checkGrid
      ? 'oss bundle: no Clerk code, no AG Grid Enterprise code'
      : 'oss bundle: no Clerk code'
  );
}

main();
