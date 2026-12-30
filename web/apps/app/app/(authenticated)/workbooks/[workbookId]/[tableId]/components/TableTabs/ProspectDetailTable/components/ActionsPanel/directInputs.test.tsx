import { cleanup, fireEvent, render, renderHook, screen, waitFor, within } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ApiActionCard, ApiActionDetailView, useSaveActionColumn } from './shared';
import { ActionFavoriteButton, useActionFavorites } from './actionFavorites';
import { toEditorValue } from '../../../MenuModalBody/EditColumnModal/ColumnBadgeEditor/serialization';

const caps = vi.hoisted(() => ({ richApiRequired: true }));
const flags = vi.hoisted(() => ({ v3: false, billing: false }));
const MONEY = 'Enrichments and AI run on TexAu credits. No provider keys needed.';

vi.mock('next/navigation', () => ({
  useParams: () => ({ workbookId: 'w1', tableId: 't1' }),
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => flags.v3 }));
vi.mock('react-redux', () => ({ useSelector: () => 'ws1' }));
vi.mock('@/store/selectors', () => ({ selectActiveWorkspaceId: () => 'ws1' }));
vi.mock('@/store/api/wave4Api', () => ({ useFillRatesQuery: () => ({ data: undefined }) }));
vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => flags.billing,
  useCapabilities: () => caps,
}));
vi.mock('@/hooks/useMoney', () => ({ useMoney: () => ({ moneyLine: MONEY }) }));
const createColumn = vi.fn();
vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({ getActionChoices: vi.fn(), createColumn }),
}));
vi.mock('@/services/tablesApi', () => ({ useTablesApi: () => ({ createTable: vi.fn() }) }));
vi.mock('@/services/integrationsApi', () => ({ useIntegrationsApi: () => ({ getConnectionsByPackageId: vi.fn() }) }));
vi.mock('@/services/apiClient', () => ({}));
vi.mock('@/hooks/useApiClient', () => ({ useApiClient: () => ({}) }));
vi.mock('@/hooks/useCredits', () => ({ useCredits: () => ({}) }));
vi.mock('@/env', () => ({ env: {} }));
vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({}),
  useUserComputed: () => ({ activeWorkspace: { id: 'ws1' } }),
}));
vi.mock('../../../MenuModalBody/EditColumnModal/ColumnBadgeEditor', () => ({
  SlateColumnBadgeEditor: (p: { value: string; placeholder: string; ariaLabel?: string }) => (
    <div data-testid="template-editor" data-value={p.value} aria-label={p.ariaLabel}>{p.placeholder}</div>
  ),
}));

afterEach(() => {
  cleanup();
  caps.richApiRequired = true;
  flags.v3 = false;
  flags.billing = false;
});

const col = { id: '11111111-1111-1111-1111-111111111111', name: 'Name', columnType: 'static' };
const render_ = (inputs: unknown[], extra: Record<string, unknown> = {}, actionExtra: Record<string, unknown> = {}) =>
  render(
    <ApiActionDetailView
      action={{ id: 'a1', name: 'Send', inputParameterSchema: inputs, outputParameterSchema: [], ...actionExtra } as never}
      existingColumns={[col] as never}
      {...(extra as object)}
    />
  );
const base = { optional: false, description: '', displayName: 'Message' };

test('direct string input renders the template editor, not the column select', () => {
  render_([{ ...base, name: 'text', type: 'string', input_type: 'direct' }]);
  expect(screen.getByTestId('template-editor').textContent).toBe('Type a value, or press / to insert a column');
  expect(screen.queryByLabelText('Column for Message')).toBeNull();
  expect(screen.getByLabelText('Value for Message')).toBe(screen.getByTestId('template-editor'));
});

test('string input without input_type still renders the column select', () => {
  render_([{ ...base, name: 'text', type: 'string' }]);
  expect(screen.queryByTestId('template-editor')).toBeNull();
  expect(screen.getByLabelText('Column for Message')).toBeTruthy();
});

test('verified RichAPI rates appear on action cards and in the edit view', () => {
  const action = {
    id: 'rich-profile-comments',
    actionKey: 'texau-profile-comments',
    displayName: 'Profile Comments',
    description: 'Get profile comments',
    package: { packageKey: 'texau-v3-package', displayName: 'RichAPI', isTexauProvided: true },
    inputParameterSchema: [],
    outputParameterSchema: [],
    pricingConfig: { credits: { basic: 1, success_only: false } },
  } as never;

  const view = render(<ApiActionCard action={action} onClick={() => undefined} />);
  expect(screen.getByText('RichAPI rate: 2 credits per call')).toBeTruthy();
  view.unmount();

  render(<ApiActionDetailView action={action} existingColumns={[]} />);
  expect(screen.getByText('RichAPI rate: 2 credits per call')).toBeTruthy();
});

