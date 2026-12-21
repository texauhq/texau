import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { SearchPanel } from './SearchPanel';

vi.mock('@/lib/backlog', () => ({ showBacklog: true }));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ replace: vi.fn(), push: vi.fn() }),
}));

afterEach(() => {
  cleanup();
});

function searchInput(): HTMLInputElement {
  const input = screen.getByRole('textbox', { name: 'Search' });
  if (!(input instanceof HTMLInputElement)) {
    throw new Error('search input missing');
  }
  return input;
}

function submitSearch(value: string) {
  const input = searchInput();
  fireEvent.change(input, { target: { value } });
  const form = input.closest('form');
  if (!(form instanceof HTMLFormElement)) {
    throw new Error('search form missing');
  }
  fireEvent.submit(form);
}

test('workbook search is local and does not need a submit', () => {
  render(<SearchPanel />);
  expect(screen.queryByText('Workbook Acme')).toBeNull();
  expect(screen.queryByText('No matches')).toBeNull();

  fireEvent.change(searchInput(), { target: { value: 'acme' } });
  expect(screen.getByText('Workbook Acme')).toBeTruthy();
  expect(screen.queryByText('Avery Chen')).toBeNull();

  fireEvent.change(searchInput(), { target: { value: 'acme inc' } });
  expect(screen.getByText('No matches')).toBeTruthy();
  expect(screen.queryByText('Workbook Acme')).toBeNull();
});

test('submitting founders calls the local lead preview', () => {
  render(<SearchPanel />);
  submitSearch('founders');
  expect(screen.getByText('No matches')).toBeTruthy();
  expect(screen.getByText('Avery Chen')).toBeTruthy();
  expect(screen.getByText('Sam Ortiz')).toBeTruthy();
  expect(screen.getByText('Riley Shah')).toBeTruthy();
});
