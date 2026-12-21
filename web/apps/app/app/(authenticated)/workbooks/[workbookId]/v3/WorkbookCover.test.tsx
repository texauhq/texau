import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { WorkbookCover } from './WorkbookCover';

const params = vi.hoisted(() => ({
  workbookId: 'wb_mock',
}));

vi.mock('next/navigation', () => ({
  useParams: () => params,
}));

afterEach(() => {
  cleanup();
  params.workbookId = 'wb_mock';
});

test('the cover lists a recent run and opens the table', () => {
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  render(<WorkbookCover />);

  expect(screen.getByRole('heading', { name: 'Untitled workbook' })).toBeTruthy();
  expect(screen.getByRole('heading', { name: 'Recent runs' })).toBeTruthy();
  expect(screen.getByText('Email')).toBeTruthy();
  expect(screen.getByText('Done')).toBeTruthy();
  expect(screen.getByText('Lookup wrote Email.')).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Open table' }).getAttribute('href')).toBe(
    '/workbooks/wb_mock/tbl_mock'
  );
  expect(screen.getByRole('link', { name: 'Import' }).getAttribute('href')).toBe(
    '/workbooks/wb_mock/import'
  );
  expect(screen.getByRole('link', { name: 'Export' }).getAttribute('href')).toBe(
    '/workbooks/wb_mock/tbl_mock/export'
  );
  expect(screen.getByRole('link', { name: 'Push to CRM' }).getAttribute('href')).toBe(
    '/workbooks/wb_mock/push'
  );
  expect(fetchMock).not.toHaveBeenCalled();
  vi.unstubAllGlobals();
});

test('a missing workbook stays on this screen', () => {
  params.workbookId = 'missing';
  render(<WorkbookCover />);

  expect(screen.getByText('This workbook is not here.')).toBeTruthy();
  expect(screen.queryByRole('link', { name: 'Open table' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Import' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Export' })).toBeNull();
  expect(screen.queryByRole('link', { name: 'Push to CRM' })).toBeNull();
  expect(screen.queryByRole('heading', { name: 'Recent runs' })).toBeNull();
});
