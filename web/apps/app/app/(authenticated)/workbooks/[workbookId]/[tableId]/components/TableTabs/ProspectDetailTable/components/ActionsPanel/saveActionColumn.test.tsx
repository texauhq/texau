import { act, cleanup, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { LINKEDIN_EMAIL_ACTION_KEY, WORK_EMAIL_TEMPLATE_ID } from '@/lib/richapi';
import { actionRequiresCrmAccount, ApiActionDetailView, useSaveActionColumn } from './shared';

const createColumn = vi.fn();
const updateColumn = vi.fn();
const getWorkspaceTable = vi.fn();
const updateColumnsVisibility = vi.fn();
const getProviders = vi.fn();
const createTable = vi.fn();
const getWorkbook = vi.fn();
const caps = { richApiRequired: false };
let maxColumnsPerTable: number | undefined;

vi.mock('next/navigation', () => ({
  useParams: () => ({ workbookId: 'w1', tableId: 't1' }),
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => false }));
vi.mock('react-redux', () => ({
  useSelector: (selector: { name: string }) => selector.name === 'selectSubscription'
    ? { entitlements: { maxColumnsPerTable } }
    : 'ws1',
}));
vi.mock('@/store/selectors', () => ({ selectActiveWorkspaceId: () => 'ws1' }));
vi.mock('@/store/api/wave4Api', () => ({ useFillRatesQuery: () => ({ data: undefined }) }));
vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => maxColumnsPerTable !== undefined,
  useCapabilities: () => caps,
}));
vi.mock('@/hooks/useMoney', () => ({ useMoney: () => ({ format: (n: number) => String(n) }) }));
vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({ createColumn, updateColumn, getWorkspaceTable, updateColumnsVisibility }),
}));
vi.mock('@/services/tablesApi', () => ({ useTablesApi: () => ({ createTable }) }));
vi.mock('@/services/workbooksApi', () => ({ useWorkbooksApi: () => ({ getWorkbook, isAuthReady: true }) }));
vi.mock('@/services/integrationsApi', () => ({ useIntegrationsApi: () => ({ getConnectionsByPackageId: vi.fn(), getProviders }) }));
vi.mock('@/services/apiClient', () => ({}));
vi.mock('@/hooks/useApiClient', () => ({ useApiClient: () => ({}) }));
vi.mock('@/hooks/useCredits', () => ({ useCredits: () => ({}) }));
vi.mock('@/env', () => ({ env: {} }));
vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({}),
  useUserComputed: () => ({ activeWorkspace: { id: 'ws1' } }),
}));
vi.mock('../../../MenuModalBody/EditColumnModal/ColumnBadgeEditor', () => ({ SlateColumnBadgeEditor: () => null }));

