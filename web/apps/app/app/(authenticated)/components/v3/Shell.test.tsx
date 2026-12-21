import { hasHostedSource } from '@/lib/buildOutput';
import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { Shell } from './Shell';

const pathState = vi.hoisted(() => ({ pathname: '/workbooks' }));
const workspaceState = vi.hoisted(() => ({ id: 'w1' as string | null }));
const editionState = vi.hoisted(() => ({ hosted: true }));
const roleState = vi.hoisted(() => ({ role: 'member' as 'owner' | 'admin' | 'member' }));
const creditsSpy = vi.hoisted(() =>
  vi.fn((_workspaceId: string, _options?: { skip?: boolean }) => ({
    data: undefined,
    isLoading: false,
    isError: false,
    isSuccess: false,
    isFetching: false,
  }))
);

vi.mock('@/store/api/pricingApi', () => ({
  useGetPricingQuery: () => ({ data: undefined }),
}));

vi.mock('react-redux', async () => ({
  ReactReduxContext: (await import('react')).createContext(null),
  useSelector: (select: (state: unknown) => unknown) =>
    select({ workbook: { activeWorkbookId: null, activeWorkbookName: null } }),
}));
vi.mock('next/navigation', () => ({
  usePathname: () => pathState.pathname,
  useRouter: () => ({ push: vi.fn() }),
}));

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

vi.mock('../UserProfileMenu', () => ({
  UserProfileMenu: () => <button type="button">Account</button>,
}));

vi.mock('./AccountMenu', () => ({
  AccountMenu: () => <button type="button">Account</button>,
}));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuItem: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuLabel: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuSeparator: () => <hr />,
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: workspaceState.id
      ? {
          id: workspaceState.id,
          name: 'Acme',
          orgId: 'o',
          memberId: 'm',
          role: 'OWNER',
        }
      : null,
    workspaces: workspaceState.id
      ? [
          {
            id: workspaceState.id,
            name: 'Acme',
            orgId: 'o',
            memberId: 'm',
            role: 'OWNER',
          },
        ]
      : [],
    switchWorkspace: vi.fn(),
    isInitialized: true,
    isSwitching: false,
    error: null,
    clearError: () => undefined,
    clearWorkspace: () => undefined,
  }),
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({
    role: roleState.role,
    can: () => roleState.role === 'owner',
    deny: () => undefined,
  }),
}));

vi.mock('@/store/api/creditsApi', () => ({
  useGetCreditsQuery: (workspaceId: string, options?: { skip?: boolean }) =>
    creditsSpy(workspaceId, options),
}));

const toastSpy = vi.hoisted(() => vi.fn());
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast: toastSpy }));

const providersSpy = vi.hoisted(() => vi.fn());
vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    getProviders: providersSpy,
    isAuthReady: true,
  }),
}));

// The banner has its own test; here it only needs to stay out of the way.
vi.mock('./UpdateBanner', () => ({ UpdateBanner: () => null }));

vi.mock('@/lib/edition', () => ({
  isHosted: () => editionState.hosted,
  edition: () => (editionState.hosted ? 'hosted' : 'oss'),
}));

vi.mock('@/services/workbooksApi', () => ({
  useWorkbooksApi: () => ({
    listWorkbooks: async () => ({ data: [] }),
    isAuthReady: true,
  }),
}));

vi.mock('../notifications/NotificationBell', () => ({
  NotificationBell: () => <button type="button" aria-label="Notifications" />,
}));

function stubMatchMedia(narrow: boolean) {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: narrow && query.includes('640'),
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }));
}

function shellCss(): string {
  return (document.getElementById('v3-shell-style')?.textContent ?? '').replace(
    /\s+/g,
    ''
  );
}

function shell(): HTMLElement {
  const node = document.querySelector('.v3-shell');
  if (!(node instanceof HTMLElement)) {
    throw new Error('shell missing');
  }
  return node;
}

