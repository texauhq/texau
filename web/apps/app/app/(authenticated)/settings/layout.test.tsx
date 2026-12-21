import { V3Provider } from '@/providers/V3Provider';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { defaultCapabilities } from '@/lib/capabilities';
import { cleanup, render, screen } from '@testing-library/react';
import type { ComponentProps } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import SettingsLayout from './layout';

const pathState = vi.hoisted(() => ({
  pathname: '/settings/webhooks',
}));

vi.mock('next/navigation', () => ({
  usePathname: () => pathState.pathname,
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));

vi.mock('next/link', () => ({
  default: (props: ComponentProps<'a'>) => <a {...props} />,
}));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: ComponentProps<'div'>) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: ComponentProps<'div'>) => <>{children}</>,
  DropdownMenuContent: () => null,
  DropdownMenuItem: () => null,
}));

const session = vi.hoisted(() => ({
  role: 'OWNER',
}));

const env = vi.hoisted(() => ({ hosted: true, backlog: false }));

vi.mock('@/lib/edition', () => ({
  isHosted: () => env.hosted,
  edition: () => (env.hosted ? 'hosted' : 'oss'),
}));
vi.mock('@/lib/backlog', () => ({
  get showBacklog() {
    return env.backlog;
  },
}));

function tabNames() {
  return screen.getAllByRole('link').map((link) => link.textContent);
}

vi.mock('react-redux', () => ({
  useSelector: () => ({ id: 'ws1', role: session.role }),
}));

function renderLayout(flag: boolean) {
  return render(
    <V3Provider initial={flag}>
      <SettingsLayout>
        <p>Webhooks child</p>
      </SettingsLayout>
    </V3Provider>
  );
}

afterEach(() => {
  cleanup();
  pathState.pathname = '/settings/webhooks';
  session.role = 'OWNER';
  env.hosted = true;
  env.backlog = false;
});

test('a true flag on webhooks drops the tab strip and keeps only the child', () => {
  pathState.pathname = '/settings/webhooks';
  renderLayout(true);
  const child = screen.getByText('Webhooks child');
  expect(screen.queryByRole('link', { name: 'Profile' })).toBeNull();
  expect(child.parentElement?.className).toContain('min-h-0');
  expect(child.parentElement?.className).toContain('flex-1');
  expect(child.parentElement?.className).toContain('overflow-auto');
  expect(child.parentElement?.className).not.toContain('px-6');
  expect(child.parentElement?.childElementCount).toBe(1);
});

test('a false flag on webhooks keeps the Profile link', () => {
  pathState.pathname = '/settings/webhooks';
  renderLayout(false);
  expect(screen.getByText('Webhooks child')).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Profile' }).getAttribute('href')
  ).toBe('/settings/profile');
});

test('a true flag on integrations keeps the Profile link', () => {
  pathState.pathname = '/settings/integrations';
  renderLayout(true);
  expect(screen.getByText('Webhooks child')).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Profile' })).toBeTruthy();
});

test('the integrations builder marks Integrations and keys as the current section', () => {
  pathState.pathname = '/settings/integrations/builder';
  renderLayout(true);
  expect(screen.getByRole('button', { name: 'Settings section: Integrations and keys' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Integrations and keys', current: 'page' })).toBeTruthy();
});

test('resizing the section strip reveals the focused link instead of the current route', () => {
  let resize: () => void = () => { throw new Error('Settings navigation is not being observed'); };
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: () => void) { resize = callback; }
    observe() {}
    disconnect() {}
  });
  try {
    pathState.pathname = '/settings/integrations';
    renderLayout(true);
    const current = screen.getByRole('link', { name: 'Integrations and keys', current: 'page' });
    const profile = screen.getByRole('link', { name: 'Profile' });
    const scroller = profile.parentElement!;
    let width = 300;
    vi.spyOn(scroller, 'clientWidth', 'get').mockImplementation(() => width);
    vi.spyOn(scroller, 'getBoundingClientRect').mockImplementation(() => new DOMRect(0, 0, width, 40));
    vi.spyOn(current, 'getBoundingClientRect').mockReturnValue(new DOMRect(4, 0, 126, 40));
    vi.spyOn(profile, 'getBoundingClientRect').mockReturnValue(new DOMRect(180, 0, 50, 40));

    profile.focus();
    expect(scroller.scrollLeft).toBe(0);
    width = 150;
    resize();

    expect(scroller.scrollLeft).toBe(84);
    expect(document.activeElement).toBe(profile);
  } finally {
    vi.unstubAllGlobals();
  }
});

test('a true flag orders the tabs as the prototype does', () => {
  pathState.pathname = '/settings/integrations';
  renderLayout(true);
  expect(tabNames()).toEqual([
    'Integrations and keys',
    'Usage',
    'Billing',
    'Members',
    'Profile',
    'Prompts',
  ]);
});

test('a true flag shows API and Activity only with the backlog switch', () => {
  env.backlog = true;
  pathState.pathname = '/settings/integrations';
  renderLayout(true);
  expect(tabNames().slice(-2)).toEqual(['API', 'Activity']);
  expect(
    screen.getByRole('link', { name: 'Activity' }).getAttribute('href')
  ).toBe('/settings/activities');
  expect(screen.getByRole('link', { name: 'API' }).getAttribute('href')).toBe(
    '/settings/api'
  );
});

test('a true flag hides Usage outside the hosted edition', () => {
  env.hosted = false;
  pathState.pathname = '/settings/integrations';
  renderLayout(true);
  expect(screen.queryByRole('link', { name: 'Usage' })).toBeNull();
});

test('a false flag hides Billing when billing is off', () => {
  env.hosted = false;
  pathState.pathname = '/settings/integrations';
  renderLayout(false);
  expect(screen.queryByRole('link', { name: 'Billing' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Usage' })).toBeNull();
  expect(screen.getByRole('link', { name: 'Profile' })).toBeTruthy();
});

test('a false flag keeps the old tab order and hides Usage, Activity, and API', () => {
  pathState.pathname = '/settings/integrations';
  renderLayout(false);
  expect(tabNames()).toEqual([
    'Profile',
    'Members',
    'Billing',
    'Integrations',
    'Webhooks',
    'Schedules',
    'Prompts',
  ]);
});

test('a true flag hides Usage and Billing from a member', () => {
  session.role = 'MEMBER';
  pathState.pathname = '/settings/integrations';
  renderLayout(true);
  expect(screen.queryByRole('link', { name: 'Usage' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Billing' })).toBeNull();
});

test.each([
  ['OWNER', true, true, true, false],
  ['MEMBER', true, true, false, false],
  ['OWNER', false, false, false, true],
] as const)('uses the authorized section list for %s with billing=%s and tokens=%s', (
  role, billingEnabled, agentAccessEnabled, showBilling, showServerSetup
) => {
  pathState.pathname = '/settings/profile';
  env.hosted = !showServerSetup;
  session.role = role;
  render(
    <CapabilitiesProvider
      source="backend"
      initial={{
        ...defaultCapabilities(env.hosted ? 'hosted' : 'oss'),
        billingEnabled,
        agentAccessEnabled,
      }}
    >
      <V3Provider initial>
        <SettingsLayout>Profile</SettingsLayout>
      </V3Provider>
    </CapabilitiesProvider>
  );
  const links = tabNames();
  expect(links.includes('Billing')).toBe(showBilling);
  expect(links.includes('Usage')).toBe(showBilling);
  expect(links.includes('API tokens')).toBe(agentAccessEnabled);
  expect(links.includes('Server setup')).toBe(showServerSetup);
});
