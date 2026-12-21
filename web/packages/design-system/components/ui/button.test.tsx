import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';
import { Button } from './button';

it('icon-sm renders a 28px square button', () => {
  const html = renderToStaticMarkup(<Button size="icon-sm" aria-label="x" />);
  expect(html).toContain('size-7');
  expect(html).not.toContain('size-9');
});

it('destructive-outline uses destructive border and text', () => {
  const html = renderToStaticMarkup(<Button variant="destructive-outline">x</Button>);
  expect(html).toContain('border-destructive/30');
  expect(html).toContain('text-destructive');
  expect(html).toContain('hover:bg-destructive/10');
});

it('default variant is bg-primary text-primary-foreground', () => {
  const html = renderToStaticMarkup(<Button>x</Button>);
  expect(html).toContain('bg-primary text-primary-foreground');
  expect(html).not.toContain('disabled:bg-border');
});

it('has no html.v3 classes', () => {
  for (const variant of ['default', 'destructive', 'outline', 'secondary', 'ghost', 'link'] as const) {
    expect(renderToStaticMarkup(<Button variant={variant}>x</Button>)).not.toContain('html.v3');
  }
});

function classList(html: string): string[] {
  const match = html.match(/class="([^"]*)"/);
  return (match?.[1] ?? '').split(/\s+/).filter(Boolean);
}

it('default and outline variants lift 1px on hover and drop on press only under motion-safe', () => {
  for (const variant of ['default', 'outline'] as const) {
    const classes = classList(renderToStaticMarkup(<Button variant={variant}>x</Button>));
    expect(classes).toContain('motion-safe:hover:-translate-y-px');
    expect(classes).toContain('motion-safe:active:translate-y-px');
    expect(classes).not.toContain('hover:-translate-y-px');
    expect(classes).not.toContain('active:translate-y-px');
    expect(classes).toContain('transition-[color,background-color,border-color,transform]');
    expect(classes).toContain('duration-[var(--duration-fast)]');
    expect(classes).not.toContain('transition-all');
  }
});

it('the focus ring is 2px primary', () => {
  const classes = classList(renderToStaticMarkup(<Button>x</Button>));
  expect(classes).toContain('focus-visible:ring-2');
  expect(classes).toContain('focus-visible:ring-primary');
  expect(classes).not.toContain('focus-visible:ring-[3px]');
  expect(classes).not.toContain('focus-visible:ring-ring/50');
});

it('ghost and icon variants do not move', () => {
  const samples = [
    <Button variant="ghost">x</Button>,
    <Button size="icon" aria-label="icon" />,
    <Button size="icon-sm" aria-label="icon-sm" />,
    <Button variant="ghost" size="icon-sm" aria-label="toolbar" />,
  ];
  for (const sample of samples) {
    const classes = classList(renderToStaticMarkup(sample));
    expect(classes.filter((name) => name.includes('translate'))).toEqual([]);
  }
});