test('the favorite star is a separate action and synchronizes between card lists', () => {
  const action = {
    id: 'email-finder-id',
    actionKey: 'email-finder',
    displayName: 'Email Finder Using LinkedIn URL (Waterfall)',
    description: 'Find professional email addresses.',
    pricingConfig: { credits: { basic: 5 } },
  } as never;
  const onPick = vi.fn();

  function CardList({ label }: { label: string }) {
    const favorites = useActionFavorites();
    return (
      <section aria-label={label}>
        <ApiActionCard action={action} onClick={onPick} favorite={
          <ActionFavoriteButton actionKey="email-finder" actionId="email-finder-id" favorites={favorites} />
        } />
      </section>
    );
  }

  const storageKey = 'texau.enrichment.favorites';
  // Previously saved favorites can use the action ID instead of its key.
  window.localStorage.setItem(storageKey, JSON.stringify(['email-finder-id']));
  try {
    render(<><CardList label="All" /><CardList label="Enrichments" /></>);
    const all = within(screen.getByRole('region', { name: 'All' }));
    const enrichments = within(screen.getByRole('region', { name: 'Enrichments' }));
    expect(all.getByText('5/row')).toBeTruthy();
    fireEvent.click(all.getByRole('button', { name: 'Remove from favorites' }));
    expect(onPick).not.toHaveBeenCalled();
    expect(enrichments.getByRole('button', { name: 'Add to favorites' })).toBeTruthy();
    fireEvent.click(enrichments.getByRole('button', { name: 'Add to favorites' }));
    expect(all.getByRole('button', { name: 'Remove from favorites' })).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(storageKey) ?? '[]')).toEqual(['email-finder']);
    fireEvent.click(all.getByRole('button', { name: 'Email Finder Using LinkedIn URL (Waterfall)' }));
    expect(onPick).toHaveBeenCalledOnce();
  } finally {
    window.localStorage.removeItem(storageKey);
  }
});

test('verified RichAPI rates are hidden in hosted mode', () => {
  caps.richApiRequired = false;
  const action = {
    id: 'rich-profile-comments',
    actionKey: 'texau-profile-comments',
    displayName: 'Profile Comments',
    description: 'Get profile comments',
    package: { packageKey: 'texau-v3-package', displayName: 'RichAPI', isTexauProvided: true },
    inputParameterSchema: [],
    outputParameterSchema: [],
    pricingConfig: { credits: { basic: 1, success_only: false } },
  } as never;

  render(<ApiActionCard action={action} onClick={() => undefined} />);
  expect(screen.queryByText(/RichAPI rate:/)).toBeNull();
});

test('hosted: only an action that runs on TexAu credits says no key is needed', () => {
  caps.richApiRequired = false;
  flags.v3 = true;
  flags.billing = true;
  const card = (pkg: object) =>
    render(
      <ApiActionCard
        action={{ id: 'a', displayName: 'Action', package: pkg, pricingConfig: { credits: { basic: 1 } } } as never}
        onClick={() => undefined}
      />
    );
  card({ packageKey: 'texau-v3-package', displayName: 'RichAPI', isTexauProvided: true });
  expect(screen.getByText(MONEY)).toBeTruthy();
  cleanup();
  card({ packageKey: 'HubspotPackage', displayName: 'HubSpot', isTexauProvided: false });
  expect(screen.queryByText(MONEY)).toBeNull();
});

test('boolean direct input keeps the plain input', () => {
  render_([{ ...base, name: 'flag', type: 'boolean', input_type: 'direct' }]);
  expect(screen.queryByTestId('template-editor')).toBeNull();
  expect(screen.getByLabelText('Value for Message')).toBeTruthy();
});

test('a saved plain column id loads as that column badge; other uuids stay text', () => {
  expect(toEditorValue(col.id, [col] as never)).toBe(`{{${col.id}}}`);
  expect(toEditorValue('22222222-2222-2222-2222-222222222222', [col] as never)).toBe('22222222-2222-2222-2222-222222222222');
  expect(toEditorValue('', [col] as never)).toBe('');
});

test('direct dynamic_select shows a text input and typing saves the typed value', async () => {
  const onSave = vi.fn();
  render_([{ ...base, name: 'channel', type: 'dynamic_select', input_type: 'direct' }], { onSave });
  const box = screen.getByPlaceholderText('Or type an ID') as HTMLInputElement;
  fireEvent.change(box, { target: { value: ' C0123456789 ' } });
  fireEvent.click(document.querySelector('[data-tour="action-save-btn"]') as HTMLButtonElement);
  await waitFor(() => expect(onSave).toHaveBeenCalled());
  expect(onSave.mock.calls[0][0].inputMapping.channel).toBe('C0123456789');
});

