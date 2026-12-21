import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { CrmSyncConfig } from '@/services/crmSyncApi';
import type { TableColumn } from '@/services/types';
import { HubSpotSyncDrawer } from './HubSpotSyncDrawer';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const mockListConnections = vi.fn();
const mockGetTableSync = vi.fn();
const mockCreateTableSync = vi.fn();
const mockUpdateTableSync = vi.fn();
const mockDeleteTableSync = vi.fn();
const mockRunTableSync = vi.fn();

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    listConnections: mockListConnections,
    isAuthReady: true,
  }),
}));

vi.mock('@/services/crmSyncApi', () => ({
  useCrmSyncApi: () => ({
    getTableSync: mockGetTableSync,
    createTableSync: mockCreateTableSync,
    updateTableSync: mockUpdateTableSync,
    deleteTableSync: mockDeleteTableSync,
    runTableSync: mockRunTableSync,
    isAuthReady: true,
  }),
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

vi.mock('@repo/design-system/components/ui/sheet', () => ({
  Sheet: ({ open, children }: { open: boolean; children: React.ReactNode }) =>
    open ? <div data-testid="sheet">{children}</div> : null,
  SheetContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  SheetTitle: ({ children }: { children: React.ReactNode }) => <h2>{children}</h2>,
  SheetDescription: ({ children }: { children: React.ReactNode }) => <p>{children}</p>,
}));

vi.mock('@repo/design-system/components/ui/switch', () => ({
  Switch: ({
    checked,
    onCheckedChange,
    'aria-label': ariaLabel,
  }: {
    checked: boolean;
    onCheckedChange: (checked: boolean) => void;
    'aria-label'?: string;
  }) => (
    <input
      type="checkbox"
      aria-label={ariaLabel}
      checked={checked}
      onChange={(e) => onCheckedChange(e.target.checked)}
    />
  ),
}));

vi.mock('@repo/design-system/components/ui/select', () => {
  function extractTriggerAriaLabel(children: React.ReactNode): string | undefined {
    let label: string | undefined;
    React.Children.forEach(children, (child) => {
      if (React.isValidElement<{ 'aria-label'?: string; id?: string }>(child)) {
        if (child.props['aria-label']) {
          label = child.props['aria-label'];
        } else if (child.props.id) {
          label = child.props.id;
        }
      }
    });
    return label;
  }

  return {
    Select: ({
      value,
      onValueChange,
      children,
    }: {
      value: string;
      onValueChange: (val: string) => void;
      children: React.ReactNode;
    }) => {
      const ariaLabel = extractTriggerAriaLabel(children);
      return (
        <select
          aria-label={ariaLabel}
          value={value}
          onChange={(e) => onValueChange(e.target.value)}
        >
          <option value="">--</option>
          {children}
        </select>
      );
    },
    SelectTrigger: () => null,
    SelectValue: () => null,
    SelectContent: ({ children }: { children: React.ReactNode }) => <>{children}</>,
    SelectItem: ({
      value,
      disabled,
      children,
    }: {
      value: string;
      disabled?: boolean;
      children: React.ReactNode;
    }) => (
      <option value={value} disabled={disabled}>
        {children}
      </option>
    ),
  };
});

const COLUMNS: TableColumn[] = [
  { id: 'col-email', name: 'email', displayName: 'Email', type: 'email' } as TableColumn,
  { id: 'col-first', name: 'first_name', displayName: 'First Name', type: 'text' } as TableColumn,
];

const HUBSPOT_CONNECTION = {
  id: 'conn-hs-1',
  packageKey: 'hubspot',
  providerName: 'HubSpot',
  keyName: 'Main HubSpot',
};

const BASE_CONFIG: CrmSyncConfig = {
  id: 'sync-1',
  workspaceId: 'ws-1',
  tableInstanceId: 'tbl-1',
  connectionId: 'conn-hs-1',
  provider: 'hubspot',
  objectType: 'contacts',
  direction: 'bidirectional',
  conflictPolicy: 'last_write_wins',
  fieldMappings: [{ tableColumnId: 'col-email', crmProperty: 'email' }],
  isActive: true,
};

beforeEach(() => {
  vi.clearAllMocks();
  mockListConnections.mockResolvedValue({ data: [HUBSPOT_CONNECTION] });
  mockGetTableSync.mockResolvedValue({ data: null });
  mockCreateTableSync.mockResolvedValue({ data: BASE_CONFIG });
  mockUpdateTableSync.mockResolvedValue({ data: BASE_CONFIG });
  mockRunTableSync.mockResolvedValue({ message: 'HubSpot sync started' });
});

afterEach(cleanup);

test('disables Sync Now with a helpful title when sync config is paused', async () => {
  mockGetTableSync.mockResolvedValue({
    data: { ...BASE_CONFIG, isActive: false },
  });

  render(
    <HubSpotSyncDrawer
      open
      onOpenChange={vi.fn()}
      workspaceId="ws-1"
      tableId="tbl-1"
      columns={COLUMNS}
    />
  );

  const syncNowBtn = await screen.findByRole('button', { name: 'Sync Now' });
  expect((syncNowBtn as HTMLButtonElement).disabled).toBe(true);
  expect(syncNowBtn.getAttribute('title')).toMatch(/resume sync/i);

  fireEvent.click(syncNowBtn);
  expect(mockRunTableSync).not.toHaveBeenCalled();
});

test('enables Sync Now when sync config is active and disables it after pausing', async () => {
  mockGetTableSync.mockResolvedValue({ data: BASE_CONFIG });
  mockUpdateTableSync.mockResolvedValue({
    data: { ...BASE_CONFIG, isActive: false },
  });

  render(
    <HubSpotSyncDrawer
      open
      onOpenChange={vi.fn()}
      workspaceId="ws-1"
      tableId="tbl-1"
      columns={COLUMNS}
    />
  );

  const syncNowBtn = await screen.findByRole('button', { name: 'Sync Now' });
  expect((syncNowBtn as HTMLButtonElement).disabled).toBe(false);
  expect(syncNowBtn.getAttribute('title')).toBeNull();

  // Pause sync via switch
  const pauseSwitch = screen.getByLabelText('Pause HubSpot sync');
  fireEvent.click(pauseSwitch);

  await waitFor(() => {
    expect((screen.getByRole('button', { name: 'Sync Now' }) as HTMLButtonElement).disabled).toBe(
      true
    );
  });
});

test('disables already-selected table columns in other field mapping rows', async () => {
  mockGetTableSync.mockResolvedValue({ data: null });

  render(
    <HubSpotSyncDrawer
      open
      onOpenChange={vi.fn()}
      workspaceId="ws-1"
      tableId="tbl-1"
      columns={COLUMNS}
    />
  );

  const col1 = await screen.findByLabelText('Table column 1');
  fireEvent.change(col1, { target: { value: 'col-email' } });
  fireEvent.change(screen.getByLabelText('HubSpot property 1'), { target: { value: 'email' } });

  fireEvent.click(screen.getByRole('button', { name: 'Add mapping' }));

  const col2 = screen.getByLabelText('Table column 2') as HTMLSelectElement;
  const col2EmailOption = Array.from(col2.options).find((o) => o.value === 'col-email');
  const col2FirstOption = Array.from(col2.options).find((o) => o.value === 'col-first');

  expect(col2EmailOption?.disabled).toBe(true);
  expect(col2FirstOption?.disabled).toBe(false);
});

test('shows validation error and blocks saving when duplicate table columns are present', async () => {
  mockGetTableSync.mockResolvedValue({
    data: {
      ...BASE_CONFIG,
      fieldMappings: [
        { tableColumnId: 'col-email', crmProperty: 'email' },
        { tableColumnId: 'col-email', crmProperty: 'hs_additional_emails' },
      ],
    },
  });

  render(
    <HubSpotSyncDrawer
      open
      onOpenChange={vi.fn()}
      workspaceId="ws-1"
      tableId="tbl-1"
      columns={COLUMNS}
    />
  );

  const alert = await screen.findByRole('alert');
  expect(alert.textContent).toMatch(/each table column can only be mapped once/i);

  const saveBtn = screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement;
  expect(saveBtn.disabled).toBe(true);

  // Fix duplicate by changing row 2 to col-first
  fireEvent.change(screen.getByLabelText('Table column 2'), { target: { value: 'col-first' } });
  expect(screen.queryByRole('alert')).toBeNull();
  expect(saveBtn.disabled).toBe(false);
});

test('shows an expired destination and blocks both saving and starting a sync', async () => {
  mockGetTableSync.mockResolvedValue({ data: BASE_CONFIG });
  mockListConnections.mockResolvedValue({ data: [{ ...HUBSPOT_CONNECTION, expiresAt: '2020-01-01T00:00:00Z' }] });
  render(<HubSpotSyncDrawer open onOpenChange={vi.fn()} workspaceId="ws-1" tableId="tbl-1" columns={COLUMNS} />);
  expect((await screen.findByRole('alert')).textContent).toContain('expired');
  expect((screen.getByRole('button', { name: 'Sync Now' }) as HTMLButtonElement).disabled).toBe(true);
  expect((screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement).disabled).toBe(true);
  expect(mockRunTableSync).not.toHaveBeenCalled();
});

test('canceling removal keeps the saved sync', async () => {
  mockGetTableSync.mockResolvedValue({ data: BASE_CONFIG });
  render(<HubSpotSyncDrawer open onOpenChange={vi.fn()} workspaceId="ws-1" tableId="tbl-1" columns={COLUMNS} />);
  fireEvent.click(await screen.findByRole('button', { name: 'Remove' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }));
  expect(mockDeleteTableSync).not.toHaveBeenCalled();
  expect(screen.getByRole('button', { name: 'Sync Now' })).toBeTruthy();
});
