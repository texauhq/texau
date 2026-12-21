import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';


import { Button } from '@repo/design-system/components/ui/button';
import { Popover, PopoverTrigger } from '@repo/design-system/components/ui/popover';
import { BlockedTip } from './BlockedTip';

afterEach(cleanup);

// Radix portals do not mount under jsdom here; render the tooltip inline instead.
vi.mock('@repo/design-system/components/ui/tooltip', () => ({
  Tooltip: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipContent: ({ children }: { children: React.ReactNode }) => (
    <div role="tooltip">{children}</div>
  ),
}));

test('a disabled button sits in a focusable wrapper beside its reason', () => {
  render(
    <BlockedTip reason="Add an enrichment column to run">
      <Button disabled>Run</Button>
    </BlockedTip>
  );
  const wrapper = screen.getByRole('button', { name: 'Run' }).parentElement as HTMLElement;
  expect(wrapper.getAttribute('tabindex')).toBe('0');
  wrapper.focus();
  expect(document.activeElement).toBe(wrapper);
  expect(screen.getByRole('tooltip').textContent).toBe('Add an enrichment column to run');
});

test('receives the props and ref a PopoverTrigger asChild injects', () => {
  const anchor = vi.fn();
  render(
    <Popover open>
      <PopoverTrigger asChild>
        <BlockedTip reason="Fix broken column mappings to run" ref={anchor}>
          <Button disabled>Run</Button>
        </BlockedTip>
      </PopoverTrigger>
    </Popover>
  );
  const span = screen.getByRole('button', { name: 'Run' }).parentElement as HTMLElement;
  expect(span.getAttribute('data-state')).toBe('open');
  expect(span.getAttribute('aria-expanded')).toBe('true');
  expect(span.getAttribute('tabindex')).toBe('0');
});
