import { clearHref, markStep, readProgress } from '@/lib/gettingStarted';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { GettingStarted } from './GettingStarted';

const workspace = vi.hoisted(() => ({ id: 'w1' }));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: workspace }),
}));
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => (
    <a href={href}>{children}</a>
  ),
}));

const store = new Map<string, string>();
vi.stubGlobal('localStorage', {
  getItem: (k: string) => store.get(k) ?? null,
  setItem: (k: string, v: string) => void store.set(k, v),
  removeItem: (k: string) => void store.delete(k),
  clear: () => store.clear(),
});

beforeEach(() => {
  localStorage.clear();
  workspace.id = 'w1';
});
afterEach(cleanup);

test('shows the first step, advances after a mark, hides on dismiss', () => {
  render(<GettingStarted />);
  expect(screen.getByRole('link', { name: 'Import a list' }).getAttribute('href')).toBe(
    '/workbooks?new=1&import=1'
  );
  expect(screen.getByText(/0 of 4/)).toBeTruthy();
  act(() => markStep('w1', 'import'));
  expect(screen.getByText('Add an enrichment')).toBeTruthy();
  expect(screen.getByText(/1 of 4/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Hide getting started' }));
  expect(screen.queryByText('Getting started')).toBeNull();
  expect(readProgress('w1').done).toEqual(['import']);
});

test('hides when all steps are done', () => {
  for (const s of ['import', 'enrich', 'run', 'export'] as const) {
    markStep('w1', s);
  }
  render(<GettingStarted />);
  expect(screen.queryByText('Getting started')).toBeNull();
});

test('uses saved progress on remount and falls back when its table is removed', () => {
  markStep('w1', 'import', '/workbooks/wb/table');
  const { rerender, unmount } = render(<GettingStarted />);
  expect(screen.getByRole('link', { name: 'Add an enrichment' }).getAttribute('href')).toBe('/workbooks/wb/table');

  workspace.id = 'w2';
  rerender(<GettingStarted />);
  expect(screen.getByText('0 of 4')).toBeTruthy();

  workspace.id = 'w1';
  unmount();
  render(<GettingStarted />);
  expect(screen.getByText('1 of 4')).toBeTruthy();
  act(() => clearHref('w1', 'table'));
  expect(screen.getByRole('link', { name: 'Add an enrichment' }).getAttribute('href')).toBe('/workbooks');
});
