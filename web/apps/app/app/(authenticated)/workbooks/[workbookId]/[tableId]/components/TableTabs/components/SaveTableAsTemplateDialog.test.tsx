import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { WorkspaceTable } from '@/services/types';
import { SaveTableAsTemplateDialog } from './SaveTableAsTemplateDialog';

const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

vi.mock('@repo/design-system/lib/utils', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@repo/design-system/lib/utils')>();
  return {
    ...actual,
    toast: {
      success: (...args: unknown[]) => toastSuccess(...args),
      error: (...args: unknown[]) => toastError(...args),
    },
  };
});

vi.mock('@repo/design-system/components/ui/dialog', () => ({
  Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) => (open ? <div>{children}</div> : null),
  DialogContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogHeader: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
}));

const sampleTable: WorkspaceTable = {
  id: 'tbl-1',
  workspaceId: 'ws-1',
  name: 'Outbound Leads',
  description: 'Lead enrichment workflow',
  tableSettings: {},
  rowCount: 10,
  creditCostEstimate: 1,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  deletedAt: null,
  columns: [
    {
      id: 'col-1',
      name: 'Domain',
      type: 'static',
      columnName: 'domain',
      displayName: 'Domain',
      description: null,
      columnType: 'static',
      dataType: 'url',
      accountId: 'secret-account-id',
      webhookConfigId: 'wh-secret-id',
      createdAt: '',
      updatedAt: '',
    },
  ],
  views: [],
};

beforeEach(() => {
  toastSuccess.mockClear();
  toastError.mockClear();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

test('Download JSON exports a portable template JSON file without workspace-bound account/webhook IDs', async () => {
  let capturedBlob: Blob | null = null;
  const createObjectURL = vi.fn((blob: Blob) => {
    capturedBlob = blob;
    return 'blob:mock-url';
  });
  const revokeObjectURL = vi.fn();
  vi.stubGlobal('URL', { ...URL, createObjectURL, revokeObjectURL });
  const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

  render(
    <SaveTableAsTemplateDialog
      isOpen
      onClose={() => undefined}
      tableData={sampleTable}
      onSave={vi.fn()}
    />
  );

  fireEvent.change(screen.getByLabelText(/Template Name/i), { target: { value: 'My Exported Flow' } });
  fireEvent.click(screen.getByRole('button', { name: /Download JSON/i }));

  expect(createObjectURL).toHaveBeenCalledTimes(1);
  expect(clickSpy).toHaveBeenCalledTimes(1);
  expect(revokeObjectURL).toHaveBeenCalledWith('blob:mock-url');
  expect(toastSuccess).toHaveBeenCalledWith('Template JSON downloaded');

  expect(capturedBlob).not.toBeNull();
  const text = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsText(capturedBlob!);
  });
  const parsed = JSON.parse(text);
  expect(parsed.templateName).toBe('My Exported Flow');
  expect(parsed.table.name).toBe('Outbound Leads');
  expect(parsed.table.columns).toHaveLength(1);
  expect(parsed.table.columns[0].columnName).toBe('domain');
  expect(parsed.table.columns[0].accountId).toBeUndefined();
  expect(parsed.table.columns[0].webhookConfigId).toBeUndefined();
});

test('Save Template submits form data to onSave', async () => {
  const onSave = vi.fn().mockResolvedValue(undefined);
  render(
    <SaveTableAsTemplateDialog
      isOpen
      onClose={() => undefined}
      tableData={sampleTable}
      onSave={onSave}
    />
  );

  fireEvent.change(screen.getByLabelText(/Template Name/i), { target: { value: 'Saved Workspace Template' } });
  fireEvent.click(screen.getByRole('button', { name: 'Save Template' }));

  await waitFor(() => {
    expect(onSave).toHaveBeenCalledWith(
      expect.objectContaining({
        templateName: 'Saved Workspace Template',
      })
    );
  });
});
