import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import type { ImportUploadResponse, TableColumn } from '@/services/types';
import { CsvImportPanelView } from './CsvImportPanelView';

afterEach(cleanup);

vi.mock('@repo/design-system/components/ui/select', () => ({
  Select: ({ value, disabled, onValueChange, children }: any) => (
    <select value={value} disabled={disabled} onChange={(e) => onValueChange(e.target.value)}>{children}</select>
  ),
  SelectTrigger: () => null,
  SelectValue: () => null,
  SelectContent: ({ children }: any) => <>{children}</>,
  SelectItem: ({ value, disabled }: any) => (
    <option value={value} disabled={disabled}>{value}</option>
  ),
}));

const existingColumns: TableColumn[] = [
  { id: 'c1', name: 'col_1', displayName: 'col_1', columnType: 'static', dataType: 'text' } as TableColumn,
  { id: 'c-child', name: 'col_2', displayName: 'col_2', columnType: 'static', parentColumnId: 'p1', dataType: 'text' } as TableColumn,
];

test('CsvImportPanelView caps default selection at 100 and surfaces errors from onImportComplete', async () => {
  const cols101 = Array.from({ length: 101 }, (_, i) => `col_${i + 1}`);
  const uploadResponse: ImportUploadResponse = {
    fileId: 'ws/wide.csv',
    s3Url: 'https://s3/wide.csv',
    columns: cols101,
    rowCount: 3,
  };
  const onFileUpload = vi.fn().mockResolvedValue(uploadResponse);
  const onImportComplete = vi.fn().mockRejectedValueOnce(new Error('Import failed on server')).mockResolvedValue(undefined);
  const onBack = vi.fn();

  render(
    <CsvImportPanelView
      onFileUpload={onFileUpload}
      onImportComplete={onImportComplete}
      existingColumns={existingColumns}
      tableId="tbl-1"
      onBack={onBack}
    />
  );

  const fileInput = document.querySelector('input[type="file"]') as HTMLInputElement;
  const file = new File(['col_1\nval1\n'], 'wide.csv', { type: 'text/csv' });
  fireEvent.change(fileInput, { target: { files: [file] } });
  fireEvent.click(screen.getByRole('button', { name: /Continue/i }));

  await waitFor(() => {
    expect(screen.getByText('Selected 100 / 100 max columns')).toBeTruthy();
  });

  // Unchecked col_101 is disabled at 100/100
  const col101 = screen.getByRole('checkbox', { name: 'Import column col_101' }) as HTMLButtonElement;
  expect(col101.disabled).toBe(true);

  // The target selected by col_1 cannot also be mapped by col_2.
  const mappings = screen.getAllByRole('combobox');
  expect((mappings[1].querySelector('option[value="c1"]') as HTMLOptionElement).disabled).toBe(true);

  // Deselect all -> Select all -> still capped at 100
  fireEvent.click(screen.getByRole('button', { name: 'Deselect all' }));
  expect(screen.getByText('Selected 0 / 100 max columns')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
  expect(screen.getByText('Selected 100 / 100 max columns')).toBeTruthy();

  // Submitting when onImportComplete rejects shows error and stays on map step (does not call onBack)
  fireEvent.click(screen.getByRole('button', { name: /Import 100 columns/i }));
  await waitFor(() => {
    expect(screen.getByText('Import failed on server')).toBeTruthy();
  });
  expect(onBack).not.toHaveBeenCalled();

  // Second submit succeeds with 100 mappings and calls onBack
  fireEvent.click(screen.getByRole('button', { name: /Import 100 columns/i }));
  await waitFor(() => {
    expect(onBack).toHaveBeenCalledTimes(1);
  });
  expect(onImportComplete).toHaveBeenLastCalledWith(
    expect.objectContaining({
      fileId: 'ws/wide.csv',
      targetTableId: 'tbl-1',
    })
  );
  expect(onImportComplete.mock.calls[1][0].columnMappings).toHaveLength(100);
});

test('clicking the CSV panel drop zone opens the native file picker once without recursive bubbling', () => {
  render(
    <CsvImportPanelView
      onFileUpload={vi.fn()}
      onImportComplete={vi.fn()}
      existingColumns={existingColumns}
      tableId="tbl-1"
      onBack={vi.fn()}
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
