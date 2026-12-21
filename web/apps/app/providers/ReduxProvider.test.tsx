import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { ErrorDisplay } from './ReduxProvider';

vi.mock('@repo/auth/client', () => ({
  SignOutButton: ({ children }: { children?: ReactNode }) => <>{children}</>,
}));
vi.mock('@/services/apiClient', () => ({ createApiClient: vi.fn() }));
vi.mock('../store', () => ({ store: {}, persistor: {} }));
vi.mock('./TokenBridge', () => ({ TokenBridge: () => null }));
afterEach(cleanup);

const show = (reason: 'disposable' | 'not_verified' | null) =>
  render(
    <ErrorDisplay
      accountFailure={reason}
      onRetry={() => undefined}
      onSignOut={() => undefined}
    />
  );

test('a blocked account is told why, not to check the connection', () => {
  show('disposable');
  expect(screen.getByText('This email address cannot be used')).toBeTruthy();
  expect(screen.getAllByRole('button', { name: 'Sign out' })).toHaveLength(1);
  expect(screen.queryByText(/Check your connection/)).toBeNull();
});

test('an unverified email can be tried again or signed out', () => {
  show('not_verified');
  expect(screen.getByText('Verify your email first')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Sign out' })).toBeTruthy();
});

test('any other error keeps the connection text', () => {
  show(null);
  expect(screen.getByText(/Check your connection/)).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy();
});
