import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ExportJob } from './ExportJob';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test('a large export runs in the background and links to the file', () => {
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  render(<ExportJob rowCount={1001} />);
  expect(screen.getByRole('heading', { name: 'Export' })).toBeTruthy();
  expect(screen.getByText('1,001 rows. This export runs in the background.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Start export' }));
  expect(screen.getByText('Export is running. You can leave this page.')).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Export file is ready.' }).getAttribute('href')).toBe(
    '/notifications',
  );
  expect(fetchMock).not.toHaveBeenCalled();
});

test('a small export downloads now', () => {
  render(<ExportJob rowCount={10} />);
  expect(screen.getByText('10 rows. This file downloads now.')).toBeTruthy();
  expect(screen.queryByText('Export is running. You can leave this page.')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Download' }));
  expect(screen.getByText('Downloaded.')).toBeTruthy();
  expect(screen.queryByRole('link', { name: 'Export file is ready.' })).toBeNull();
});
