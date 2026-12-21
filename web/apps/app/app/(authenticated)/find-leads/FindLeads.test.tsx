import { V3Provider } from '@/providers/V3Provider';
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import FindLeadsPage from './page';

vi.mock('@/lib/backlog', () => ({ showBacklog: true }));
afterEach(cleanup);

function renderPage(flag: boolean) {
  return render(
    <V3Provider initial={flag}>
      <FindLeadsPage />
    </V3Provider>
  );
}

test('flag off keeps the page closed', () => {
  expect(() => renderPage(false)).toThrow();
});

test('[QA26] directs users to provider-backed Lead Search', () => {
  renderPage(true);
  expect(screen.getByRole('link', { name: 'Open Workbooks' }).getAttribute('href')).toBe('/workbooks');
  expect(screen.queryByRole('textbox', { name: 'Search' })).toBeNull();
  expect(screen.queryByRole('table')).toBeNull();
});
