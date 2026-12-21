import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { TableEmptyState } from './TableEmptyState';

afterEach(cleanup);

test('the three buttons call their handlers', () => {
  const a = vi.fn(), b = vi.fn(), c = vi.fn();
  render(<TableEmptyState onImportCsv={a} onAddBlankRows={b} onFindPeople={c} />);
  fireEvent.click(screen.getByRole('button', { name: 'Import CSV' }));
  fireEvent.click(screen.getByRole('button', { name: 'More sources' }));
  fireEvent.click(screen.getByRole('button', { name: 'Add blank rows' }));
  expect([a, b, c].map((f) => f.mock.calls.length)).toEqual([1, 1, 1]);
});

test('More sources is absent without onFindPeople', () => {
  render(<TableEmptyState onImportCsv={() => {}} onAddBlankRows={() => {}} />);
  expect(screen.queryByRole('button', { name: 'More sources' })).toBeNull();
});
