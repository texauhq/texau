import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, extname, join, relative } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));

export const repoRoot = join(here, '../..');
export const baselinePath = join(here, 'colour-baseline.json');

const SOURCE_EXT = new Set([
  '.ts',
  '.tsx',
  '.js',
  '.jsx',
  '.mjs',
  '.cjs',
  '.css',
  '.mdx',
]);

const SKIP_DIRS = new Set([
  'node_modules',
  'dist',
  '.next',
  '.turbo',
  'coverage',
  '.git',
  '.react-email',
  'storybook-static',
  '.cache',
  'out',
  'build',
]);

const PALETTE =
  /\b(bg|text|border|ring|fill|stroke|from|to|via)-(gray|slate|zinc|neutral|blue|indigo|violet|purple|red|green|yellow|amber|orange)-\d{2,3}\b/g;

const HEX = /-\[#[0-9a-fA-F]{3,8}\]/g;

export function sourceFiles(roots) {
  const files = [];
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      if (entry.isDirectory()) {
        if (SKIP_DIRS.has(entry.name)) continue;
        walk(join(dir, entry.name));
        continue;
      }
      if (!SOURCE_EXT.has(extname(entry.name))) continue;
      files.push(join(dir, entry.name));
    }
  };
  for (const root of roots) {
    if (!existsSync(root)) continue;
    if (statSync(root).isFile()) files.push(root);
    else walk(root);
  }
  return files;
}

export function collectMatches(text) {
  const palette = text.match(PALETTE) ?? [];
  const hex = text.match(HEX) ?? [];
  return { palette, hex };
}

export function countRoots(roots) {
  const byClass = new Map();
  const byDir = new Map();
  let paletteCount = 0;
  let hexCount = 0;
  for (const file of sourceFiles(roots)) {
    const text = readFileSync(file, 'utf8');
    const { palette, hex } = collectMatches(text);
    if (palette.length === 0 && hex.length === 0) continue;
    const rel = relative(repoRoot, file);
    const dir = rel.split('/').slice(0, 3).join('/');
    byDir.set(dir, (byDir.get(dir) ?? 0) + palette.length + hex.length);
    for (const name of palette) {
      paletteCount += 1;
      byClass.set(name, (byClass.get(name) ?? 0) + 1);
    }
    for (const name of hex) {
      hexCount += 1;
      byClass.set(name, (byClass.get(name) ?? 0) + 1);
    }
  }
  return {
    total: paletteCount + hexCount,
    paletteCount,
    hexCount,
    byClass,
    byDir,
  };
}

function defaultRoots() {
  return [join(repoRoot, 'apps'), join(repoRoot, 'packages')];
}

function printRanked(byClass, limit) {
  const ranked = [...byClass.entries()].sort(
    (a, b) => b[1] - a[1] || a[0].localeCompare(b[0])
  );
  for (const [name, count] of ranked.slice(0, limit)) {
    console.log(`${count}\t${name}`);
  }
}

function main() {
  const args = process.argv.slice(2);
  let top = 0;
  let byDir = false;
  const roots = [];
  for (let i = 0; i < args.length; i += 1) {
    const arg = args[i];
    if (arg === '--top') {
      top = Number(args[i + 1] ?? '100');
      i += 1;
      continue;
    }
    if (arg === '--by-dir') {
      byDir = true;
      continue;
    }
    roots.push(join(repoRoot, arg));
  }
  const result = countRoots(roots.length > 0 ? roots : defaultRoots());
  if (top > 0) {
    printRanked(result.byClass, top);
    console.log(
      `total\t${result.total}\tpalette\t${result.paletteCount}\thex\t${result.hexCount}`
    );
  }
  if (byDir) {
    const ranked = [...result.byDir.entries()].sort((a, b) => b[1] - a[1]);
    for (const [dir, count] of ranked) console.log(`${count}\t${dir}`);
  }
  if (top > 0 || byDir) return;

  console.log(result.total);
  if (!existsSync(baselinePath)) {
    console.error('colour-baseline.json is missing');
    process.exit(1);
  }
  const baseline = JSON.parse(readFileSync(baselinePath, 'utf8'));
  if (result.total > baseline.count) {
    console.error(
      `colour ratchet: ${result.total} hard-coded colour classes, baseline ${baseline.count}`
    );
    process.exit(1);
  }
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  main();
}