test('non-direct dynamic_select shows no text input', () => {
  render_([{ ...base, name: 'channel', type: 'dynamic_select' }]);
  expect(screen.queryByPlaceholderText('Or type an ID')).toBeNull();
});

test('a saved plain column id reaches the editor as a badge placeholder', () => {
  render_(
    [{ ...base, name: 'text', type: 'string', input_type: 'direct' }],
    { existingColumn: { id: 'c9', columnType: 'processor', processorConfig: { input_mapping: { text: col.id } } } }
  );
  expect(screen.getByTestId('template-editor').getAttribute('data-value')).toBe(`{{${col.id}}}`);
});

test('a data source action keeps the plain input in create mode', () => {
  render_([{ ...base, name: 'q', type: 'string', input_type: 'direct' }], {}, { outputsMultipleResults: true });
  expect(screen.queryByTestId('template-editor')).toBeNull();
  expect(screen.getByLabelText('Value for Message')).toBeTruthy();
});

test('a direct filter input does not get the template editor', () => {
  render_([{ ...base, name: 'f', type: 'filter', input_type: 'direct' }]);
  expect(screen.queryByTestId('template-editor')).toBeNull();
});

test('slack action shows Fields to include and hides Blocks under Advanced', () => {
  render_(
    [
      { ...base, name: 'text', type: 'string', input_type: 'direct' },
      { ...base, name: 'fields', type: 'string', input_type: 'direct', optional: true, displayName: 'Fields to include' },
      { ...base, name: 'blocks', type: 'string', input_type: 'direct', optional: true, displayName: 'Blocks' },
    ],
    {},
    { actionKey: 'slack-send-channel-message' }
  );
  expect(screen.getByText('Fields to include')).toBeTruthy();
  expect(screen.getByText('Advanced')).toBeTruthy();
  expect(screen.queryByLabelText('Value for Blocks')).toBeNull();
  expect(screen.queryByText(/Add more input fields/)).toBeNull();
  fireEvent.click(screen.getByText('Advanced'));
  expect(screen.getByLabelText('Value for Blocks')).toBeTruthy();
});

test('slack edit mode with a saved Blocks mapping opens Advanced and saves it', async () => {
  const onSave = vi.fn();
  render_(
    [
      { ...base, name: 'text', type: 'string', input_type: 'direct', optional: true },
      { ...base, name: 'blocks', type: 'array', input_type: 'column', optional: true, displayName: 'Blocks' },
    ],
    { onSave, existingColumn: { id: 'c9', columnType: 'processor', processorConfig: { input_mapping: { blocks: col.id } } } },
    { actionKey: 'slack-send-channel-message' }
  );
  expect(screen.getByLabelText('Column for Blocks')).toBeTruthy();
  fireEvent.click(document.querySelector('[data-tour="action-save-btn"]') as HTMLButtonElement);
  await waitFor(() => expect(onSave).toHaveBeenCalled());
  expect(onSave.mock.calls[0][0].inputMapping.blocks).toBe(col.id);
});

// The column select has no empty option, so without a remove button a mapped Blocks column
// could never be taken off and the picked fields would never be sent.
test('slack edit mode can remove a saved Blocks mapping', async () => {
  const onSave = vi.fn();
  render_(
    [
      { ...base, name: 'text', type: 'string', input_type: 'direct', optional: true },
      { ...base, name: 'blocks', type: 'array', input_type: 'column', optional: true, displayName: 'Blocks' },
    ],
    { onSave, existingColumn: { id: 'c9', columnType: 'processor', processorConfig: { input_mapping: { blocks: col.id } } } },
    { actionKey: 'slack-send-channel-message' }
  );
  fireEvent.click(screen.getByLabelText('Remove Blocks'));
  fireEvent.click(document.querySelector('[data-tour="action-save-btn"]') as HTMLButtonElement);
  await waitFor(() => expect(onSave).toHaveBeenCalled());
  expect(onSave.mock.calls[0][0].inputMapping.blocks).toBeUndefined();
});

test('a list action with no inputs saves an empty mapping', async () => {
  const onSave = vi.fn();
  render_([], { onSave }, { displayName: 'List Campaigns' });
  fireEvent.click(document.querySelector('[data-tour="action-save-btn"]') as HTMLButtonElement);
  await waitFor(() => expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ inputMapping: {} })));
});

test('adding the same action twice keeps separate input mappings', async () => {
  const { result } = renderHook(() => useSaveActionColumn('t1'));
  for (const email of ['work', 'personal']) {
    await result.current.saveActionColumn({ id: 'verify' } as never, {
      inputMapping: { email }, selectedOutputs: [], autoTrigger: false,
    });
  }
  expect(createColumn.mock.calls.map(([, column]) => column.processorConfig.input_mapping))
    .toEqual([{ email: 'work' }, { email: 'personal' }]);
});
