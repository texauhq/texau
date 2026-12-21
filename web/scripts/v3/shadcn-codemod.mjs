import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { repoRoot, sourceFiles } from './count-colours.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const GLOBALS = join(here, '../../packages/design-system/styles/globals.css');

export const ROLE = {
  foreground: 'foreground',
  'muted-foreground': 'muted-foreground',
  primary: 'primary',
  'primary-foreground': 'primary-foreground',
  background: 'background',
  card: 'card',
  accent: 'accent',
  border: 'border',
  input: 'input',
  destructive: 'destructive',
  ivory: 'muted',
  tint: 'accent',
  'line-1': 'border',
  'line-2': 'border',
  'line-3': 'input',
  run: 'primary',
  'run-bg': 'muted',
  'run-ink': 'foreground',
  'primary-hover': 'primary/90',
  ok: 'success',
  'ok-bg': 'success/10',
  err: 'destructive',
  'err-bg': 'destructive/10',
  warn: 'warning',
  'warn-bg': 'warning/10',
  ink: 'primary',
  'ink-foreground': 'primary-foreground',
};

// A surface or border colour used as text is unreadable.
export const TEXT_ROLE = {
  'line-1': 'muted-foreground',
  'line-2': 'muted-foreground',
  'line-3': 'muted-foreground',
  ivory: 'accent-foreground',
  tint: 'accent-foreground',
  'run-bg': 'foreground',
  'ok-bg': 'success',
  'err-bg': 'destructive',
  'warn-bg': 'warning',
  input: 'muted-foreground',
};

// Colour names that end in a hex literal in globals.css.
export const MANUAL = {
  'text-title': 'foreground',
  'text-body': 'foreground',
  'text-muted': 'muted-foreground',
  'text-subtle': 'muted-foreground',
  'text-error': 'destructive',
  'text-warning': 'warning',
  'text-success': 'success',
  'border-default': 'border',
  'bg-subtle': 'muted',
  'bg-muted': 'muted',
  'bg-error-subtle': 'destructive/10',
  'bg-warning-subtle': 'warning/10',
  'bg-success-subtle': 'success/10',
  'token-hex-0f973d': 'success',
  'token-hex-00a67e': 'success',
  'token-hex-e8f9f3': 'success/10',
  'token-hex-f56630': 'warning',
  'token-hex-523300': 'warning',
  'token-hex-865503': 'warning',
  'token-hex-ab3cd9': 'primary',
};

const PREFIXES = 'bg|text|border(?:-[xytrblse])?|fill|stroke|ring|divide|outline|from|via|to';
const TEXT_PREFIXES = new Set(['text', 'fill', 'stroke']);
const LEGACY = /^(token-|text-|bg-|border-)[\w-]+$/;
const CLASS_RE = new RegExp(
  `(?<![\\w-])(${PREFIXES})-([\\w-]+)(\\/(?:\\d+|\\[[^\\]]+\\]))?(?![\\w/-])`,
  'g'
);

function blocks(css, selector) {
  const re = new RegExp(
    `(?:^|\\n)\\s*${selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*\\{([^}]*)\\}`,
    'g'
  );
  const vars = {};
  for (const m of css.matchAll(re)) {
    for (const d of m[1].matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) {
      vars[d[1]] = d[2].trim();
    }
  }
  return vars;
}

// Follows --color-<name> through var() chains. Returns { key, pct } where key is a ROLE key.
function resolveKey(css, colorName) {
  const theme = blocks(css, '@theme inline');
  const v3 = blocks(css, 'html.v3');
  const root = blocks(css, ':root');
  const lookup = (v) => v3[v] ?? root[v];
  const walk = (value, depth) => {
    if (depth > 12) return null;
    const mix = value.match(
      /^color-mix\(\s*in srgb\s*,\s*var\((--[\w-]+)\)\s+(\d+)%\s*,\s*transparent\s*\)$/
    );
    if (mix) {
      const inner = walkVar(mix[1], depth + 1);
      return inner && { key: inner.key, pct: mix[2] };
    }
    const v = value.match(/^var\((--[\w-]+)\)$/);
    return v ? walkVar(v[1], depth + 1) : null;
  };
  const walkVar = (name, depth) => {
    const bare = name.slice(2);
    if (bare in ROLE) return { key: bare };
    const value = lookup(name);
    return value === undefined ? null : walk(value, depth);
  };
  const start = theme[`--color-${colorName}`];
  return start === undefined ? null : walk(start, 0);
}

export function resolveRole(css, colorName) {
  const r = resolveKey(css, colorName);
  if (!r) return null;
  const base = ROLE[r.key].split('/')[0];
  return r.pct ? `${base}/${r.pct}` : ROLE[r.key];
}