beforeEach(() => {
  caps.richApiRequired = false;
  maxColumnsPerTable = undefined;
  getProviders.mockResolvedValue({ data: [] });
  getWorkbook.mockResolvedValue({ tables: [] });
  createColumn.mockResolvedValue({ data: { id: 'parent' } });
  getWorkspaceTable.mockResolvedValue({
    data: {
      columns: [
        { id: 'p1', parentColumnId: 'parent', columnType: 'processor' },
        { id: 'p2', parentColumnId: 'parent', columnType: 'processor' },
        { id: 's1', parentColumnId: 'parent', columnType: 'static' },
        { id: 'other', parentColumnId: 'x', columnType: 'processor' },
        { id: 'parent', parentColumnId: null, columnType: 'derived' },
      ],
    },
  });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const config = {
  selectedOutputs: ['email'],
  inputMapping: { linkedin_url: '{{col_1}}' },
  autoTrigger: false,
  columnOrder: 3,
};
const save = async (action: Record<string, unknown>) => {
  const { result } = renderHook(() => useSaveActionColumn('t1'));
  await act(async () => {
    await result.current.saveActionColumn(action as never, config as never);
  });
};

test('LinkedIn email finder creates the Work Email waterfall and hides the provider columns', async () => {
  await save({ id: 'a1', actionKey: LINKEDIN_EMAIL_ACTION_KEY, displayName: 'Email Finder Using LinkedIn Url' });
  expect(createColumn).toHaveBeenCalledTimes(1);
  const [tableId, body] = createColumn.mock.calls[0];
  expect(tableId).toBe('t1');
  expect(body).toMatchObject({
    displayName: 'Work Email',
    columnType: 'processor',
    dataType: 'text',
    waterfallTemplateId: WORK_EMAIL_TEMPLATE_ID,
    columnOrder: 3,
    processorConfig: { input_mapping: { linkedin_url: '{{col_1}}' } },
  });
  expect(body.actionId).toBeUndefined();
  expect(body.accountId).toBeUndefined();
  expect(getWorkspaceTable).toHaveBeenCalledWith('t1');
  expect(updateColumnsVisibility).toHaveBeenCalledWith('t1', { isVisible: false, columnIds: ['p1', 'p2'] });
});

test('other actions still create a single action column and leave visibility alone', async () => {
  await save({ id: 'a2', actionKey: 'something-else', displayName: 'Thing' });
  const body = createColumn.mock.calls[0][1];
  expect(body.actionId).toBe('a2');
  expect(body.waterfallTemplateId).toBeUndefined();
  expect(updateColumnsVisibility).not.toHaveBeenCalled();
});

test('a failed provider-hiding call does not reject the save', async () => {
  updateColumnsVisibility.mockRejectedValueOnce(new Error('boom'));
  const spy = vi.spyOn(console, 'error').mockImplementation(() => {});
  await expect(save({ id: 'a1', actionKey: LINKEDIN_EMAIL_ACTION_KEY, displayName: 'x' })).resolves.toBeUndefined();
  expect(createColumn).toHaveBeenCalledTimes(1);
  expect(spy).toHaveBeenCalled();
  spy.mockRestore();
});

const linkedin = { id: 'a1', actionKey: LINKEDIN_EMAIL_ACTION_KEY, displayName: 'Email Finder Using LinkedIn Url' };

test('hosted with an own verified RichAPI key still gets the waterfall on TexAu credits', async () => {
  getProviders.mockResolvedValue({
    data: [{ packageKey: 'richapi', isConnected: true, connectionStatus: 'verified' }],
  });
  await save(linkedin);
  const body = createColumn.mock.calls[0][1];
  expect(body.actionId).toBeUndefined();
  expect(body.waterfallTemplateId).toBe(WORK_EMAIL_TEMPLATE_ID);
  expect(getProviders).not.toHaveBeenCalled();
});

test('self-hosted keeps the waterfall without consulting providers', async () => {
  caps.richApiRequired = true;
  await save(linkedin);
  expect(createColumn.mock.calls[0][1].waterfallTemplateId).toBe(WORK_EMAIL_TEMPLATE_ID);
  expect(getProviders).not.toHaveBeenCalled();
});

test('actionRequiresCrmAccount: TexAu-provided package needs no account on hosted only', () => {
  const lead = { categories: ['integration', 'enrichment'], package: { isTexauProvided: true } } as never;
  expect(actionRequiresCrmAccount(lead, true)).toBe(true);
  expect(actionRequiresCrmAccount(lead, false)).toBe(false);
  const ark = { categories: ['integration'], package: { packageKey: 'ai-ark', isTexauProvided: false } } as never;
  expect(actionRequiresCrmAccount(ark, true)).toBe(true);
  expect(actionRequiresCrmAccount(ark, false)).toBe(false);
  expect(actionRequiresCrmAccount({ categories: ['crm'], package: { isTexauProvided: false } } as never, false)).toBe(true);
});

test('accepts empty input mappings for actions with no required fields', async () => {
  const { result } = renderHook(() => useSaveActionColumn('t1'));
  const action = {
    id: 'a3',
    actionKey: 'slack-list-channels',
    displayName: 'List Channels',
    inputParameterSchema: [{ name: 'limit', type: 'number', optional: true, defaultValue: 100 }],
    outputParameterSchema: [{ name: 'channel_id' }],
  } as never;

  await act(async () => {
    await result.current.saveActionColumn(action, { ...config, selectedOutputs: ['channel_id'], inputMapping: {} });
  });

  expect(createColumn).toHaveBeenCalledWith('t1', expect.objectContaining({
    actionId: 'a3',
    processorConfig: expect.objectContaining({ input_mapping: {}, output_mapping: { channel_id: true } }),
  }));
});


test('shows missing required inputs beside the control', () => {
  render(<ApiActionDetailView
    action={{ id: 'a4', displayName: 'Campaign', inputParameterSchema: [{ name: 'campaign', type: 'text', displayName: 'Campaign ID' }] } as never}
    existingColumns={[]}
    onSave={vi.fn()}
  />);
  expect(screen.getByText('Campaign ID is required.')).toBeTruthy();
  expect((screen.getByRole('button', { name: /^Save$/ }) as HTMLButtonElement).disabled).toBe(true);
});

test('exposes a field validation error and keeps a service outage separate', async () => {
  const { result } = renderHook(() => useSaveActionColumn('t1'));
  const action = { id: 'a4', actionKey: 'campaign', displayName: 'Campaign' } as never;
  const validation = {
    status: 400, code: 'VALIDATION_FAILED', message: 'Campaign ID is invalid.',
    data: { field: 'input_mapping.campaign' },
  };
  createColumn.mockRejectedValueOnce(validation);
  await act(async () => {
    await expect(result.current.saveActionColumn(action, config)).rejects.toBe(validation);
  });
  expect(result.current).toHaveProperty('saveError', {
    actionId: 'a4', field: 'input_mapping.campaign', message: 'Campaign ID is invalid.',
  });
  const outage = { status: 503, message: 'Service unavailable.' };
  createColumn.mockRejectedValueOnce(outage);
  await act(async () => {
    await expect(result.current.saveActionColumn(action, config)).rejects.toBe(outage);
  });
  expect(result.current).toHaveProperty('saveError', null);
});

test('[QA22] a pending submit cannot save a second copy, but a later submit can', async () => {
  let finish!: () => void;
  const onSave = vi.fn().mockImplementationOnce(() => new Promise<void>(resolve => { finish = resolve; }));
  render(<ApiActionDetailView
    action={{ id: 'tool', displayName: 'Tool', outputParameterSchema: [{ name: 'result' }] } as never}
    existingColumns={[]}
    onSave={onSave}
  />);

  const saveButton = screen.getByRole('button', { name: /^Save$/ });
  fireEvent.click(saveButton);
  fireEvent.click(saveButton);
  expect(onSave).toHaveBeenCalledTimes(1);

  await act(async () => finish());
  fireEvent.click(saveButton);
  expect(onSave).toHaveBeenCalledTimes(2);
});

test('[QA09] reuses saved target fields after a failed field and a failed source save', async () => {
  const { result } = renderHook(() => useSaveActionColumn('t1'));
  const action = {
    id: 'list',
    outputParameterSchema: [{ name: 'id' }, { name: 'name' }, { name: 'topic' }],
  } as never;
  const targetConfig = { ...config, targetTableId: 'target', selectedOutputs: ['id', 'name', 'topic'] };
  const failedField = new Error('Second target field failed');
  const failedSource = new Error('Source save failed');
  let rejectName = true;
  let rejectSource = true;
  createColumn.mockImplementation(async (tableId: string, payload: { displayName: string }) => {
    if (tableId === 'target' && payload.displayName === 'name' && rejectName) {
      rejectName = false;
      throw failedField;
    }
    if (tableId === 't1' && rejectSource) {
      rejectSource = false;
      throw failedSource;
    }
    return { data: { id: tableId === 'target' ? `saved-${payload.displayName}` : 'source' } };
  });

  await act(async () => {
    await expect(result.current.saveActionColumn(action, targetConfig)).rejects.toBe(failedField);
    await expect(result.current.saveActionColumn(action, targetConfig)).rejects.toBe(failedSource);
    await expect(result.current.saveActionColumn(action, targetConfig)).resolves.toEqual({ data: { id: 'source' } });
  });

  expect(createColumn.mock.calls.filter(([id]) => id === 'target').map(([, payload]) => payload.displayName))
    .toEqual(['id', 'name', 'name', 'topic']);
  expect(createColumn).toHaveBeenLastCalledWith('t1', expect.objectContaining({
    processorConfig: expect.objectContaining({
      output_mapping: {
        id: { tableInstanceId: 'target', columnId: 'saved-id' },
        name: { tableInstanceId: 'target', columnId: 'saved-name' },
        topic: { tableInstanceId: 'target', columnId: 'saved-topic' },
      },
    }),
  }));
});

test('[QA09] a deferred new table emits its saved ID and is reused when retrying the form', async () => {
  const target = { id: 'target', name: 'Table 2', workbookId: 'w1' };
  const creation = vi.fn();
  const onSave = vi.fn();
  createTable.mockResolvedValue({ data: target });
  window.addEventListener('texau:table-created', creation);

  try {
    render(<ApiActionDetailView
      action={{
        id: 'list',
        actionLabels: { isProcessorMultiOutput: true },
        outputParameterSchema: [{ name: 'id' }, { name: 'name' }, { name: 'topic' }],
      } as never}
      existingColumns={[]}
      onSave={onSave}
    />);
    fireEvent.click(await screen.findByRole('button', { name: 'Create New Table' }));
    expect(createTable).not.toHaveBeenCalled();
    expect(screen.getByText('Table 2 will be created on save.')).toBeTruthy();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save' })));
    expect(creation).toHaveBeenCalledOnce();
    expect((creation.mock.calls[0][0] as CustomEvent).detail).toEqual({ workbookId: 'w1', table: target });

    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save' })));
    expect(createTable).toHaveBeenCalledOnce();
    expect(onSave.mock.calls.map(([saved]) => saved.targetTableId)).toEqual(['target', 'target']);
  } finally {
    window.removeEventListener('texau:table-created', creation);
  }
});

test('[QA09] a new draft does not claim columns from an abandoned draft', async () => {
  const { result } = renderHook(() => useSaveActionColumn('t1'));
  const action = { id: 'list', outputParameterSchema: [{ name: 'id' }] } as never;
  const targetConfig = { ...config, targetTableId: 'target', selectedOutputs: ['id'] };
  createColumn
    .mockResolvedValueOnce({ data: { id: 'first-target-field' } })
    .mockRejectedValueOnce(new Error('Source save failed'))
    .mockResolvedValueOnce({ data: { id: 'second-target-field' } })
    .mockResolvedValueOnce({ data: { id: 'source' } });
  const abandoned = { ...targetConfig, draftId: 'abandoned' };
  const newDraft = { ...targetConfig, draftId: 'new' };

  await act(async () => {
    await expect(result.current.saveActionColumn(action, abandoned)).rejects.toThrow('Source save failed');
    await result.current.saveActionColumn(action, newDraft);
  });

  expect(createColumn).toHaveBeenLastCalledWith('t1', expect.objectContaining({
    processorConfig: expect.objectContaining({
      output_mapping: { id: { tableInstanceId: 'target', columnId: 'second-target-field' } },
    }),
  }));
});

test('[QA09] Select all adds each eligible output once and allows removing one before save', async () => {
  const onSave = vi.fn();
  render(<ApiActionDetailView
    action={{ id: 'tool', outputParameterSchema: [
      { name: 'id', displayName: 'ID' },
      { name: 'name', displayName: 'Name', optional: true },
      { name: 'topic', displayName: 'Topic', optional: true },
      { name: 'name', displayName: 'Duplicate name', optional: true },
      { name: 'disabled', displayName: 'Disabled', optional: true, disabled: true },
    ] } as never}
    existingColumns={[]}
    onSave={onSave}
  />);

  fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
  expect(screen.getByText('3 selected')).toBeTruthy();
  expect(screen.queryByText('Duplicate name')).toBeNull();
  expect(screen.queryByText('Disabled')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Remove Topic' }));
  expect(screen.getByText('2 selected')).toBeTruthy();
  await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save' })));
  expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ selectedOutputs: ['id', 'name'] }));
});

