import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, it } from 'vitest';

const stylesDir = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(join(stylesDir, 'globals.css'), 'utf8');
const layout = readFileSync(
  join(stylesDir, '../../../apps/app/app/layout.tsx'),
  'utf8'
);
const gridCss = readFileSync(
  join(stylesDir, '../components/ui/AGDataGrid/ag-grid-theme.css'),
  'utf8'
);

function extractBlock(source: string, selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const start = new RegExp(`^\\s*${escaped}\\s*\\{`, 'm').exec(source);
  if (!start) return '';
  const open = start.index + start[0].length - 1;
  let depth = 0;
  for (let i = open; i < source.length; i++) {
    if (source[i] === '{') depth += 1;
    else if (source[i] === '}') {
      depth -= 1;
      if (depth === 0) return source.slice(open + 1, i);
    }
  }
  return '';
}

function parseVars(block: string): Record<string, string> {
  const withoutComments = block.replace(/\/\*[\s\S]*?\*\//g, '');
  const vars: Record<string, string> = {};
  for (const match of withoutComments.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) {
    vars[match[1]] = match[2].trim();
  }
  return vars;
}

// Website brand values for :root. .dark keeps the shadcn roles in specDark.
const brandRoot: Record<string, string> = {
  '--primary': '#5B2BD6',
  '--primary-foreground': '#FFFFFF',
  '--ring': '#5B2BD6',
  '--foreground': '#231942',
  '--card-foreground': '#231942',
  '--popover-foreground': '#231942',
  '--border': 'color-mix(in srgb, #231942 12%, transparent)',
  '--input': '#857D8D',
  '--muted-foreground': '#5A5270',
  '--sidebar': '#FBF5E9',
  '--primary-hover': '#43199E',
  '--rule-strong': 'color-mix(in srgb, #231942 24%, transparent)',
  '--paper': '#FBF5E9',
  '--paper-2': '#F4ECDB',
  '--duration-fast': '120ms',
  '--duration-base': '200ms',
  '--duration-slow': '360ms',
  '--ease-soft': 'cubic-bezier(0.2,0.7,0.2,1)',
};
const softColours: Record<string, string> = {
  '--soft-yellow': '#F0D780',
  '--soft-pink': '#E6A5B8',
  '--soft-blue': '#8FB3E3',
  '--soft-mint': '#A8D4C0',
  '--soft-lavender': '#C4B0E0',
  '--soft-grape': '#A890DD',
};
const statusPairs: Record<string, readonly [string, string]> = {
  success: ['#0A563B', '#DDF5E8'],
  warning: ['#734700', '#FFF0CC'],
  destructive: ['#8C2143', '#FDE6EC'],
  running: ['#43199E', '#EEE8FF'],
  info: ['#084F5C', '#DDF1F4'],
};
const specDark: Record<string, string> = {
  '--background': 'oklch(0.145 0 0)',
  '--foreground': 'oklch(0.985 0 0)',
  '--card': 'oklch(0.205 0 0)',
  '--card-foreground': 'oklch(0.985 0 0)',
  '--popover': 'oklch(0.205 0 0)',
  '--popover-foreground': 'oklch(0.985 0 0)',
  '--primary': 'oklch(0.922 0 0)',
  '--primary-foreground': 'oklch(0.205 0 0)',
  '--secondary': 'oklch(0.269 0 0)',
  '--secondary-foreground': 'oklch(0.985 0 0)',
  '--muted': 'oklch(0.269 0 0)',
  '--muted-foreground': 'oklch(0.708 0 0)',
  '--accent': 'oklch(0.269 0 0)',
  '--accent-foreground': 'oklch(0.985 0 0)',
  '--destructive': 'oklch(0.704 0.191 22.216)',
  '--border': 'oklch(1 0 0 / 10%)',
  '--input': 'oklch(1 0 0 / 15%)',
  '--ring': 'oklch(0.556 0 0)',
  '--sidebar': 'oklch(0.205 0 0)',
  '--sidebar-foreground': 'oklch(0.985 0 0)',
  '--sidebar-primary': 'oklch(0.488 0.243 264.376)',
  '--sidebar-primary-foreground': 'oklch(0.985 0 0)',
  '--sidebar-accent': 'oklch(0.269 0 0)',
  '--sidebar-accent-foreground': 'oklch(0.985 0 0)',
  '--sidebar-border': 'oklch(1 0 0 / 10%)',
  '--sidebar-ring': 'oklch(0.556 0 0)',
  '--success': 'oklch(0.696 0.17 162.48)',
  '--warning': 'oklch(0.769 0.188 70.08)',
};
const root = parseVars(extractBlock(css, ':root'));
const dark = parseVars(extractBlock(css, '.dark'));
const theme = extractBlock(css, '@theme inline');

it(':root holds the website brand values', () => {
  for (const [name, value] of Object.entries(brandRoot)) expect(root[name], name).toBe(value);
  for (const [name, value] of Object.entries(softColours)) expect(root[name], name).toBe(value);
  for (const [name, [ink, ground]] of Object.entries(statusPairs)) {
    expect(root[`--${name}`], name).toBe(ink);
    expect(root[`--${name}-soft`], `${name}-soft`).toBe(ground);
  }
});

function channel(byte: number): number {
  const unit = byte / 255;
  return unit <= 0.04045 ? unit / 12.92 : ((unit + 0.055) / 1.055) ** 2.4;
}

function contrast(foreground: string, ground: string): number {
  const luminance = (hex: string) => {
    const value = Number.parseInt(hex.slice(1), 16);
    const red = channel((value >> 16) & 255);
    const green = channel((value >> 8) & 255);
    const blue = channel(value & 255);
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  };
  const lighter = Math.max(luminance(foreground), luminance(ground));
  const darker = Math.min(luminance(foreground), luminance(ground));
  return (lighter + 0.05) / (darker + 0.05);
}

it('defines the six soft column colours and five status pairs', () => {
  expect(Object.keys(softColours)).toHaveLength(6);
  expect(Object.keys(statusPairs)).toHaveLength(5);
  const themeVars = parseVars(theme);
  for (const [name, value] of Object.entries(softColours)) {
    expect(root[name], name).toBe(value);
    expect(themeVars[`--color-${name.slice(2)}`], name).toBe(`var(${name})`);
    expect(dark[name], `${name} dark`).toBe(`color-mix(in srgb, ${value} 30%, var(--card))`);
  }
  for (const [name, [ink, ground]] of Object.entries(statusPairs)) {
    expect(root[`--${name}`], name).toBe(ink);
    expect(root[`--${name}-soft`], `${name}-soft`).toBe(ground);
    expect(themeVars[`--color-${name}`], name).toBe(`var(--${name})`);
    expect(themeVars[`--color-${name}-soft`], `${name}-soft`).toBe(`var(--${name}-soft)`);
  }
  // success, warning and destructive already have today's dark values.
  // The new status grounds copy the light hex, muted 30% onto the card.
  // The new status text stays light, like today's dark success (L 0.70+),
  // because a dark ink mixed onto the dark card is unreadable.
  for (const name of ['running', 'info'] as const) {
    const ground = statusPairs[name][1];
    const lightness = Number(/^oklch\(([0-9.]+) /.exec(dark[`--${name}`] ?? '')?.[1]);
    expect(lightness, name).toBeGreaterThanOrEqual(0.7);
    expect(dark[`--${name}-soft`], `${name}-soft`).toBe(
      `color-mix(in srgb, ${ground} 30%, var(--card))`
    );
  }
  for (const name of ['success', 'warning', 'destructive'] as const) {
    const ground = statusPairs[name][1];
    expect(dark[`--${name}-soft`], `${name}-soft`).toBe(
      `color-mix(in srgb, ${ground} 30%, var(--card))`
    );
  }
  expect(themeVars['--color-ink']).toBe('var(--foreground)');
  expect(themeVars['--color-paper']).toBe('var(--paper)');
  expect(themeVars['--color-paper-2']).toBe('var(--paper-2)');
  expect(themeVars['--color-primary-hover']).toBe('var(--primary-hover)');
  expect(themeVars['--color-rule-strong']).toBe('var(--rule-strong)');
});

it('status text on its soft ground is at least 4.5:1', () => {
  for (const [name, [ink, ground]] of Object.entries(statusPairs)) {
    expect(root[`--${name}`], name).toBe(ink);
    expect(root[`--${name}-soft`], `${name}-soft`).toBe(ground);
    expect(contrast(ink, ground), name).toBeGreaterThanOrEqual(4.5);
  }
});

it('keeps light text, field boundaries and focus indicators readable on white', () => {
  for (const token of ['--foreground', '--muted-foreground', '--primary']) {
    expect(contrast(root[token], '#FFFFFF'), token).toBeGreaterThanOrEqual(4.5);
  }
  for (const token of ['--input', '--ring']) {
    expect(contrast(root[token], '#FFFFFF'), token).toBeGreaterThanOrEqual(3);
  }
});

it('.dark holds the spec neutral values', () => {
  expect(Object.keys(specDark).length).toBeGreaterThan(25);
  for (const [name, value] of Object.entries(specDark)) expect(dark[name], name).toBe(value);
});

it('has no html.v3 selectors', () => {
  expect(css).not.toMatch(/html(\.v3|:not\(\.v3\))/);
});

it('every var() in globals.css is defined in the file', () => {
  const defined = new Set([...css.matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]));
  const missing = [...css.matchAll(/var\((--[\w-]+)/g)]
    .map((m) => m[1])
    .filter((n) => !defined.has(n) && !/^--(radix-|font-geist|tw-)/.test(n));
  expect([...new Set(missing)]).toEqual([]);
});

it('defines at most 60 custom properties outside @theme inline', () => {
  const outside = css.replace(/@theme inline \{[\s\S]*?\n\}\n/, '');
  const names = new Set([...outside.matchAll(/^\s*(--[\w-]+)\s*:/gm)].map((m) => m[1]));
  expect(names.size).toBeLessThanOrEqual(60);
});

it('every var() in @theme inline points at a defined property', () => {
  const defined = new Set([...css.matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]));
  for (const m of theme.matchAll(/var\((--[\w-]+)/g)) {
    expect(defined.has(m[1]) || m[1].startsWith('--radix-') || m[1].startsWith('--font-geist'), m[1]).toBe(true);
  }
});

it('radius is 0.625rem', () => {
  expect(root['--radius']).toBe('0.625rem');
});

it('grid header and cell borders use the border role', () => {
  expect(gridCss).toContain('.ag-texau-theme .ag-header');
  expect(gridCss).toContain('var(--muted)');
  expect(gridCss).toContain('var(--border)');
});

it('grid cells use equal-width digits', () => {
  expect(gridCss).toMatch(/\.ag-texau-theme \.ag-cell \{[^}]*font-variant-numeric: tabular-nums/);
});

type GridEl = { tag: string; classes: Set<string>; lastChild: boolean };
type GridDecl = { prop: string; value: string; important: boolean };
type GridRule = { selector: string; decls: GridDecl[]; order: number };

function splitSelectors(prelude: string): string[] {
  const out: string[] = [];
  let current = '';
  let depth = 0;
  for (const ch of prelude) {
    if (ch === '(') depth += 1;
    else if (ch === ')') depth -= 1;
    if (ch === ',' && depth === 0) {
      if (current.trim()) out.push(current.trim());
      current = '';
    } else {
      current += ch;
    }
  }
  if (current.trim()) out.push(current.trim());
  return out;
}

function parseTopLevelRules(source: string): GridRule[] {
  const clean = source.replace(/\/\*[\s\S]*?\*\//g, '');
  const rules: GridRule[] = [];
  let depth = 0;
  let cursor = 0;
  let bodyStart = 0;
  let prelude = '';
  let order = 0;
  for (let i = 0; i < clean.length; i++) {
    const ch = clean[i];
    if (ch === '{') {
      if (depth === 0) {
        prelude = clean.slice(cursor, i);
        bodyStart = i + 1;
      }
      depth += 1;
    } else if (ch === '}') {
      depth -= 1;
      if (depth === 0) {
        const preludeTrim = prelude.trim();
        if (preludeTrim && !preludeTrim.startsWith('@')) {
          const body = clean.slice(bodyStart, i);
          const decls = parseGridDecls(body);
          for (const selector of splitSelectors(preludeTrim)) {
            rules.push({ selector, decls, order });
            order += 1;
          }
        }
        cursor = i + 1;
      }
    }
  }
  return rules;
}

function parseGridDecls(body: string): GridDecl[] {
  const decls: GridDecl[] = [];
  for (const part of body.split(';')) {
    const colon = part.indexOf(':');
    if (colon === -1) continue;
    const prop = part.slice(0, colon).trim();
    if (!prop || prop.startsWith('@') || /[{}]/.test(prop)) continue;
    let value = part.slice(colon + 1).trim();
    const important = /!important\s*$/.test(value);
    if (important) value = value.replace(/!important\s*$/, '').trim();
    decls.push({ prop, value, important });
  }
  return decls;
}

function parseCompound(part: string): {
  tag?: string;
  classes: string[];
  pseudos: string[];
  notClasses: string[];
} {
  const notClasses: string[] = [];
  const stripped = part.replace(/:not\(\.([A-Za-z0-9_-]+)\)/g, (_match, name: string) => {
    notClasses.push(name);
    return '';
  });
  const classes = [...stripped.matchAll(/\.([A-Za-z0-9_-]+)/g)].map((match) => match[1]);
  const pseudos = [...stripped.matchAll(/:([A-Za-z-]+)/g)].map((match) => match[1]);
  const tag = stripped.replace(/[.#:][A-Za-z0-9_-]+/g, '').trim();
  return { tag: tag || undefined, classes, pseudos, notClasses };
}

function compoundMatches(
  part: string,
  el: GridEl
): boolean {
  const compound = parseCompound(part);
  if (compound.tag && compound.tag !== el.tag) return false;
  if (compound.classes.some((name) => !el.classes.has(name))) return false;
  if (compound.notClasses.some((name) => el.classes.has(name))) return false;
  if (compound.pseudos.includes('last-child') && !el.lastChild) return false;
  return true;
}

function selectorMatches(selector: string, chain: GridEl[]): boolean {
  const parts = selector.trim().split(/\s+/).filter(Boolean);
  let idx = chain.length - 1;
  if (!compoundMatches(parts[parts.length - 1], chain[idx])) return false;
  idx -= 1;
  for (let p = parts.length - 2; p >= 0; p--) {
    let found = false;
    while (idx >= 0) {
      if (compoundMatches(parts[p], chain[idx])) {
        found = true;
        idx -= 1;
        break;
      }
      idx -= 1;
    }
    if (!found) return false;
  }
  return true;
}

function specificity(selector: string): [number, number, number] {
  const expanded = selector.replace(/:not\(([^)]+)\)/g, ' $1 ');
  const classes = expanded.match(/\.[A-Za-z0-9_-]+/g) ?? [];
  const pseudos = expanded.match(/:(?!:)[A-Za-z-]+/g) ?? [];
  const tags = expanded
    .replace(/[.#:][A-Za-z0-9_-]+/g, ' ')
    .split(/[^A-Za-z0-9_-]+/)
    .filter(Boolean);
  return [0, classes.length + pseudos.length, tags.length];
}

function colorIn(value: string): string | null {
  if (value === 'none' || value === '0') return 'none';
  const match = value.match(
    /#[0-9a-fA-F]{3,8}|var\(--[^)]+\)|rgba?\([^)]*\)|hsla?\([^)]*\)/
  );
  return match ? match[0] : null;
}

function sideColor(decl: GridDecl, side: 'top' | 'right' | 'bottom' | 'left'): string | null {
  if (decl.prop === `border-${side}-color` || decl.prop === `border-${side}`) {
    return colorIn(decl.value);
  }
  if (decl.prop === 'border' || decl.prop === 'border-color') return colorIn(decl.value);
  return null;
}

function cmpSpec(a: [number, number, number], b: [number, number, number]): number {
  for (let i = 0; i < 3; i++) {
    if (a[i] !== b[i]) return a[i] - b[i];
  }
  return 0;
}

const gridRules = parseTopLevelRules(gridCss);

function winningSide(
  chain: GridEl[],
  side: 'top' | 'right' | 'bottom' | 'left'
): string | undefined {
  let best: { color: string; important: boolean; spec: [number, number, number]; order: number } | null =
    null;
  for (const rule of gridRules) {
    if (!selectorMatches(rule.selector, chain)) continue;
    const spec = specificity(rule.selector);
    for (const decl of rule.decls) {
      const color = sideColor(decl, side);
      if (!color) continue;
      const cand = { color, important: decl.important, spec, order: rule.order };
      if (!best) {
        best = cand;
        continue;
      }
      if (cand.important !== best.important) {
        if (cand.important) best = cand;
        continue;
      }
      const specCmp = cmpSpec(cand.spec, best.spec);
      if (specCmp > 0 || (specCmp === 0 && cand.order > best.order)) best = cand;
    }
  }
  return best?.color;
}

function cellChain(classes: string[], lastChild: boolean, rowClasses: string[] = []): GridEl[] {
  return [
    { tag: 'div', classes: new Set(['ag-texau-theme']), lastChild: false },
    { tag: 'div', classes: new Set(rowClasses), lastChild: false },
    { tag: 'div', classes: new Set(classes), lastChild },
  ];
}

const blueCellStates: { name: string; classes: string[]; rowClasses?: string[] }[] = [
  { name: 'inline edit', classes: ['ag-cell', 'ag-cell-inline-editing'] },
  { name: 'range single cell', classes: ['ag-cell', 'ag-cell-range-single-cell'] },
  {
    name: 'row editing inline cell',
    classes: ['ag-cell', 'ag-cell-inline-editing'],
    rowClasses: ['ag-row', 'ag-row-editing'],
  },
  {
    name: 'row editing focused inline cell',
    classes: ['ag-cell', 'ag-cell-focus', 'ag-cell-inline-editing'],
    rowClasses: ['ag-row', 'ag-row-editing'],
  },
];

it('keeps a full ring border on edit and range cells', () => {
  for (const state of blueCellStates) {
    for (const lastChild of [false, true]) {
      const chain = cellChain(state.classes, lastChild, state.rowClasses);
      const where = lastChild ? `${state.name}, last cell` : state.name;
      for (const side of ['top', 'right', 'bottom', 'left'] as const) {
        expect(winningSide(chain, side), where).toBe('var(--ring)');
      }
    }
  }

  expect(winningSide(cellChain(['ag-cell'], false), 'right')).toBe('var(--border)');
  expect(winningSide(cellChain(['ag-cell'], true), 'right')).toBe('var(--border)');
  expect(
    winningSide(
      [
        { tag: 'div', classes: new Set(['ag-texau-theme']), lastChild: false },
        { tag: 'div', classes: new Set(['ag-row']), lastChild: false },
      ],
      'bottom'
    )
  ).toBe('var(--border)');
});

it('draws the selected cell with a 2px ring and no fill', () => {
  const focusSelectors = [
    '.ag-theme-quartz .ag-cell-focus',
    '.ag-theme-quartz-dark .ag-cell-focus',
    '.ag-texau-theme .ag-cell-focus',
  ];
  for (const selector of focusSelectors) {
    const rule = gridRules.find((entry) => entry.selector === selector);
    expect(rule, selector).toBeTruthy();
    const decl = (prop: string) => rule!.decls.find((entry) => entry.prop === prop);
    expect(decl('outline'), selector).toMatchObject({
      value: '2px solid var(--ring)',
      important: true,
    });
    expect(decl('outline-offset'), selector).toMatchObject({
      value: '-2px',
      important: true,
    });
    expect(decl('border-color'), selector).toMatchObject({
      value: 'transparent',
      important: true,
    });
    expect(decl('background') ?? decl('background-color'), selector).toBeUndefined();
  }

  const selected = [
    cellChain(['ag-cell', 'ag-cell-focus'], false),
    cellChain(['ag-cell', 'ag-cell-focus', 'ag-cell-range-single-cell'], false),
  ];
  for (const chain of selected) {
    for (const side of ['top', 'right', 'bottom', 'left'] as const) {
      expect(winningSide(chain, side)).not.toBe('var(--ring)');
    }
  }
});

it('grid cells are text-sm (14px) with tabular digits', () => {
  expect(gridCss).not.toMatch(/font-size:\s*13px/);
  expect(gridCss).toMatch(/\.ag-texau-theme \.ag-cell \{[^}]*font-size:\s*14px/);
  expect(gridCss).toMatch(
    /\.ag-theme-quartz \.ag-cell,[\s\S]*?\.ag-theme-quartz-dark \.ag-cell \{[^}]*font-variant-numeric: tabular-nums/
  );
  const theme = readFileSync(
    join(stylesDir, '../components/ui/AGDataGrid/texauTheme.ts'),
    'utf8'
  );
  expect(theme).toMatch(/fontSize:\s*14/);
});

it('uses Geist for sans and mono', () => {
  expect(css).toMatch(/--font-sans:[^;]*--font-geist-sans/);
  expect(css).toMatch(/--font-mono:[^;]*--font-geist-mono/);
  expect(css).not.toMatch(/PP.?Mori|JetBrains/);
  expect(layout).not.toMatch(/PP.?Mori|JetBrains/);
});

it('cards use the 12px (lg) radius', () => {
  const card = readFileSync(join(stylesDir, '../components/ui/card.tsx'), 'utf8');
  expect(card).toContain('rounded-lg');
});

const hexFree = (path: string) => {
  const text = readFileSync(join(stylesDir, path), 'utf8');
  return [...text.matchAll(/#[0-9a-fA-F]{3,8}\b/g)].map((m) => m[0]).filter((h) => !['#fff', '#ffffff', '#000', '#000000'].includes(h.toLowerCase()));
};

it('grid theme has no rgba() colours except the two black shadows', () => {
  const css = readFileSync(join(stylesDir, '../components/ui/AGDataGrid/ag-grid-theme.css'), 'utf8');
  const hits = [...css.matchAll(/rgba?\(\s*\d[^)]*\)/g)].map((m) => m[0]).filter((c) => !/^rgba\(0, 0, 0,/.test(c));
  expect(hits).toEqual([]);
});

it('grid theme, settings grid and tour have no hex colours', () => {
  expect(hexFree('../components/ui/AGDataGrid/ag-grid-theme.css')).toEqual([]);
  expect(hexFree('../../../apps/app/app/(authenticated)/settings/settings-grid.css')).toEqual([]);
  expect(hexFree('../../../apps/app/app/(authenticated)/workbooks/hooks/tour.css')).toEqual([]);
});

it('grid focus, edit and range borders use var(--ring)', () => {
  const grid = readFileSync(join(stylesDir, '../components/ui/AGDataGrid/ag-grid-theme.css'), 'utf8');
  expect(grid).toMatch(/ag-cell-focus[^}]*var\(--ring\)/);
});

it('row hover is ink at 4% and selection is primary at 6%', () => {
  const table = readFileSync(
    join(
      stylesDir,
      '../../../apps/app/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/AGDataTable.tsx'
    ),
    'utf8'
  );
  expect(table).toMatch(
    /texauGridTheme\.withParams\(\{[\s\S]*rowHoverColor:\s*'color-mix\(in srgb, var\(--color-ink\) 4%, transparent\)'[\s\S]*selectedRowBackgroundColor:\s*'color-mix\(in srgb, var\(--primary\) 6%, transparent\)'/
  );
});
