import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import VerifyEmailPage from './page';

vi.mock('../components/auth/LocalEmailFlows', () => ({
  VerifyEmailFlow: ({ next }: { next: string }) => <output>{next}</output>,
}));

afterEach(cleanup);

test.each([
  [
    '/workbooks/w1/t1?filter=a%26b#row-3',
    '/workbooks/w1/t1?filter=a%26b#row-3',
  ],
  ['//other.example/workbooks', ''],
])(
  'verification retains safe encoded filter values and refuses external destinations',
  async (next, expected) => {
    render(await VerifyEmailPage({ searchParams: Promise.resolve({ next }) }));
    expect(screen.getByRole('status').textContent).toBe(expected);
  }
);
