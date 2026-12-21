import { describe, expect, it } from 'vitest';
import { MANUAL, ROLE, fixHovers, resolveRole, rewriteClasses, rewriteType, rewriteWhite } from './shadcn-codemod.mjs';

const css = `
@theme inline {
  --color-token-gray-600: var(--token-gray-600);
  --color-token-red-50: var(--token-red-50);
  --color-token-red-300: var(--token-red-300);
  --color-token-hex-aaaaaa: var(--token-hex-aaaaaa);
  --color-text-title: var(--text-title);
}
:root {
  --token-gray-600: #666666;
  --token-hex-aaaaaa: #aaaaaa;
  --text-title: #101928;
}
html.v3 {
  --token-gray-600: var(--muted-foreground);
  --token-red-50: var(--err-bg);
  --token-red-300: color-mix(in srgb, var(--err) 24%, transparent);
}
`;
const map = {
  'token-gray-600': resolveRole(css, 'token-gray-600'),
  'token-red-50': resolveRole(css, 'token-red-50'),
  'token-red-300': resolveRole(css, 'token-red-300'),
  ...ROLE,
  ...MANUAL,
};

describe('shadcn codemod', () => {
  it('resolves a var chain through html.v3', () => {
    expect(resolveRole(css, 'token-gray-600')).toBe('muted-foreground');
  });
  it('resolves a color-mix to role/N', () => {
    expect(resolveRole(css, 'token-red-300')).toBe('destructive/24');
  });
  it('returns null for a hex chain', () => {
    expect(resolveRole(css, 'token-hex-aaaaaa')).toBeNull();
  });
  it('keeps variants and lets an existing opacity win', () => {
    expect(rewriteClasses('hover:text-token-gray-600 bg-token-red-50/50', map).out).toBe(
      'hover:text-muted-foreground bg-destructive/50'
    );
  });
  it('maps role classes', () => {
    expect(rewriteClasses('bg-err-bg', map).out).toBe('bg-destructive/10');
  });
  it('uses TEXT_ROLE for text prefixes', () => {
    expect(rewriteClasses('text-line-3 border-line-3', map).out).toBe(
      'text-muted-foreground border-input'
    );
  });
  it('drops the color-mix opacity for text', () => {
    expect(rewriteClasses('text-token-red-300', map).out).toBe('text-destructive');
  });
  it('maps the manual hex classes', () => {
    expect(rewriteClasses('text-text-title bg-token-hex-0f973d', map).out).toBe(
      'text-foreground bg-success'
    );
  });
  it('reports an unmapped hex class and leaves it alone', () => {
    const r = rewriteClasses('bg-token-hex-aaaaaa', map);
    expect(r.out).toBe('bg-token-hex-aaaaaa');
    expect(r.unmapped).toEqual(['bg-token-hex-aaaaaa']);
  });
  it('rewrites side-specific borders', () => {
    expect(rewriteClasses('border-b-token-gray-600 data-[state=active]:border-t-token-gray-600', map).out).toBe(
      'border-b-muted-foreground data-[state=active]:border-t-muted-foreground'
    );
  });
  it('gives a collapsed solid hover /90', () => {
    expect(fixHovers('"bg-primary hover:bg-primary"').out).toBe('"bg-primary hover:bg-primary/90"');
    expect(fixHovers('"bg-primary group-hover:bg-primary"').out).toBe(
      '"bg-primary group-hover:bg-primary/90"'
    );
  });
  it('gives collapsed muted, accent, border and text hovers /80', () => {
    expect(fixHovers("'bg-muted hover:bg-muted'").out).toBe("'bg-muted hover:bg-muted/80'");
    expect(fixHovers("'bg-accent hover:bg-accent'").out).toBe("'bg-accent hover:bg-accent/80'");
    expect(fixHovers("'bg-border hover:bg-border'").out).toBe("'bg-border hover:bg-border/80'");
    expect(fixHovers("'text-foreground hover:text-foreground'").out).toBe(
      "'text-foreground hover:text-foreground/80'"
    );
  });
  it('moves a collapsed border hover to input', () => {
    expect(fixHovers('"border-border hover:border-border"').out).toBe(
      '"border-border hover:border-input"'
    );
  });
  it('leaves hovers with an opacity or a different class alone', () => {
    const a = '"bg-primary hover:bg-primary/90"';
    const b = '"bg-primary hover:bg-destructive"';
    expect(fixHovers(a).out).toBe(a);
    expect(fixHovers(b).out).toBe(b);
  });
  it('post-passes hovers that collapse during a rewrite', () => {
    expect(rewriteClasses('"bg-token-gray-600 hover:bg-token-gray-600"', map).out).toBe(
      '"bg-muted-foreground hover:bg-muted-foreground/90"'
    );
  });
  it('rewriteWhite maps bg-white and text-white', () => {
    expect(rewriteWhite('bg-white rounded-lg border')).toBe('bg-card rounded-lg border');
    expect(rewriteWhite('bg-white p-2')).toBe('bg-background p-2');
    expect(rewriteWhite('bg-primary text-white')).toBe('bg-primary text-primary-foreground');
    expect(rewriteWhite('bg-destructive text-white')).toBe('bg-destructive text-white');
  });
  it('rewriteType maps custom sizes onto the Tailwind scale', () => {
    expect(rewriteType('text-[13px] text-2xs')).toBe('text-sm text-xs');
    expect(rewriteType('md:hover:text-[20px] leading-5 text-[0.875rem]')).toBe(
      'md:hover:text-xl leading-5 text-sm'
    );
    expect(rewriteType('text-21 text-27 text-[22px] text-[28px] text-[0.8rem]')).toBe(
      'text-xl text-3xl text-2xl text-3xl text-xs'
    );
  });
});
