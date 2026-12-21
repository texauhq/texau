import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { KeyboardEvent, ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { CommandPalette, paletteItems } from './CommandPalette';
import { sectionTitle } from './Topbar';

vi.mock('@/env', () => ({ env: { NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1' } }));

vi.mock('@/store/api/pricingApi', () => ({
  useGetPricingQuery: () => ({ data: undefined }),
}));
vi.mock('@/store/api/creditsApi', () => ({
  useGetCreditsQuery: () => ({ data: undefined, isLoading: false, isError: false }),
}));
vi.mock('./AccountMenu', () => ({ AccountMenu: () => null }));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: { id: 'w1', role: 'OWNER' } }),
}));

vi.mock('@repo/design-system/components/ui/command', () => ({
  Command: ({
    children,
    onKeyDown,
  }: {
    children?: ReactNode;
    onKeyDown?: (event: KeyboardEvent<HTMLDivElement>) => void;
  }) => <div onKeyDown={onKeyDown}>{children}</div>,
  CommandInput: ({
    value,
    onValueChange,
    className,
    ...props
  }: {
    value?: string;
    onValueChange?: (value: string) => void;
    className?: string;
    'aria-label'?: string;
  }) => (
    <input
      role="combobox"
      aria-label={props['aria-label']}
      className={className}
      value={value ?? ''}
      onChange={(event) => onValueChange?.(event.target.value)}
    />
  ),
  CommandList: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  CommandEmpty: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  CommandGroup: ({
    children,
    heading,
  }: {
    children?: ReactNode;
    heading?: string;
  }) => (
    <div>
      <div>{heading}</div>
      {children}
    </div>
  ),
  CommandItem: ({
    children,
    onSelect,
  }: {
    children?: ReactNode;
    onSelect?: () => void;
  }) => (
    <button type="button" onClick={() => onSelect?.()}>
      {children}
    </button>
  ),
}));

vi.mock('@repo/design-system/components/ui/dialog', () => ({
  Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
    open ? <div role="dialog">{children}</div> : null,
  DialogContent: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DialogTitle: ({ children, className }: { children?: ReactNode; className?: string }) => (
    <h2 className={className}>{children}</h2>
  ),
}));

vi.mock('@/services/workbooksApi', () => ({
  useWorkbooksApi: () => ({
    listWorkbooks: vi.fn(async () => ({ data: [] })),
    isAuthReady: true,
  }),
}));

