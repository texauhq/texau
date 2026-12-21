import { V3Provider } from '@/providers/V3Provider';
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { renderToString } from 'react-dom/server';
import { afterEach, expect, test, vi } from 'vitest';
import NotFound from './not-found';

vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({ isLoaded: true, isSignedIn: true }),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/missing',
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => (
    <a href={href}>{children}</a>
  ),
}));

vi.mock('@/services/workbooksApi', () => ({
  useWorkbooksApi: () => ({
    listWorkbooks: vi.fn(async () => ({ data: [] })),
    isAuthReady: true,
  }),
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({
    role: 'member' as const,
    can: () => false,
    deny: () => undefined,
  }),
}));

vi.mock('@/store', async () => {
  const { configureStore } = await import('@reduxjs/toolkit');
  return {
    store: configureStore({
      reducer: { app: (state: Record<string, never> = {}) => state },
    }),
  };
});

function FlagOnMissingPage() {
  return (
    <V3Provider initial={true}>
      <NotFound />
    </V3Provider>
  );
}

afterEach(() => {
  cleanup();
});

test('signed-in flag-on 404 keeps Go to sign in on the server render', () => {
  const html = renderToString(<FlagOnMissingPage />);
  expect(html).toContain('Go to sign in');
  expect(html).not.toContain('Go to workbooks');

  render(<FlagOnMissingPage />);
  expect(screen.getByRole('link', { name: 'Go to workbooks' })).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Search' })).toBeTruthy();
});

test('flag-off 404 has a heading and a way home', () => {
  render(
    <V3Provider initial={false}>
      <NotFound />
    </V3Provider>
  );
  expect(
    screen.getByRole('heading', { name: 'This page could not be found.' })
  ).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Go home' }).getAttribute('href')
  ).toBe('/');
});
