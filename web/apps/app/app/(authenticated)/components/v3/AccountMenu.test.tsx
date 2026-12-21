import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { AccountMenu } from './AccountMenu';

const signOut = vi.hoisted(() => vi.fn());

vi.mock('@repo/auth/client', () => ({
  useUser: () => ({
    user: {
      firstName: 'Ada',
      lastName: 'Lovelace',
      primaryEmailAddress: { emailAddress: 'ada@example.com' },
    },
  }),
}));
vi.mock('@/hooks/useSignOut', () => ({
  useSignOut: () => ({ handleSignOut: signOut, isSigningOut: false }),
}));
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => (
    <a href={href}>{children}</a>
  ),
}));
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
  DropdownMenuLabel: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuItem: ({
    children,
    onSelect,
  }: {
    children?: ReactNode;
    onSelect?: () => void;
  }) => (
    <div role="menuitem" tabIndex={-1} onClick={onSelect} onKeyDown={onSelect}>
      {children}
    </div>
  ),
  DropdownMenuSeparator: () => <hr />,
}));

afterEach(() => {
  cleanup();
});

test('account menu shows initials, name, email heading, profile and sign out', () => {
  render(<AccountMenu />);
  expect(
    screen.getByRole('button', { name: 'Account menu: Ada Lovelace' })
  ).toBeTruthy();
  expect(screen.getByText('AL')).toBeTruthy();
  expect(screen.getByText('ada@example.com')).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Profile' }).getAttribute('href')
  ).toBe('/settings/profile');
  fireEvent.click(screen.getByText('Sign out'));
  expect(signOut).toHaveBeenCalledTimes(1);
});

test('avatar variant renders only the round initials button', () => {
  render(<AccountMenu />);
  const button = screen.getByRole('button', { name: 'Account menu: Ada Lovelace' });
  expect(button.className).toContain('size-8');
  expect(screen.getByText('AL')).toBeTruthy();
  expect(screen.queryByText('Ada Lovelace')).toBeNull();
});
