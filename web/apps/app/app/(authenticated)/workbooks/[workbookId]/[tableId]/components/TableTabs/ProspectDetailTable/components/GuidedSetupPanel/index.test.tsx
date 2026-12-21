import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import type { ImportUploadResponse } from '@/services/types';
import { GuidedSourcesPanel } from './index';

// The open panel stays on the option list. These subviews import API clients that
// validate env at module load, which this test does not need.
vi.mock('./GuidedCrmFlow', () => ({ GuidedCrmFlow: () => null }));
vi.mock('./GuidedWebhookFlow', () => ({ GuidedWebhookFlow: () => null }));
vi.mock('./CopyFromTablePanelView', () => ({ CopyFromTablePanelView: () => null }));
vi.mock('../CsvImportPanelView', () => ({ CsvImportPanelView: () => null }));

afterEach(cleanup);

const upload: ImportUploadResponse = {
  fileId: 'file-1',
  s3Url: 's3://bucket/file-1',
  columns: [],
  rowCount: 0,
};

const renderPanel = (onCancel: () => void, onGridClick = vi.fn()) =>
  render(
    <>
      <button type="button" onClick={onGridClick}>
        Edit cell
      </button>
      <GuidedSourcesPanel
        open
        tableName="Leads"
        showCopyFromTable={false}
        isCreating={false}
        onSelect={() => undefined}
        onCancel={onCancel}
        onFileUpload={async () => upload}
        onCsvImportComplete={async () => undefined}
        resolveTableId={async () => null}
        resolveWebhookTableId={async () => null}
        onDataSourceSuccess={() => undefined}
        workbookId="wb-1"
        onCopyComplete={() => undefined}
      />
    </>,
  );

test('an open guided setup panel leaves the grid clickable and draws no overlay', () => {
  const onGridClick = vi.fn();
  renderPanel(() => undefined, onGridClick);

  expect(screen.getByRole('dialog')).toBeTruthy();
  expect(screen.getByText('Set up "Leads"')).toBeTruthy();
  expect(document.querySelector('[data-slot="sheet-overlay"]')).toBeNull();

  // jsdom's fireEvent.click ignores pointer-events, so check the style that would block real clicks.
  expect(document.body.style.pointerEvents).not.toBe('none');
  fireEvent.click(screen.getByRole('button', { name: 'Edit cell' }));
  expect(onGridClick).toHaveBeenCalledTimes(1);
});

test('only Cancel closes the panel: Escape and outside pointer-downs do not', () => {
  const onCancel = vi.fn();
  renderPanel(onCancel);

  fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' });
  fireEvent.pointerDown(screen.getByRole('button', { name: 'Edit cell' }));

  expect(screen.getByRole('dialog')).toBeTruthy();
  expect(onCancel).not.toHaveBeenCalled();
});