const roleState = vi.hoisted(() => ({
  role: 'member' as 'owner' | 'admin' | 'member',
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({
    role: roleState.role,
    can: () => roleState.role === 'owner',
    deny: () => undefined,
  }),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/workbooks',
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('../notifications/NotificationBell', () => ({
  NotificationBell: () => null,
}));

afterEach(() => {
  cleanup();
  roleState.role = 'member';
});

test('section titles', () => {
  expect(sectionTitle('/workbooks/w1')).toBe('Workbooks');
  expect(sectionTitle('/settings/webhooks/x')).toBe('Webhooks');
  expect(sectionTitle('/settings/profile')).toBe('Profile');
  expect(sectionTitle('/settings/billing')).toBe('Billing');
  expect(sectionTitle('/settings')).toBe('Settings');
  expect(sectionTitle('/notifications')).toBe('Notifications');
  expect(sectionTitle('/schedulers')).toBe('Schedules');
  expect(sectionTitle('/somewhere')).toBe('Workbooks');
});

test('section titles for the new pages', () => {
  expect(sectionTitle('/find-leads')).toBe('Find leads');
  expect(sectionTitle('/settings/usage')).toBe('Usage');
  expect(sectionTitle('/settings/activities')).toBe('Activity');
  expect(sectionTitle('/settings/api')).toBe('API');
});

test('arrow down on an empty list does not throw', () => {
  render(<CommandPalette open onOpenChange={() => undefined} />);
  const input = screen.getByRole('combobox');
  fireEvent.change(input, { target: { value: 'zzz' } });
  expect(() => {
    fireEvent.keyDown(input, { key: 'ArrowDown' });
  }).not.toThrow();
  expect(
    screen.getByText('Nothing matches. Try a workbook or table name.')
  ).toBeTruthy();
});

const labels = (items: { label: string }[]) => items.map((item) => item.label);

test('tables come first with the workbook as hint, then pages and actions', () => {
  const items = paletteItems(
    '',
    [
      { id: 'w1', name: 'Q4 leads', tables: [{ id: 't1', name: 'Leads' }] },
      { id: 'w2', name: 'Empty book' },
    ],
    'member',
    false
  );
  expect(items[0]).toEqual({
    label: 'Leads',
    hint: 'Q4 leads',
    href: '/workbooks/w1/t1',
  });
  expect(items[1]).toEqual({
    label: 'Empty book',
    hint: 'Workbook',
    href: '/workbooks/w2',
  });
  expect(items[2]).toEqual({
    label: 'Workbooks',
    hint: 'Go to',
    href: '/workbooks',
  });
  expect(items).toHaveLength(12);
});

test('pages and actions follow the prototype, billing stays owner only', () => {
  expect(labels(paletteItems('go to', [], 'owner', true))).toEqual([
    'Workbooks',
    'Find leads',
    'Schedules',
    'Webhooks',
    'Notifications',
    'Integrations',
    'Members',
    'Usage and billing',
    'API keys',
    'Prompts',
    'Activity',
    'Profile',
  ]);
  expect(labels(paletteItems('usage', [], 'admin', true))).toEqual([]);
  expect(labels(paletteItems('find', [], 'member', false))).toEqual([]);
  expect(paletteItems('action', [], 'member', false)).toEqual([
    { label: 'New workbook', hint: 'Action', href: '/workbooks?new=1' },
    {
      label: 'Import a CSV into a new workbook',
      hint: 'Action',
      href: '/workbooks?new=1&import=1',
    },
    {
      label: 'Add a provider key',
      hint: 'Action',
      href: '/settings/integrations?add=1',
    },
  ]);

  expect(paletteItems('WEBH', [], 'member', false)).toEqual([
    { label: 'Webhooks', hint: 'Go to', href: '/webhooks' },
  ]);
});

function withCapabilities(fixture: object, node: ReactNode) {
  return (
    <CapabilitiesProvider initial={fixture as never} source="backend">
      {node}
    </CapabilitiesProvider>
  );
}

test('oss drops Usage and billing from the palette', () => {
  roleState.role = 'owner';
  render(
    withCapabilities(
      ossFixture,
      <CommandPalette open onOpenChange={() => undefined} />
    )
  );
  expect(screen.queryByText('Usage and billing')).toBeNull();
});

test('hosted keeps Usage and billing in the palette', () => {
  roleState.role = 'owner';
  render(
    withCapabilities(
      hostedFixture,
      <CommandPalette open onOpenChange={() => undefined} />
    )
  );
  expect(screen.getByText('Usage and billing')).toBeTruthy();
});

test('palette has the prototype title, placeholder and hints', () => {
  render(<CommandPalette open onOpenChange={() => undefined} />);
  expect(
    screen.getByRole('heading', { name: 'Search and commands' })
  ).toBeTruthy();
  expect(screen.queryByText('Usage and billing')).toBeNull();
  expect(screen.getAllByText('Go to').length).toBeGreaterThan(0);
});

test('palette title has px-3 and input has h-9 py-0', () => {
  render(<CommandPalette open onOpenChange={() => undefined} />);
  const title = screen.getByRole('heading', { name: 'Search and commands' });
  expect(title.className).toContain('px-3');
  expect(title.className).not.toContain('px-4');
  const input = screen.getByRole('combobox', { name: 'Search' });
  expect(input.className).toContain('h-9');
  expect(input.className).toContain('py-0');
});

test('Add a provider key shows on self-host and not on hosted', () => {
  render(withCapabilities(ossFixture, <CommandPalette open onOpenChange={() => undefined} />));
  fireEvent.change(screen.getByRole('combobox'), { target: { value: 'provider key' } });
  expect(screen.getByText('Add a provider key')).toBeTruthy();
  cleanup();

  render(withCapabilities(hostedFixture, <CommandPalette open onOpenChange={() => undefined} />));
  fireEvent.change(screen.getByRole('combobox'), { target: { value: 'provider key' } });
  expect(screen.queryByText('Add a provider key')).toBeNull();
});
