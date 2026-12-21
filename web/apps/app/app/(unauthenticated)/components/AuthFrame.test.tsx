import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { AuthFrame, MONEY } from './AuthFrame';

const env = vi.hoisted(() => ({ hosted: true }));
vi.mock('@/lib/edition', () => ({ isHosted: () => env.hosted }));

afterEach(cleanup);

test('shows the heading, the form and the example waterfall', () => {
  render(
    <AuthFrame title="Sign in" sub="Use the account you work in.">
      <p>form</p>
    </AuthFrame>
  );
  expect(
    screen.getByRole('heading', { level: 1, name: 'Sign in' })
  ).toBeTruthy();
  expect(screen.getByText('How TexAu finds a work email')).toBeTruthy();
  expect(screen.getByText('form')).toBeTruthy();
  expect(
    screen.getByRole('complementary', {
      name: 'Example of a waterfall column, not your data',
    })
  ).toBeTruthy();
  expect(screen.getByText('1 TexAu credit')).toBeTruthy();
});

test('oss shows no credits', () => {
  env.hosted = false;
  render(<AuthFrame title="Sign in">x</AuthFrame>);
  expect(screen.queryByText(/credit/)).toBeNull();
  env.hosted = true;
});

test('solo has no side panel', () => {
  render(
    <AuthFrame title="You joined Acme" solo>
      x
    </AuthFrame>
  );
  expect(screen.queryByRole('complementary')).toBeNull();
});

test('the public frame owns the skip destination', () => {
  render(<AuthFrame title="Sign in">form</AuthFrame>);

  const main = screen.getByRole('main');
  expect(main.id).toBe('main-content');
  expect(main.getAttribute('tabindex')).toBe('-1');
});

test('the signed-in setup frame uses its layout’s main landmark', () => {
  render(
    <main id="main-content" tabIndex={-1}>
      <AuthFrame title="Create a workspace" embedded>form</AuthFrame>
    </main>
  );

  expect(screen.getAllByRole('main')).toHaveLength(1);
  expect(screen.getByRole('main').id).toBe('main-content');
});

test('the hosted money line asks for no provider key', () => {
  expect(MONEY).toBe(
    'Enrichments and AI run on TexAu credits. No provider keys needed.'
  );
});
