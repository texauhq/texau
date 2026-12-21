import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import type { ImportUploadResponse, TableColumn } from '@/services/types';
import { CSVImportFlow } from './index';

afterEach(cleanup);

vi.mock('@repo/design-system/components/ui/select', () => ({
  Select: ({ value, onValueChange, children }: any) => (
    <select value={value} onChange={(e) => onValueChange(e.target.value)}>{children}</select>
  ),
  SelectTrigger: () => null,
  SelectValue: () => null,
  SelectContent: ({ children }: any) => <>{children}</>,
  SelectItem: ({ value, disabled }: any) => (
    <option value={value} disabled={disabled}>{value}</option>
  ),
}));

const makeColumns = (n: number): string[] =>
  Array.from({ length: n }, (_, i) => `col_${i + 1}`);

const existingColumns: TableColumn[] = [
  { id: 'col-top', name: 'col_1', displayName: 'col_1', columnType: 'static', dataType: 'text' } as TableColumn,
  { id: 'col-child', name: 'col_2', displayName: 'col_2', columnType: 'static', parentColumnId: 'parent-1', dataType: 'text' } as TableColumn,
];

test('default-selects first 100 columns for 120-column CSV, filters child static columns, and enforces toggle/select-all/deselect-all controls', async () => {
  const cols120 = makeColumns(120);
  const uploadResponse: ImportUploadResponse = {
    fileId: 'ws/file.csv',
    s3Url: 'https://s3/file.csv',
    columns: cols120,
    rowCount: 2,
  };
  const onFileUpload = vi.fn().mockResolvedValue(uploadResponse);
  const onImportComplete = vi.fn().mockResolvedValue(undefined);

  render(
    <CSVImportFlow
      open
      onOpenChange={vi.fn()}
      onFileUpload={onFileUpload}
      onImportComplete={onImportComplete}
      existingColumns={existingColumns}
      workspaceId="ws-1"
      tableId="tbl-1"
    />
  );

  const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement;
  const file = new File(['col_1\nval1\n'], 'wide.csv', { type: 'text/csv' });
  fireEvent.change(fileInput, { target: { files: [file] } });

  fireEvent.click(screen.getByRole('button', { name: 'Continue' }));

  await waitFor(() => {
    expect(screen.getByText('Selected 100 / 100 max columns')).toBeTruthy();
  });

  // Top-level static column col_1 was auto-mapped, while child column (parentColumnId) was excluded
  const selectElements = document.querySelectorAll('select');
  expect(selectElements.length).toBe(100);
  const mappedValues = Array.from(selectElements).map((el) => (el as HTMLSelectElement).value);
  expect(mappedValues).toContain('col-top');
  expect(mappedValues).not.toContain('col-child');

  // Column 101 is unchecked and disabled while 100 are selected
  const col101Checkbox = document.getElementById('csv-col_101') as HTMLButtonElement;
  expect(col101Checkbox.getAttribute('aria-checked')).toBe('false');
  expect(col101Checkbox.disabled).toBe(true);

  // Uncheck col_1 -> drops to 99 and enables col_101
  const col1Checkbox = document.getElementById('csv-col_1') as HTMLButtonElement;
  fireEvent.click(col1Checkbox);
  expect(screen.getByText('Selected 99 / 100 max columns')).toBeTruthy();
  expect(col101Checkbox.disabled).toBe(false);

  // Check col_101 -> back to 100
  fireEvent.click(col101Checkbox);
  expect(screen.getByText('Selected 100 / 100 max columns')).toBeTruthy();

  // Deselect all -> 0 selected
  fireEvent.click(screen.getByRole('button', { name: 'Deselect all' }));
  expect(screen.getByText('Selected 0 / 100 max columns')).toBeTruthy();

  // Select all -> capped at first 100
  fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
  expect(screen.getByText('Selected 100 / 100 max columns')).toBeTruthy();
});

test('clicking the upload drop zone opens the native CSV file picker once without recursive bubbling', () => {
  render(
    <CSVImportFlow
      open
      onOpenChange={vi.fn()}
      onFileUpload={vi.fn()}
      onImportComplete={vi.fn()}
      existingColumns={existingColumns}
      workspaceId="ws-1"
      tableId="tbl-1"
    />
  );

  const dropZone = screen.getByRole('button', { name: 'File upload drop zone' });
  const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement;
  expect(fileInput).toBeTruthy();
  expect(dropZone.contains(fileInput)).toBe(false);

  const clickSpy = vi.spyOn(fileInput, 'click');
  fireEvent.click(dropZone);
  expect(clickSpy).toHaveBeenCalledTimes(1);
});

test('Escape dismisses the clean upload step without starting an import', () => {
  const close = vi.fn();
  const upload = vi.fn();
  render(
    <CSVImportFlow
      open
      onOpenChange={close}
      onFileUpload={upload}
      onImportComplete={vi.fn()}
      workspaceId="ws-1"
    />
  );
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(close).toHaveBeenCalledWith(false);
  expect(upload).not.toHaveBeenCalled();
});

test('Escape keeps the upload step open while a file is selected or uploading', () => {
  const close = vi.fn();
  render(
    <CSVImportFlow
      open
      onOpenChange={close}
      onFileUpload={() => new Promise(() => {})}
      onImportComplete={vi.fn()}
      workspaceId="ws-1"
    />
  );
  const input = document.querySelector('input[type="file"]')!;
  const file = new File(['name\nAda\n'], 'leads.csv', { type: 'text/csv' });
  fireEvent.change(input, { target: { files: [file] } });
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(close).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(close).not.toHaveBeenCalled();
});
