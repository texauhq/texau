import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { TableColumn } from '@/services/types';
import { HttpColumnForm } from './HttpColumnForm';

const apiState = vi.hoisted(() => ({
  createColumn: vi.fn(),
  updateColumn: vi.fn(),
  getWorkspaceTable: vi.fn(),
  getTableRows: vi.fn(),
  isAuthReady: true,
}));

const toastState = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => apiState,
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: toastState,
}));

vi.mock('./useHttpTestApi', () => ({
  useHttpTestApi: () => ({ handleTestApi: vi.fn(), setStateRef: vi.fn() }),
}));

vi.mock('../RunConditionSection', () => ({
  RunConditionSection: () => <div data-testid="run-conditions" />,
}));

vi.mock('./HttpColumnTestPanel', () => ({
  HttpColumnTestPanel: () => <div data-testid="test-panel" />,
}));

beforeEach(() => {
  apiState.updateColumn.mockReset();
  apiState.createColumn.mockReset();
  apiState.getWorkspaceTable.mockReset();
  apiState.getTableRows.mockReset();
  toastState.success.mockReset();
  toastState.error.mockReset();
});

afterEach(cleanup);

test('preserves depends_on, trigger_columns, and auto_trigger when updating an HTTP column', async () => {
  apiState.updateColumn.mockResolvedValue({ data: { id: 'col-http' } });

  const existingColumn = {
    id: 'col-http',
    type: 'processor',
    name: 'http_col',
    displayName: 'Enrich API',
    description: null,
    columnType: 'processor',
    createdAt: '',
    updatedAt: '',
    processorConfig: {
      http_endpoint: {
        url: 'https://api.example.com/enrich',
        method: 'GET',
        headers: {},
        path_params: {},
        query_params: {},
        body: {},
        timeout: 30,
        rate_limit_per_minute: 60,
      },
      run_settings: {
        depends_on: ['col-1'],
        trigger_columns: ['col-1', 'col-2'],
        auto_trigger: true,
        run_conditions: { conditions: [], operator: 'and' },
      },
    },
  } as unknown as TableColumn;

  const onSuccess = vi.fn();
  render(
    <HttpColumnForm
      tableId="tbl-1"
      column={existingColumn}
      tableColumns={[existingColumn]}
      onSuccess={onSuccess}
    />
  );

  fireEvent.click(screen.getByRole('button', { name: /update/i }));

  await waitFor(() => {
    expect(apiState.updateColumn).toHaveBeenCalledTimes(1);
  });

  const payload = apiState.updateColumn.mock.calls[0]?.[2];
  expect(payload.processorConfig.run_settings).toEqual(
    expect.objectContaining({
      depends_on: ['col-1'],
      trigger_columns: ['col-1', 'col-2'],
      auto_trigger: true,
    })
  );
  expect(onSuccess).toHaveBeenCalled();
});
