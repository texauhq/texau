import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ImportFlow } from './ImportFlow';
import { PushWizard } from './PushWizard';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test('import maps exact headers and leaves Company unmapped', () => {
  render(<ImportFlow />);
  const rows = screen.getAllByRole('listitem');
  expect(
    rows.map((row) => ({
      header: row.getAttribute('data-header'),
      mapsTo: row.querySelector('span:last-child')?.textContent,
    })),
  ).toEqual([
    { header: 'Name', mapsTo: 'Name' },
    { header: 'Company Name', mapsTo: 'Company Name' },
    { header: 'Company', mapsTo: 'Unmapped' },
    { header: 'Email', mapsTo: 'Email' },
  ]);
  const company = rows.find((row) => row.getAttribute('data-header') === 'Company');
  expect(company?.textContent).toContain('Unmapped');
  const name = rows.find((row) => row.getAttribute('data-header') === 'Name');
  expect(name?.textContent).not.toContain('Company Name');
});

test('import review skips a repeat, then undo clears the add', () => {
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  render(<ImportFlow />);
  fireEvent.click(screen.getByRole('button', { name: 'Review' }));
  expect(screen.getByText('Rows found').nextElementSibling?.textContent).toBe('4');
  expect(screen.getByText('Will be added').nextElementSibling?.textContent).toBe('3');
  expect(screen.getByText('Will be skipped').nextElementSibling?.textContent).toBe('1');
  expect(screen.getByText('Not charged.')).toBeTruthy();
  const unmapped = screen.getAllByRole('listitem').find((row) => row.getAttribute('data-header') === 'Company');
  expect(unmapped?.textContent).toContain('Unmapped');
  fireEvent.click(screen.getByRole('radio', { name: 'Keep every row, even repeats' }));
  expect(screen.getByText('Will be added').nextElementSibling?.textContent).toBe('4');
  expect(screen.getByText('Will be skipped').nextElementSibling?.textContent).toBe('0');
  fireEvent.click(screen.getByRole('radio', { name: 'Skip a row if its Email is already in the table' }));
  fireEvent.click(screen.getByRole('button', { name: 'Import 3 rows' }));
  expect(screen.getByText('3 rows added.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Undo import' }));
  expect(screen.getByText('Import undone.')).toBeTruthy();
  expect(fetchMock).not.toHaveBeenCalled();
});

test('push wizard dry run shows ten records and zero writes', () => {
  render(<PushWizard />);
  expect(screen.getAllByRole('button').map((button) => button.textContent)).toEqual([
    'Object',
    'Field map',
    'Match rule',
    'Dry run',
  ]);
  expect(screen.queryByText('10 records')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Dry run' }));
  expect(screen.getByText('10 records')).toBeTruthy();
  expect(screen.getByText('Not charged.')).toBeTruthy();
  for (const label of ['Created', 'Updated', 'Skipped', 'Failed']) {
    expect(screen.getByText(label).nextElementSibling?.textContent).toBe('0');
  }
});
