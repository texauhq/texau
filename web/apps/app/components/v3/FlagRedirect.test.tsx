import { V3Provider } from '@/providers/V3Provider';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { FlagRedirect } from './FlagRedirect';

vi.mock('next/navigation', () => ({
  redirect: vi.fn(),
}));

import { redirect } from 'next/navigation';

afterEach(() => {
  cleanup();
  vi.mocked(redirect).mockClear();
});

test('flag on leaves the old screen', () => {
  render(
    <V3Provider initial={true}>
      <FlagRedirect href="/schedulers">
        <p>Old schedules</p>
      </FlagRedirect>
    </V3Provider>,
  );
  expect(redirect).toHaveBeenCalledWith('/schedulers');
  expect(screen.queryByText('Old schedules')).toBeNull();
});

test('flag off keeps the old screen', () => {
  render(
    <V3Provider initial={false}>
      <FlagRedirect href="/schedulers">
        <p>Old schedules</p>
      </FlagRedirect>
    </V3Provider>,
  );
  expect(redirect).not.toHaveBeenCalled();
  expect(screen.getByText('Old schedules')).toBeTruthy();
});
