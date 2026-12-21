import { hasHostedSource } from '@/lib/buildOutput';
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { WorkspaceHeader } from './WorkspaceHeader';

vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...props
  }: {
    href: string;
    children?: ReactNode;
  }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/workbooks',
}));

vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => true,
}));

vi.mock('react-redux', () => ({
  useSelector: () => null,
}));

vi.mock('./notifications/NotificationBell', () => ({
  NotificationBell: () => null,
}));

vi.mock('../providers/CreditsProvider', () => ({
  useCreditsContext: () => ({
    credits: {
      availableCredits: 18420,
      totalCredits: 20000,
      dbUsedCredits: 1580,
      redisUsed: 0,
      redisReserved: 0,
      inFlightUsage: 0,
    },
    isLoading: false,
    isRefetching: false,
    error: null,
    refetch: async () => {},
  }),
}));

vi.mock('@repo/design-system/components/ui/popover', () => ({
  Popover: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  PopoverTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  PopoverContent: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
}));

afterEach(() => {
  cleanup();
});

test('the top bar is 56px with a bottom border', () => {
  render(<WorkspaceHeader />);
  const bar = screen.getByRole('banner');
  expect(bar.className).toContain('h-14');
  expect(bar.className).not.toContain('h-16');
  expect(bar.className).toContain('border-b');
  const title = screen.getByRole('heading', { name: 'Workbooks' });
  expect(title.parentElement?.className).toContain('h-14');
  expect(title.parentElement?.className).not.toContain('h-[60px]');
});

test.runIf(hasHostedSource)('credits render in the mono font with tabular digits', () => {
  render(<WorkspaceHeader />);
  const credits = screen.getByText((18420).toLocaleString());
  expect(credits.className).toContain('font-mono');
  expect(credits.className).toContain('tabular-nums');
});
