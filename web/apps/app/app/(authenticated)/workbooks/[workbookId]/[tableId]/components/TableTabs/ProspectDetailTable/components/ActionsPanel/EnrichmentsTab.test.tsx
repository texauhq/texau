import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { AllTab } from './AllTab';
import { EnrichmentsTab } from './EnrichmentsTab';

const getActions = vi.fn();
const saveActionColumn = vi.fn();
const api = { getActions, getAction: vi.fn(), isAuthReady: true };
vi.mock('@/services/workspaceTablesApi', () => ({ useWorkspaceTablesApi: () => api }));
vi.mock('@/store/hooks/useBilling', () => ({ useBilling: () => ({ subscription: null }) }));
vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => false,
  useCapabilities: () => ({ richApiRequired: false }),
}));
vi.mock('@/services/apiClient', () => ({}));
vi.mock('./shared', () => ({
  AI_HTTP_ITEMS: [],
  ApiActionCard: ({ action, onClick }: { action: { id: string; displayName: string }; onClick: () => void }) => (
    <button type="button" data-action-id={action.id} onClick={onClick}>{action.displayName}</button>
  ),
  ApiActionDetailView: ({ onSave, onColumnCreated }: { onSave: (config: object) => void; onColumnCreated: () => void }) => (
    <>
      <button type="button" onClick={() => onSave({})}>Save action</button>
      <button type="button" onClick={onColumnCreated}>Create input column</button>
    </>
  ),
  SourceItemCard: () => null,
  UpgradeLockView: () => null,
  isSourceAction: (action: { outputsMultipleResults?: boolean }) => Boolean(action.outputsMultipleResults),
  useSaveActionColumn: () => ({ saveActionColumn, isSaving: false }),
}));
vi.mock('../../../MenuModalBody/AIColumnModal/AiColumnPanelContent', () => ({ AiColumnPanelContent: () => null }));
vi.mock('../../../MenuModalBody/HttpColumnModal/HttpColumnForm', () => ({ HttpColumnForm: () => null }));
vi.mock('../../../MenuModalBody/CreateFormulaColumnModal', () => ({ CreateFormulaColumnModal: () => null }));

afterEach(cleanup);

const props = {
  isActive: true,
  tableId: 't1',
  existingColumns: [],
  onHeaderChange: () => undefined,
  onActionColumnSaved: () => undefined,
  onClose: () => undefined,
};

test('refining a search shows the spinner, not the previous query\'s empty state', async () => {
  getActions.mockImplementation((q: { search?: string }) =>
    q.search === 'ab' ? new Promise(() => undefined) : Promise.resolve({ data: { all: [], totalPages: 1 } })
  );
  const view = render(<EnrichmentsTab {...props} search="a" />);
  expect(await screen.findByText(/No exact matches/)).toBeTruthy();

  view.rerender(<EnrichmentsTab {...props} search="ab" />);
  await vi.waitFor(() => expect(getActions).toHaveBeenCalledWith(expect.objectContaining({ search: 'ab' })));
  await vi.waitFor(() => expect(document.querySelector('.animate-spin')).toBeTruthy());
  expect(screen.queryByText(/No exact matches/)).toBeNull();
});

test('Add column includes CRM and multi-result actions in the catalog and search', async () => {
  getActions.mockReset().mockResolvedValue({ data: { all: [] } });
  render(<EnrichmentsTab {...props} allActions search="hubspot" />);
  await vi.waitFor(() => expect(getActions).toHaveBeenCalledWith(expect.objectContaining({ search: 'hubspot' })));
  expect(getActions).toHaveBeenCalledWith(expect.objectContaining({ page: 1 }));
  for (const [query] of getActions.mock.calls) {
    expect(query.isActive).toBe(true);
    expect(query.categories).toBeUndefined();
    expect(query.outputsMultipleResults).toBeUndefined();
  }
});

test('[QA22] Add column and Actions search render the same active CRM and RichAPI action IDs', async () => {
  const fixtures = [
    { id: 'list-contacts', actionKey: 'hubspot-list-contacts', displayName: 'HubSpot contacts', package: { displayName: 'HubSpot' }, isActive: true },
    { id: 'enrich-contact', actionKey: 'texau-enrich-profile', displayName: 'Enrich contact', package: { displayName: 'RichAPI' }, isActive: true },
    { id: 'inactive', actionKey: 'retired-action', displayName: 'Retired contact action', isActive: false },
  ];
  getActions.mockReset().mockImplementation(({ isActive }: { isActive?: boolean }) => Promise.resolve({
    data: { all: isActive ? fixtures.filter(action => action.isActive) : fixtures },
  }));
  const ids = (container: HTMLElement) =>
    [...container.querySelectorAll('[data-action-id]')].map(card => card.getAttribute('data-action-id')).sort();

  const plus = render(<EnrichmentsTab {...props} allActions search="contact" />);
  await vi.waitFor(() => expect(ids(plus.container)).toEqual(['enrich-contact', 'list-contacts']));
  plus.unmount();

  const actions = render(<AllTab {...props} search="contact" />);
  await vi.waitFor(() => expect(ids(actions.container)).toEqual(['enrich-contact', 'list-contacts']));
});

test.each([
  { category: 'enrichment', counts: true },
  { category: 'crm', counts: false },
  { category: 'enrichment', direction: 'outgoing', counts: false },
  { category: 'enrichment', outputsMultipleResults: true, counts: false },
])('only a newly saved enrichment advances progress (%j)', async ({ category, direction, outputsMultipleResults, counts }) => {
  const action = { id: 'a1', displayName: 'Find work email', categories: [category], actionLabels: { direction }, outputsMultipleResults };
  getActions.mockResolvedValue({ data: { all: [action] } });
  api.getAction.mockResolvedValue({ data: action });
  saveActionColumn.mockResolvedValue({ data: { id: 'col-new' } });
  const refresh = vi.fn();
  const onEnrichmentAdded = vi.fn();
  render(<EnrichmentsTab {...props} allActions search="" onActionColumnSaved={refresh} onEnrichmentAdded={onEnrichmentAdded} />);
  fireEvent.click(await screen.findByRole('button', { name: action.displayName }));
  fireEvent.click(await screen.findByRole('button', { name: 'Create input column' }));
  expect(refresh).toHaveBeenCalledTimes(1);
  expect(onEnrichmentAdded).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: 'Save action' }));
  await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
  expect(onEnrichmentAdded).toHaveBeenCalledTimes(counts ? 1 : 0);
});

test('hosted: the header says whether the open action runs on TexAu credits', async () => {
  const onHeaderChange = vi.fn();
  for (const [pkg, want] of [
    [{ packageKey: 'texau-v3-package', isTexauProvided: true }, true],
    [{ packageKey: 'HubspotPackage' }, false],
  ] as const) {
    const action = { id: 'a1', displayName: 'Open me', package: pkg };
    getActions.mockReset().mockResolvedValue({ data: { all: [action] } });
    api.getAction.mockResolvedValue({ data: action });
    render(<EnrichmentsTab {...props} allActions onHeaderChange={onHeaderChange} search="" />);
    fireEvent.click(await screen.findByRole('button', { name: 'Open me' }));
    await vi.waitFor(() =>
      expect(onHeaderChange).toHaveBeenLastCalledWith(expect.objectContaining({ onTexauCredits: want }))
    );
    cleanup();
  }
});
