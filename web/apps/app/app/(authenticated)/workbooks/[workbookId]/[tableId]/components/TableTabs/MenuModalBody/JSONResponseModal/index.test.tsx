import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { JSONResponseModal } from './index';

const apiState = vi.hoisted(() => ({
  createColumn: vi.fn(),
  updateColumn: vi.fn(),
  isAuthReady: true,
}));

const toastState = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
}));

const treeCallbacks = vi.hoisted(() => ({
  onAddColumn: undefined as ((jsonPath: string, displayName: string) => void) | undefined,
  onMapToExisting: undefined as ((jsonPath: string, columnName: string) => void) | undefined,
  existingColumns: [] as Array<{ id: string }>,
}));

vi.mock('@repo/design-system/components/ui/dialog', () => {
  const P = ({ children }: { children?: React.ReactNode }) => <div>{children}</div>;
  return {
    Dialog: ({ open, children }: { open: boolean; children?: React.ReactNode }) => (open ? <div role="dialog">{children}</div> : null),
    DialogContent: P, DialogHeader: P, DialogDescription: P,
    DialogTitle: ({ children }: { children?: React.ReactNode }) => <h2>{children}</h2>,
  };
});
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast: toastState }));
vi.mock('@/services/workspaceTablesApi', () => ({ useWorkspaceTablesApi: () => apiState }));
vi.mock('../WebhooksModal/JSONTreeView', () => ({
  JSONTreeView: (props: {
    onAddColumn?: (jsonPath: string, displayName: string) => void;
    onMapToExisting?: (jsonPath: string, columnName: string) => void;
    existingColumns?: Array<{ id: string }>;
  }) => {
    treeCallbacks.onAddColumn = props.onAddColumn;
    treeCallbacks.onMapToExisting = props.onMapToExisting;
    treeCallbacks.existingColumns = props.existingColumns ?? [];
    return <div data-testid="json-tree-view" />;
  },
}));

beforeEach(() => {
  apiState.createColumn.mockReset();
  apiState.updateColumn.mockReset();
  apiState.isAuthReady = true;
  toastState.success.mockReset();
  toastState.error.mockReset();
  treeCallbacks.onAddColumn = undefined;
  treeCallbacks.onMapToExisting = undefined;
  treeCallbacks.existingColumns = [];
});

afterEach(cleanup);

const json = { provider: 'crawl4ai', result: { email: 'a@b.com' } };
const summary = { value: 'a@b.com', status: 'Found', provider: 'RichAPI', onRerun: vi.fn() };

test('summary card shows value, provider and Run again; raw JSON is collapsed', () => {
  render(<JSONResponseModal open onOpenChange={vi.fn()} jsonData={json} summary={summary} />);
  expect(screen.getAllByText('a@b.com').length).toBeGreaterThan(0);
  expect(screen.getByText('RichAPI')).toBeTruthy();
  expect(screen.getByText('Run again')).toBeTruthy();
  expect(screen.queryByText('Credits')).toBeNull();
  expect(screen.getByText('Raw response').closest('details')?.open).toBe(false);
  fireEvent.click(screen.getByText('Raw response'));
});

test('credits row shows only when the caller passes credits', () => {
  const { unmount } = render(<JSONResponseModal open onOpenChange={vi.fn()} jsonData={json} summary={{ ...summary, credits: 3 }} />);
  expect(screen.getByText('Credits')).toBeTruthy();
  unmount();
  render(<JSONResponseModal open onOpenChange={vi.fn()} jsonData={json} summary={{ ...summary, credits: undefined }} />);
  expect(screen.queryByText('Credits')).toBeNull();
});

test('without summary the tree renders as before', () => {
  render(<JSONResponseModal open onOpenChange={vi.fn()} jsonData={json} />);
  expect(screen.getByText('Response Data')).toBeTruthy();
  expect(screen.queryByText('Run again')).toBeNull();
});

test('adding a derived column sends columnType derived and derivedConfig.formula', async () => {
  apiState.createColumn.mockResolvedValue({ data: { id: 'col-new' } });
  const onColumnCreated = vi.fn();
  render(
    <JSONResponseModal
      open
      onOpenChange={vi.fn()}
      jsonData={json}
      tableId="tbl-1"
      sourceColumnId="col-src"
      sourceColumnOrder={3}
      onColumnCreated={onColumnCreated}
    />
  );

  treeCallbacks.onAddColumn?.('result.email', 'Email');

  await waitFor(() => {
    expect(apiState.createColumn).toHaveBeenCalledWith(
      'tbl-1',
      expect.objectContaining({
        displayName: 'Email',
        columnType: 'derived',
        dataType: 'text',
        columnOrder: 3,
        derivedConfig: { formula: '{{col-src}}.result.email' },
      })
    );
  });
  expect(onColumnCreated).toHaveBeenCalledWith('col-new');
});

test('adding a derived column without sourceColumnId shows an error and skips createColumn', async () => {
  render(
    <JSONResponseModal
      open
      onOpenChange={vi.fn()}
      jsonData={json}
      tableId="tbl-1"
    />
  );

  treeCallbacks.onAddColumn?.('result.email', 'Email');

  await waitFor(() => {
    expect(toastState.error).toHaveBeenCalledWith('Source column is required to create a derived column');
  });
  expect(apiState.createColumn).not.toHaveBeenCalled();
});