const LITERAL = /'[^'\n]*'|"[^"\n]*"|`[^`]*`/g;
const HOVER_SEG = /(?:group-)?hover:/;
const UTIL = /^((?:[^\s]*:)?!?)(bg|text|border)(-[xytrblse])?-([\w-]+)$/;
const NEUTRAL = new Set(['white', 'black', 'transparent', 'current', 'inherit']);

// A hover that equals its base class does nothing. Give it a visible shift.
export function fixHovers(src) {
  let count = 0;
  const out = src.replace(LITERAL, (lit) =>
    lit.replace(/[^\s'"`]+/g, (tok) => {
      const seg = tok.match(HOVER_SEG);
      if (!seg || tok.includes('/')) return tok;
      const base = tok.replace(HOVER_SEG, '');
      if (!lit.split(/[\s'"`]+/).includes(base)) return tok;
      const m = tok.match(UTIL);
      if (!m) return tok;
      const [, variants, util, side, colour] = m;
      let next;
      if (util === 'border') {
        if (colour !== 'border') return tok;
        next = `${variants}border${side ?? ''}-input`;
      } else if (NEUTRAL.has(colour)) {
        return tok;
      } else if (util === 'text' || ['muted', 'accent', 'border'].includes(colour)) {
        next = `${variants}${util}-${colour}/80`;
      } else {
        next = `${variants}${util}-${colour}/90`;
      }
      count += 1;
      return next;
    })
  );
  return { out, count };
}

export function rewriteClasses(src, map, textMap = TEXT_ROLE) {
  const unmapped = [];
  let count = 0;
  const out = src.replace(CLASS_RE, (match, prefix, name, suffix = '') => {
    let role = TEXT_PREFIXES.has(prefix) ? (textMap[name] ?? map[name]) : map[name];
    if (role === undefined) {
      if (LEGACY.test(name)) unmapped.push(match);
      return match;
    }
    if (TEXT_PREFIXES.has(prefix) && textMap[name] === undefined) role = role.split('/')[0];
    if (suffix) role = role.split('/')[0] + suffix;
    count += 1;
    return `${prefix}-${role}`;
  });
  const h = fixHovers(out);
  return { out: h.out, unmapped, count, hovers: h.count };
}

// bg-white becomes a card on bordered boxes, the page colour elsewhere.
export function rewriteWhite(classes) {
  let out = classes;
  if (/\bbg-white\b/.test(out)) {
    const card = /\bborder\b/.test(out) && /\brounded/.test(out);
    out = out.replace(/\bbg-white\b/g, card ? 'bg-card' : 'bg-background');
  }
  if (/(^|[\s'"`:])bg-primary\b/.test(out)) out = out.replace(/\btext-white\b/g, 'text-primary-foreground');
  return out;
}

// Tailwind's default type scale, in px. An equal distance rounds up
// (13 → sm, 15 → base, 22 → 2xl, 27 → 3xl).
const TYPE_STEPS = [
  [12, 'xs'],
  [14, 'sm'],
  [16, 'base'],
  [18, 'lg'],
  [20, 'xl'],
  [24, '2xl'],
  [30, '3xl'],
  [36, '4xl'],
  [48, '5xl'],
  [60, '6xl'],
  [72, '7xl'],
  [96, '8xl'],
  [128, '9xl'],
];
const NAMED_TYPE_PX = { '2xs': 10, 13: 13, 21: 21, 27: 27 };
const DOCUMENTED_PX = new Set([9, 10, 11, 12, 13, 14, 15, 16, 18, 20, 22, 28]);

function nearestType(px) {
  let best = TYPE_STEPS[0];
  let bestD = Math.abs(px - best[0]);
  for (const step of TYPE_STEPS) {
    const d = Math.abs(px - step[0]);
    if (d < bestD || (d === bestD && step[0] > best[0])) {
      best = step;
      bestD = d;
    }
  }
  return `text-${best[1]}`;
}

function toPx(n, unit) {
  const px = unit === 'rem' ? Number(n) * 16 : Number(n);
  return Math.round(px * 1000) / 1000;
}

// Custom steps and arbitrary px/rem sizes become the nearest Tailwind step.
// Variant prefixes (md:, hover:) stay put. leading-* is not a text size.
export function rewriteType(src, onHit) {
  const note = (offset, from, to, px, documented) => {
    if (!onHit) return;
    onHit(from, to, px, src.slice(0, offset).split('\n').length, documented);
  };
  return src
    .replace(/(?<![\w-])text-\[(\d*\.?\d+)(px|rem)\]/g, (m, n, unit, offset) => {
      const px = toPx(n, unit);
      const to = nearestType(px);
      note(offset, m, to, px, DOCUMENTED_PX.has(px));
      return to;
    })
    .replace(/(?<![\w-])text-(13|21|27|2xs)\b/g, (m, name, offset) => {
      const px = NAMED_TYPE_PX[name];
      const to = nearestType(px);
      note(offset, m, to, px, true);
      return to;
    });
}

function rewriteTypeFiles(files) {
  const counts = new Map();
  const odd = [];
  const results = [];
  let total = 0;
  for (const f of files) {
    if (/\.(stories|test)\.tsx?$/.test(f)) continue;
    const src = readFileSync(f, 'utf8');
    const rel = relative(process.cwd(), f);
    const out = rewriteType(src, (from, to, px, line, documented) => {
      const key = `${from} -> ${to}`;
      counts.set(key, (counts.get(key) ?? 0) + 1);
      total += 1;
      if (!documented) odd.push(`${rel}:${line} ${from} (${px}px) -> ${to}`);
    });
    if (out !== src) results.push([f, out]);
  }
  for (const [f, out] of results) writeFileSync(f, out);
  for (const [key, n] of [...counts.entries()].sort((a, b) => b[1] - a[1])) {
    console.log(`${n}\t${key}`);
  }
  console.log(`rewrote ${total} sizes in ${results.length} files`);
  if (odd.length) {
    console.log('odd sizes:');
    for (const line of odd) console.log(line);
  }
}

// Numbered palette steps that have no CSS. Map to the status roles with tints.
const STATUS = { success: 'success', warning: 'warning', error: 'destructive', primary: 'primary' };
const TINT = { 50: '/10', 100: '/15', 200: '/25', 300: '/40', 400: '/60', 500: '', 600: '', 700: '', 800: '', 900: '' };
export function rewritePalette(src) {
  return src
    .replace(/\b(bg|text|border|ring|from|to|via|fill|stroke)-(success|warning|error|primary)-(\d{2,3})(\/\d+)?\b/g, (m, util, name, step, op) => {
      const role = STATUS[name];
      if (util === 'text' && Number(step) <= 100) return name === 'primary' ? 'text-primary-foreground' : `text-${role}${TINT[step]}`;
      const tint = op ?? (util === 'text' || util === 'fill' || util === 'stroke' ? '' : TINT[step]);
      return `${util}-${role}${tint}`;
    })
    .replace(/\btext-title\b(?!-)/g, 'text-foreground')
    .replace(/\btext-body\b(?!-)/g, 'text-foreground')
    .replace(/\btext-error\b(?!-)/g, 'text-destructive')
    .replace(/\btext-subtle\b(?!-)/g, 'text-muted-foreground');
}

function legacyMaps(css, files) {
  const names = new Set();
  for (const f of files) {
    for (const m of readFileSync(f, 'utf8').matchAll(CLASS_RE)) {
      if (LEGACY.test(m[2])) names.add(m[2]);
    }
  }
  const map = {};
  const textMap = { ...TEXT_ROLE };
  for (const n of names) {
    const r = resolveKey(css, n);
    if (r) {
      map[n] = resolveRole(css, n);
      if (!r.pct && TEXT_ROLE[r.key]) textMap[n] = TEXT_ROLE[r.key];
    } else if (MANUAL[n]) map[n] = MANUAL[n];
  }
  return { map, textMap };
}

function main(mode, dirs) {
  const files = sourceFiles(dirs.map((d) => join(process.cwd(), d))).filter((f) =>
    /\.tsx?$/.test(f)
  );
  if (mode === 'type') {
    rewriteTypeFiles(files);
    return;
  }
  const css = readFileSync(GLOBALS, 'utf8');
  const { map, textMap } =
    mode === 'legacy' ? legacyMaps(css, files) : { map: ROLE, textMap: TEXT_ROLE };
  const results = [];
  let bad = 0;
  let total = 0;
  for (const f of files) {
    if (/\.(stories|test)\.tsx?$/.test(f) || /(GoogleButton|TexAuLogo|TexAuLoader)\.tsx$/.test(f))
      continue;
    const src = readFileSync(f, 'utf8');
    const { out, unmapped, count, hovers } =
      mode === 'hovers'
        ? { ...fixHovers(src), unmapped: [], hovers: 0 }
        : mode === 'palette'
          ? { out: fixHovers(rewritePalette(src.replace(LITERAL, rewriteWhite))).out, unmapped: [], count: 0, hovers: 0 }
          : rewriteClasses(src, map, textMap);
    total += count + hovers;
    for (const u of unmapped) {
      const line = src.slice(0, src.indexOf(u)).split('\n').length;
      console.log(`unmapped ${u} at ${relative(process.cwd(), f)}:${line}`);
      bad += 1;
    }
    if (out !== src) results.push([f, out]);
  }
  if (bad) process.exit(1);
  for (const [f, out] of results) writeFileSync(f, out);
  console.log(`rewrote ${total} classes in ${results.length} files`);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  const [mode, ...dirs] = process.argv.slice(2);
  if (!['legacy', 'roles', 'hovers', 'palette', 'type'].includes(mode) || !dirs.length) {
    console.error('usage: shadcn-codemod.mjs <legacy|roles|hovers|palette|type> <dir...>');
    process.exit(2);
  }
  main(mode, dirs);
}
