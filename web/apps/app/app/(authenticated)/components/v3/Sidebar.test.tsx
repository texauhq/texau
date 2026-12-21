import { cleanup, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { Sidebar } from './Sidebar';

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: { id: 'w1', role: 'OWNER' } }),
}));
const billing = vi.hoisted(() => ({ on: true }));
vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => billing.on,
}));
vi.mock('./GettingStarted', () => ({ GettingStarted: () => null }));
vi.mock('./HelpMenu', () => ({ HelpMenu: () => null }));

vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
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
vi.mock('../UserProfileMenu', () => ({ UserProfileMenu: () => null }));
vi.mock('./AccountMenu', () => ({
  AccountMenu: () => <button type="button">Account</button>,
}));

vi.mock('./WorkspaceMenu', () => ({ WorkspaceMenu: () => null }));

afterEach(() => {
  cleanup();
});

test('flag-on nav is grouped, with Usage only when billing is on', () => {
  billing.on = true;
  const { unmount } = render(
    <Sidebar pathname="/settings/webhooks" rail={false} meter={null} />
  );
  const nav = within(screen.getByRole('navigation'));
  expect(nav.getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual([
    '/workbooks',
    '/globalTemplates',
    '/schedulers',
    '/webhooks',
    '/runs',
    '/settings/usage',
    '/settings/integrations',
    '/trash',
    '/settings/profile',
  ]);
  expect(nav.getByRole('link', { name: 'Workbooks' }).className).toContain('h-9');
  expect(nav.getByRole('link', { name: 'Workbooks' }).className).toContain(
    'rounded-[8px]'
  );
  expect(
    nav.getByRole('link', { name: 'Webhooks' }).getAttribute('aria-current')
  ).toBe('page');
  expect(
    nav.getByRole('link', { name: 'Settings' }).getAttribute('aria-current')
  ).toBeNull();
  expect(screen.getByRole('link', { name: 'Invite teammates' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'TexAu home' })).toBeTruthy();
  unmount();

  billing.on = false;
  render(<Sidebar pathname="/settings/profile" rail={false} meter={null} />);
  expect(screen.queryByRole('link', { name: 'Usage' })).toBeNull();
  expect(
    screen.getByRole('link', { name: 'Settings' }).getAttribute('aria-current')
  ).toBe('page');
  expect(
    screen.getByRole('link', { name: 'Integrations' }).getAttribute('aria-current')
  ).toBeNull();
  billing.on = true;
});

test('Integrations is current under its own path only', () => {
  render(<Sidebar pathname="/settings/integrations" rail={false} meter={null} />);
  expect(
    screen.getByRole('link', { name: 'Integrations' }).getAttribute('aria-current')
  ).toBe('page');
  expect(
    screen.getByRole('link', { name: 'Settings' }).getAttribute('aria-current')
  ).toBeNull();
});

test.each([true, false])('workbooks has the current-page marker with rail=%s', (rail) => {
  render(<Sidebar pathname="/workbooks" rail={rail} meter={null} />);
  const link = screen.getByRole('link', { name: 'Workbooks', current: 'page' });
  expect(link.querySelector('[data-current-marker]')).toBeTruthy();
});
