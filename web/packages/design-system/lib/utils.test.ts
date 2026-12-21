import { describe, expect, it } from 'vitest';
import { cn } from './utils';

describe('cn', () => {
  it('keeps the later font size', () => {
    expect(cn('text-sm', 'text-xs')).toBe('text-xs');
  });
  it('keeps a text color next to a font size', () => {
    expect(cn('text-sm', 'text-foreground')).toBe('text-sm text-foreground');
  });
});