test('[QA09] Select all respects the plan capacity and still allows deselection', () => {
  maxColumnsPerTable = 3;
  render(<ApiActionDetailView
    action={{ id: 'tool', outputParameterSchema: [
      { name: 'id', displayName: 'ID' },
      { name: 'name', displayName: 'Name', optional: true },
      { name: 'topic', displayName: 'Topic', optional: true },
    ] } as never}
    existingColumns={[{ id: 'input', columnType: 'static' } as never]}
    onSave={vi.fn()}
  />);
  expect(screen.getByText('1 selected')).toBeTruthy();
  expect((screen.getByRole('button', { name: 'Select all' }) as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'Remove ID' }));
  fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
  expect(screen.getByText('1 selected')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Add output fields' }));
  expect((screen.getByRole('button', { name: 'Topic' }) as HTMLButtonElement).disabled).toBe(true);
});

test('a full workbook still allows an existing output table but no eleventh table', async () => {
  getWorkbook.mockResolvedValue({ tables: Array.from({ length: 10 }, (_, i) => ({
    id: `t${i + 1}`, name: `Table ${i + 1}`,
  })) });
  render(<ApiActionDetailView
    action={{ id: 'list', actionLabels: { isProcessorMultiOutput: true }, outputParameterSchema: [{ name: 'id' }] } as never}
    existingColumns={[]}
    onSave={vi.fn()}
  />);
  expect((await screen.findByRole('button', { name: 'Create New Table' }) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByText(/limit of 10 tables/i)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Table 2' }));
  expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(false);
  expect(createTable).not.toHaveBeenCalled();
});

test('warns on a repeated action ID only when adding a column', () => {
  const action = { id: 'a4', displayName: 'Campaign', inputParameterSchema: [] } as never;
  const column = { id: 'c1', displayName: 'Renamed', columnType: 'processor', actionId: 'a4' } as never;
  const props = { action, existingColumns: [column], onSave: vi.fn() };
  const { rerender } = render(<ApiActionDetailView {...props} />);
  expect(screen.getByText(/This table already uses Campaign/)).toBeTruthy();
  rerender(<ApiActionDetailView {...props} existingColumn={column} />);
  expect(screen.queryByText(/This table already uses/)).toBeNull();
  rerender(<ApiActionDetailView {...props} existingColumns={[{ id: 'c2', displayName: 'Campaign', actionId: 'a5' } as never]} />);
  expect(screen.queryByText(/This table already uses/)).toBeNull();
});
