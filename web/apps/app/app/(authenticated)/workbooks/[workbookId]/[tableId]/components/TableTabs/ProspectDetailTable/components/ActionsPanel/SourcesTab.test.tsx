import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { SourcesTab } from './SourcesTab';
import type { SubViewHeaderState } from './shared';

const api = { getActions: vi.fn(), getAction: vi.fn(), isAuthReady: true };
vi.mock('@/services/workspaceTablesApi', () => ({ useWorkspaceTablesApi: () => api }));
vi.mock('@/store/hooks/useBilling', () => ({ useBilling: () => ({ subscription: null }) }));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => false }));
vi.mock('./shared', () => ({
  SOURCE_ITEMS: [{ id: 'lead-search', label: 'Find leads' }],
  SourceItemCard: ({ item, onClick }: { item: { label: string }; onClick: () => void }) => (
    <button type="button" onClick={onClick}>{item.label}</button>
  ),
  UpgradeLockView: () => null,
  IntegrationCard: () => null,
  ApiActionCard: () => null,
  ApiActionDetailView: () => null,
  useSaveActionColumn: () => ({ saveActionColumn: vi.fn(), isSaving: false }),
}));
vi.mock('../CsvImportPanelView', () => ({ CsvImportPanelView: () => null }));
vi.mock('../../../MenuModalBody/WebhooksModal/WebhookConfigView', () => ({ WebhookConfigView: () => null }));
vi.mock('../../../MenuModalBody/DataSourceModal/DataSourceDetail', () => ({
  DataSourceDetail: ({ action }: { action: { displayName: string } }) => <p>{action.displayName} form</p>,
}));

afterEach(() => {
  cleanup();
  api.getAction.mockReset();
});

let header: SubViewHeaderState = null;
const props = {
  isActive: true,
  providers: [],
  isProvidersLoading: false,
  workspaceId: 'w1',
  tableId: 't1',
  existingColumns: [],
  search: '',
  onFileUpload: vi.fn(),
  onImportComplete: vi.fn(),
  onHeaderChange: (state: SubViewHeaderState) => {
    header = state;
  },
  onActionColumnSaved: vi.fn(),
};
const leads = { id: 'lead', displayName: 'Lead search' };

test.each([
  ['fails to load', () => Promise.reject({ status: 404 })],
  ['is missing', () => Promise.resolve(null)],
])('a linked action that %s shows an error, and Try again loads it', async (_name, answer) => {
  api.getAction.mockImplementationOnce(answer).mockResolvedValue(leads);
  render(<SourcesTab {...props} requestActionId="lead" />);
  expect((await screen.findByRole('alert')).textContent).toContain('This did not load');
  expect(document.querySelector('.animate-spin')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Lead search form')).toBeTruthy();
});

test('Back from a linked action returns to the main list', async () => {
  api.getAction.mockRejectedValue({ status: 500 });
  render(<SourcesTab {...props} requestActionId="lead" />);
  await screen.findByRole('alert');
  act(() => header?.onBack());
  expect(screen.getByRole('button', { name: 'Find leads' })).toBeTruthy();
});

test('Find leads in the list shows the same error', async () => {
  api.getAction.mockRejectedValue({ status: 500 });
  render(<SourcesTab {...props} />);
  fireEvent.click(screen.getByRole('button', { name: 'Find leads' }));
  expect(await screen.findByRole('alert')).toBeTruthy();
});