beforeEach(() => {
  pathState.pathname = '/workbooks';
  workspaceState.id = 'w1';
  editionState.hosted = true;
  roleState.role = 'member';
  creditsSpy.mockClear();
  providersSpy.mockReset();
  // Hang by default so a hosted or oss shell render does not settle a
  // providers call after the assertion and trip an act warning.
  providersSpy.mockReturnValue(new Promise(() => undefined));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test('sidebar column is 224 wide and the narrow rule is 48', () => {
  stubMatchMedia(false);
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  const css = shellCss();
  expect(css).toContain('grid-template-columns:224px');
  expect(css).toContain('@media(max-width:640px)');
  expect(css).toContain('grid-template-columns:48px');
  expect(shell().classList.contains('rail')).toBe(false);
  expect(shell().getAttribute('data-sidebar-width')).toBe('224');
});

test('a workbook path uses the 48 rail and settings stays 224', () => {
  stubMatchMedia(false);
  pathState.pathname = '/workbooks/wb_1/tb_1';
  const table = render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(shell().classList.contains('rail')).toBe(true);
  expect(shell().getAttribute('data-sidebar-width')).toBe('48');
  expect(document.querySelector('.meter')).toBeNull();
  expect(screen.getByRole('link', { name: 'Workbooks' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Schedules' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Webhooks' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Settings' })).toBeTruthy();
  table.unmount();

  pathState.pathname = '/workbooks/wb_1';
  const workbook = render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(shell().getAttribute('data-sidebar-width')).toBe('48');
  workbook.unmount();

  pathState.pathname = '/settings/integrations';
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(shell().classList.contains('rail')).toBe(false);
  expect(shell().getAttribute('data-sidebar-width')).toBe('224');
});

test('a stubbed narrow matchMedia produces the rail', () => {
  stubMatchMedia(true);
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(shell().classList.contains('rail')).toBe(true);
  expect(shell().getAttribute('data-sidebar-width')).toBe('48');
  const workbooks = screen.getByRole('link', { name: 'Workbooks' });
  expect(workbooks.querySelector('.v3-label')?.hasAttribute('hidden')).toBe(true);
  expect(shellCss()).toContain('.v3-label{display:none}');
  expect(document.querySelector('.meter')).toBeNull();
});

test('links workbooks, schedulers, webhooks and settings', () => {
  stubMatchMedia(false);
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(
    screen.getByRole('link', { name: 'Workbooks' }).getAttribute('href')
  ).toBe('/workbooks');
  expect(
    screen.getByRole('link', { name: 'Schedules' }).getAttribute('href')
  ).toBe('/schedulers');
  expect(
    screen.getByRole('link', { name: 'Webhooks' }).getAttribute('href')
  ).toBe('/settings/webhooks');
  expect(
    screen.getByRole('link', { name: 'Settings' }).getAttribute('href')
  ).toBe('/settings/integrations');
  expect(
    screen.getByRole('link', { name: 'Workbooks' }).getAttribute('aria-current')
  ).toBe('page');
  expect(
    screen.getByRole('link', { name: 'Settings' }).getAttribute('aria-current')
  ).toBeNull();
  expect(
    screen.getByRole('link', { name: 'TexAu home' }).getAttribute('href')
  ).toBe('/workbooks');
  expect(
    screen.getByRole('link', { name: 'All workspaces and invites' }).getAttribute('href')
  ).toBe('/select-workspace');
  // Prototype core.js:201-203: every role sees create and workspace settings.
  expect(
    screen.getByRole('link', { name: 'Create workspace' }).getAttribute('href')
  ).toBe('/create-workspace?existing=1');
  expect(
    screen.getByRole('link', { name: 'Workspace settings' }).getAttribute('href')
  ).toBe('/settings/members');
  expect(screen.getByText('Workspaces')).toBeTruthy();
});

test('webhooks is current on its path and settings is current elsewhere', () => {
  stubMatchMedia(false);
  pathState.pathname = '/settings/webhooks/one';
  const { unmount } = render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(
    screen.getByRole('link', { name: 'Webhooks' }).getAttribute('aria-current')
  ).toBe('page');
  expect(
    screen.getByRole('link', { name: 'Settings' }).getAttribute('aria-current')
  ).toBeNull();
  unmount();

  pathState.pathname = '/settings';
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(
    screen.getByRole('link', { name: 'Settings' }).getAttribute('aria-current')
  ).toBe('page');
  expect(
    screen.getByRole('link', { name: 'Webhooks' }).getAttribute('aria-current')
  ).toBeNull();
});

test('oss and a missing workspace id do not show a balance', () => {
  stubMatchMedia(false);
  editionState.hosted = false;
  workspaceState.id = null;
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(document.querySelector('.meter')).toBeNull();
  expect(creditsSpy).toHaveBeenCalledWith('', expect.objectContaining({ skip: true }));
});

test.runIf(hasHostedSource)('hosted shows the credits meter from the credits query', () => {
  stubMatchMedia(false);
  creditsSpy.mockReturnValueOnce({
    data: { totalCredits: 1000, availableCredits: 250 },
    isLoading: false,
    isError: false,
    isSuccess: true,
    isFetching: false,
  } as never);
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(creditsSpy).toHaveBeenCalledWith('w1', expect.objectContaining({ skip: false }));
  expect(
    screen.getByRole('link', { name: 'Credits: 250 of 1,000 left this period. Open usage' })
  ).toBeTruthy();
  expect(screen.queryByText(/actions left this month/)).toBeNull();
});

test('a stored flash toast shows once after load', () => {
  stubMatchMedia(false);
  toastSpy.mockClear();
  sessionStorage.setItem('v3_flash_toast', 'You joined Globex');
  render(<Shell>body</Shell>);
  expect(toastSpy).toHaveBeenCalledWith('You joined Globex');
  cleanup();
  render(<Shell>body</Shell>);
  expect(toastSpy).toHaveBeenCalledTimes(1);
});

function withCapabilities(fixture: object, node: ReactNode) {
  return (
    <CapabilitiesProvider initial={fixture as never} source="backend">
      {node}
    </CapabilitiesProvider>
  );
}

test('oss hides the credits meter and skips the credits query', () => {
  stubMatchMedia(false);
  render(
    withCapabilities(
      ossFixture,
      <Shell>
        <p>body</p>
      </Shell>
    )
  );
  expect(screen.queryByRole('link', { name: /Credits/ })).toBeNull();
  expect(creditsSpy).toHaveBeenCalledWith('w1', expect.objectContaining({ skip: true }));
});

test.runIf(hasHostedSource)('hosted keeps the credits meter', () => {
  stubMatchMedia(false);
  creditsSpy.mockReturnValue({
    data: { totalCredits: 1000, availableCredits: 250 },
    isLoading: false,
    isError: false,
    isSuccess: true,
    isFetching: false,
  } as never);
  render(
    withCapabilities(
      hostedFixture,
      <Shell>
        <p>body</p>
      </Shell>
    )
  );
  expect(
    screen.getByRole('link', {
      name: 'Credits: 250 of 1,000 left this period. Open usage',
    })
  ).toBeTruthy();
  expect(creditsSpy).toHaveBeenCalledWith('w1', expect.objectContaining({ skip: false }));
});

test('the toggle expands the workbook rail and is hidden on narrow screens', () => {
  stubMatchMedia(false);
  pathState.pathname = '/workbooks/wb_1/tb_1';
  const wide = render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(shell().classList.contains('rail')).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'Expand sidebar' }));
  expect(shell().classList.contains('rail')).toBe(false);
  fireEvent.click(screen.getByRole('button', { name: 'Collapse sidebar' }));
  expect(shell().classList.contains('rail')).toBe(true);
  wide.unmount();

  stubMatchMedia(true);
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(screen.queryByRole('button', { name: /sidebar/ })).toBeNull();
});

test('oss shell shows the Connect RichAPI banner under the topbar', async () => {
  stubMatchMedia(false);
  workspaceState.id = 'w-shell-banner';
  pathState.pathname = '/workbooks';
  providersSpy.mockResolvedValue({
    data: [{ packageKey: 'richapi', isConnected: false }],
  });
  render(
    withCapabilities(
      ossFixture,
      <Shell>
        <p>body</p>
      </Shell>
    )
  );
  const banner = await screen.findByRole('status');
  const main = document.querySelector('.v3-main');
  const topbar = main?.querySelector('header');
  if (!(main instanceof HTMLElement) || !(topbar instanceof HTMLElement)) {
    throw new Error('shell slot missing');
  }
  expect(main.contains(banner)).toBe(true);
  expect(
    topbar.compareDocumentPosition(banner) & Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy();
  expect(
    banner.compareDocumentPosition(screen.getByText('body')) &
      Node.DOCUMENT_POSITION_FOLLOWING
  ).toBeTruthy();
});

test('[ toggles the sidebar, except while typing in an input', () => {
  stubMatchMedia(false);
  pathState.pathname = '/settings/integrations';
  render(
    <Shell>
      <input aria-label="field" />
    </Shell>
  );
  expect(shell().getAttribute('data-sidebar-width')).toBe('224');
  fireEvent.keyDown(screen.getByLabelText('field'), { key: '[' });
  expect(shell().getAttribute('data-sidebar-width')).toBe('224');
  fireEvent.keyDown(window, { key: '[' });
  expect(shell().getAttribute('data-sidebar-width')).toBe('48');
  fireEvent.keyDown(window, { key: '[' });
  expect(shell().getAttribute('data-sidebar-width')).toBe('224');
});

test('the workspace button shows the full name on hover', () => {
  stubMatchMedia(false);
  pathState.pathname = '/settings/integrations';
  render(
    <Shell>
      <p>body</p>
    </Shell>
  );
  expect(
    screen.getByRole('button', { name: 'Workspace: Acme. Switch workspace' })
      .getAttribute('title')
  ).toBe('Acme');
});
