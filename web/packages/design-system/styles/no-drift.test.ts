import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';

const webRoot = join(__dirname, '../../..');
const ROOTS = ['apps/app', 'packages/design-system', 'packages/auth', 'packages/observability'];
const SKIP_DIRS = new Set(['node_modules', '.next']);

function files(dir: string, exts: string[]): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name);
    if (e.isDirectory()) return SKIP_DIRS.has(e.name) ? [] : files(p, exts);
    if (!exts.some((x) => e.name.endsWith(x))) return [];
    if (/\.(stories|test)\.tsx?$/.test(e.name)) return [];
    return [p];
  });
}

export function scan(pattern: RegExp, allow: string[] = [], exts = ['.ts', '.tsx']): string[] {
  const hits: string[] = [];
  for (const root of ROOTS) {
    for (const f of files(join(webRoot, root), exts)) {
      const rel = relative(webRoot, f);
      if (allow.some((a) => rel.includes(a))) continue;
      readFileSync(f, 'utf8')
        .split('\n')
        .forEach((line, i) => {
          if (pattern.test(line)) hits.push(`${rel}:${i + 1}`);
        });
    }
  }
  return hits;
}

describe('no drift from shadcn', () => {
  it('uses no legacy colour classes', () => {
    expect(
      scan(
        /\b(bg|text|border(?:-[xytrblse])?|fill|stroke|ring|divide|outline|from|via|to)-(token-|text-|bg-|border-)[\w-]+/
      )
    ).toEqual([]);
  });

  it('uses no v3 role classes', () => {
    expect(
      scan(
        /\b(bg|text|border(?:-[xytrblse])?|fill|stroke|ring|divide|outline|from|via|to)-(ivory|tint|line-[123]|run(-bg|-ink)?|ok(-bg)?|err(-bg)?|warn(-bg)?|ink(-foreground)?|primary-hover)\b/
      )
    ).toEqual([]);
  });

  it('does not reference retired CSS variables', () => {
    expect(
      scan(
        /var\(--(token-|line-|run|ok\b|ok-bg|err\b|err-bg|warn\b|warn-bg|ivory|tint|ink|col-|ai-|shadow-pop|shadow-dialog|focus\b|text-|bg-|border-)/,
        ['styles/globals.css'],
        ['.ts', '.tsx', '.css']
      )
    ).toEqual([]);
  });

  it('has no html.v3 selectors outside globals.css', () => {
    expect(scan(/html\.v3/, ['styles/globals.css'], ['.ts', '.tsx', '.css'])).toEqual([]);
  });

  it('every var() used is defined in globals.css', () => {
    const css = readFileSync(join(webRoot, 'packages/design-system/styles/globals.css'), 'utf8');
    const defined = new Set([...css.matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]));
    const colorKey = (n: string) => n.startsWith('--color-');
    const allowed = /^--(radix-|rnf-|ag-|sidebar-width|tw-|spacing|font-weight-)/;
    const missing = new Set<string>();
    for (const root of ROOTS) {
      for (const f of files(join(webRoot, root), ['.ts', '.tsx', '.css'])) {
        if (f.endsWith('styles/globals.css')) continue;
        for (const m of readFileSync(f, 'utf8').matchAll(/var\((--[\w-]+)/g)) {
          const n = m[1];
          if (!defined.has(n) && !allowed.test(n) && !colorKey(n)) missing.add(`${n} (${relative(webRoot, f)})`);
        }
      }
    }
    expect([...missing].sort()).toEqual([]);
  });

  const BRAND = ['GoogleButton', 'TexAuLogo', 'TexAuLoader', '(authenticated)/components/sidebar.tsx'];
  it('uses no arbitrary hex colours', () => {
    expect([
      ...scan(/-\[#[0-9a-fA-F]+\]/, BRAND),
      ...scan(/['"]#[0-9a-fA-F]{6}['"]/, BRAND),
    ]).toEqual([]);
  });
  it('uses no bg-white', () => {
    expect(scan(/\bbg-white\b/)).toEqual([]);
  });
  it('uses no AI gradient utilities', () => {
    expect(scan(/ai-gradient|shadow-ai-glow|border-ai-animated/, [], ['.ts', '.tsx', '.css'])).toEqual([]);
  });
  it('uses no error or teal colour class with no utility', () => {
    expect(scan(/\b(bg|text|border|ring)-(error|teal)(\/|\b(?!-))/)).toEqual([]);
  });
  it('uses no ring-offset-white or from/via-white', () => {
    expect(scan(/\bring-offset-white\b|(?<![\w-])(from|via|to)-white\b/)).toEqual([]);
  });
  it('uses no hsl(var())', () => {
    expect(scan(/hsl\(\s*var\(/, [], ['.ts', '.tsx', '.css'])).toEqual([]);
  });
  it('uses only the Tailwind type scale', () => {
    expect(scan(/text-\[[0-9.]+(px|rem)\]|\btext-(13|21|27|2xs)\b/)).toEqual([]);
  });
  it('uses no numbered palette or text-title classes with no utility', () => {
    expect(
      scan(/\b(bg|text|border|ring|from|to|via|fill|stroke)-(success|warning|error|primary)-\d{2,3}\b|\btext-(title|body|error|subtle)\b(?!-)/)
    ).toEqual([]);
  });

  it('Button callers set no colour override', () => {
    expect(
      scan(
        /<Button[^>]*className=["'{][^>]*\b(bg|text|border)-(foreground|primary|secondary|muted|accent|card|background|popover|destructive|success|warning|white|black|input|ring)\b/
      )
    ).toEqual([]);
  });
  it('Button uses only stock variants', () => {
    expect(scan(/<Button[^>]*variant=\{?["'](primary|black)["']/)).toEqual([]);
  });
  it('builds no overlays outside the design system', () => {
    const ALLOW = [
      'authenticated)/components/AuthGuard.tsx', // full-screen auth loaders, not dialogs
      'authenticated)/landing/page.tsx', // full-screen redirect loader
      'onboarding/tutorial/page.tsx', // full-page tutorial screen and decorative backdrop, not a dialog
      'onboarding/tutorial/[templateId]/page.tsx', // full-page tutorial screen and decorative backdrop
      'workbooks/page.tsx', // tour Skip button portaled above driver.js (z-index 1e9)
      'workbooks/[workbookId]/layout.tsx', // tour Skip button portaled above driver.js
      'providers/ReduxProvider.tsx', // full-screen boot loader and fatal error screen
      'providers/components/NoWorkspaceError.tsx', // full-screen error page
      'packages/design-system/components/ui/', // the Dialog, Sheet and Popover primitives live here
    ];
    expect(scan(/fixed inset-0|createPortal/, ALLOW)).toEqual([]);
  });
});
