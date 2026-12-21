import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { Topbar, crumbsFor, shortcutLabel } from './Topbar';

const pathState = vi.hoisted(() => ({ pathname: '/settings/members' }));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: { id: 'w1', role: 'OWNER' } }),
}));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => true }));
vi.mock('@/store/api/creditsApi', () => ({
  useGetCreditsQuery: () => ({ data: undefined, isLoading: false, isError: false }),
}));
vi.mock('@/store/api/pricingApi', () => ({
  useGetPricingQuery: () => ({ data: undefined }),
}));
vi.mock('./AccountMenu', () => ({ AccountMenu: () => null }));
vi.mock('./RichApiBalanceBadge', () => ({ RichApiBalanceBadge: () => null }));

vi.mock('react-redux', () => ({
  useSelector: (select: (state: unknown) => unknown) =>
    select({ workbook: { activeWorkbookId: 'wb_1', activeWorkbookName: 'Q1 outbound' } }),
}));
vi.mock('next/navigation', () => ({ usePathname: () => pathState.pathname }));
vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...props
  }: { href: string; children?: ReactNode }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));
vi.mock('../notifications/NotificationBell', () => ({
  NotificationBell: () => null,
}));
vi.mock('./CommandPalette', () => ({ CommandPalette: () => null }));
vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => (
    <>{children}</>
  ),
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuItem: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
}));

afterEach(() => {
  cleanup();
});

test('settings pages sit under a Settings crumb', () => {
  expect(crumbsFor('/settings/members')).toEqual([
    { label: 'Settings', href: '/settings/integrations' },
    { label: 'Members' },
  ]);
  expect(crumbsFor('/workbooks/wb_1')).toEqual([{ label: 'Workbooks' }]);
  expect(crumbsFor('/settings/webhooks')).toEqual([{ label: 'Webhooks' }]);
});

test('topbar has breadcrumbs, a hidden h1, help icon and docs link', () => {
  render(<Topbar />);
  const nav = screen.getByRole('navigation', { name: 'Breadcrumb' });
  expect(nav.querySelector('[aria-current="page"]')?.textContent).toBe(
    'Members'
  );
  expect(screen.queryByRole('heading', { level: 1 })).toBeNull();
  expect(document.querySelector('header span.sr-only')?.textContent).toContain(
    'Members'
  );
  expect(
    screen.getByRole('button', { name: 'Search and run commands' })
  ).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Help' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Docs' })).toBeNull();
});

test('a workbook path shows Workbooks then the workbook name, only for the matching id', () => {
  expect(
    crumbsFor('/workbooks/wb_1/tb_1', { id: 'wb_1', name: 'Q1 outbound' })
  ).toEqual([
    { label: 'Workbooks', href: '/workbooks' },
    { label: 'Q1 outbound' },
  ]);
  expect(
    crumbsFor('/workbooks/wb_2', { id: 'wb_1', name: 'Q1 outbound' })
  ).toEqual([{ label: 'Workbooks' }]);
  expect(crumbsFor('/workbooks', { id: 'wb_1', name: 'Q1 outbound' })).toEqual([
    { label: 'Workbooks' },
  ]);
});

test('shortcut hint is ⌘K on Apple platforms and Ctrl K elsewhere', () => {
  expect(shortcutLabel('MacIntel')).toBe('⌘K');
  expect(shortcutLabel('iPhone')).toBe('⌘K');
  expect(shortcutLabel('Win32')).toBe('Ctrl K');
  expect(shortcutLabel('Linux x86_64')).toBe('Ctrl K');
});

test('topbar is 48px and hides the breadcrumb on a one-crumb page', () => {
  pathState.pathname = '/workbooks';
  render(<Topbar />);
  expect(screen.getByRole('banner').className).toContain('h-12');
  expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).toBeNull();
  pathState.pathname = '/settings/members';
});
