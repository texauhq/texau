import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { Action } from '@/services/types';
import { DataSourceDetail } from './DataSourceDetail';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const integrationsApi = vi.hoisted(() => ({
  getConnectionsByPackageId: vi.fn(),
  getProviders: vi.fn(),
  addApiKey: vi.fn(),
  isAuthReady: true,
}));

const tablesApi = vi.hoisted(() => ({
  createColumn: vi.fn(),
  updateColumn: vi.fn(),
  getActionChoices: vi.fn(),
  runTable: vi.fn(),
  getWorkspaceTable: vi.fn(),
  deleteColumn: vi.fn(),
}));

const toastMock = vi.hoisted(() => {
  const fn = vi.fn() as ReturnType<typeof vi.fn> & {
    success: ReturnType<typeof vi.fn>;
    error: ReturnType<typeof vi.fn>;
  };
  fn.success = vi.fn();
  fn.error = vi.fn();
  return fn;
});

const richApi = vi.hoisted(() => ({ status: 'missing' }));
vi.mock('@/hooks/useRichApiConnected', () => ({ useRichApiConnected: () => richApi.status }));

const caps = vi.hoisted(() => ({ richApiRequired: true }));

vi.mock('@/providers/CapabilitiesProvider', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/providers/CapabilitiesProvider')>();
  return { ...actual, useCapabilities: () => ({ ...actual.useCapabilities(), richApiRequired: caps.richApiRequired }) };
});

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => integrationsApi,
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => tablesApi,
}));

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({
    user: {
      id: 'user-1',
      Workspace: [{ orgId: 'org-fallback' }],
    },
  }),
  useUserComputed: () => ({
    activeWorkspace: {
      id: 'ws-1',
      orgId: 'org-active',
    },
  }),
}));

vi.mock('@repo/design-system/lib/utils', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@repo/design-system/lib/utils')>();
  return {
    ...actual,
    toast: toastMock,
  };
});

const leadSearchActionBase: Action = {
  id: '019df74c-bcc3-71f0-af88-76b0b0d96ddb',
  actionKey: 'texau-lead-search',
  actionName: 'texau-lead-search',
  displayName: 'Lead Search',
  description: 'Search 400M+ B2B decision-makers using your own AI Ark API key.',
  packageId: '019e0001-0000-7000-8000-000000000001',
  version: 1,
  iconUrl: '',
  documentationUrl: null,
  categories: ['integration', 'enrichment'],
  outputsMultipleResults: true,
  inputParameterSchema: [
    {
      name: 'job_titles',
      type: 'string',
      optional: false,
      displayName: 'Job Title',
      description: 'Job titles to search for',
    },
    {
      name: 'limit',
      type: 'number',
      optional: false,
      defaultValue: 25,
      displayName: 'Max Results',
      description: 'Maximum number of leads',
    } as any,
    {
      name: 'locations',
      type: 'string',
      optional: true,
      displayName: 'Location',
    },
  ],
  outputParameterSchema: [
    {
      name: 'linkedin_url',
      type: 'string',
      optional: false,
      outputPath: '$.content[*].link.linkedin',
      displayName: 'LinkedIn URL',
    },
    {
      name: 'full_name',
      type: 'string',
      optional: true,
      outputPath: '$.content[*].profile.full_name',
      displayName: 'Full Name',
    },
    {
      name: 'headline',
      type: 'string',
      optional: true,
      outputPath: '$.content[*].profile.headline',
      displayName: 'Headline',
    },
  ],
  pricingConfig: {
    credits: { basic: 0, success_only: false },
    rate_limit_per_minute: 300,
    rate_limit_per_day: 10000,
  },
  actionLabels: { requiresApiKey: true } as any,
  isPublic: true,
  isActive: true,
};

afterEach(cleanup);

beforeEach(() => {
  richApi.status = 'missing';
  caps.richApiRequired = true;
  integrationsApi.getConnectionsByPackageId.mockReset();
  integrationsApi.getProviders.mockReset();
  integrationsApi.addApiKey.mockReset();
  tablesApi.createColumn.mockReset();
  tablesApi.updateColumn.mockReset();
  tablesApi.getActionChoices.mockReset();
  tablesApi.runTable.mockReset();
  tablesApi.getWorkspaceTable.mockReset();
  tablesApi.deleteColumn.mockReset();
  toastMock.mockReset();
  toastMock.success.mockReset();
  toastMock.error.mockReset();

  integrationsApi.getConnectionsByPackageId.mockResolvedValue({ data: [] });
  integrationsApi.getProviders.mockResolvedValue({
    data: [
      {
        id: '019e0001-0000-7000-8000-000000000001',
        packageKey: 'ai-ark',
        displayName: 'AI Ark',
        isConnected: false,
        authConfig: {
          type: 'api_key',
          fields: [
            {
              name: 'X-TOKEN',
              type: 'password',
              label: 'API Key',
              required: true,
              placement: 'header',
              description: 'Get your API key from https://app.ai-ark.com',
              placeholder: 'Enter your AI Ark API key',
            },
          ],
        },
      },
    ],
  });
  tablesApi.getWorkspaceTable.mockResolvedValue({ data: { columns: [] } });
});

describe('DataSourceDetail', () => {
  const texauProvided = {
    ...leadSearchActionBase,
    package: { id: leadSearchActionBase.packageId, packageKey: 'ai-ark', displayName: 'AI Ark', isTexauProvided: true },
  } as unknown as Action;

  test('self-hosted: a TexAu-provided AI Ark package still asks for the account', async () => {
    render(<DataSourceDetail action={texauProvided} tableId="table-1" tableColumns={[]} onSave={vi.fn()} />);
    expect(await screen.findByText(/Connect AI Ark API key/i)).toBeTruthy();
  });

  test('[QA26] hosted identifies the TexAu account and omits the personal key prompt', async () => {
    caps.richApiRequired = false;
    render(<DataSourceDetail action={texauProvided} tableId="table-1" tableColumns={[]} onSave={vi.fn()} />);
    expect(await screen.findByText('Lead Search uses TexAu’s account.')).toBeTruthy();
    expect(screen.queryByText(/Connect AI Ark API key/i)).toBeNull();
    expect(integrationsApi.getConnectionsByPackageId).not.toHaveBeenCalled();
  });

  test.each([
    ['the package is not marked TexAu-provided', { packageKey: 'ai-ark', displayName: 'AI Ark', isTexauProvided: false }],
    ['the action has no package', undefined],
  ])('hosted never asks for an AI Ark key when %s', async (_name, pkg) => {
    caps.richApiRequired = false;
    render(
      <DataSourceDetail
        action={{ ...leadSearchActionBase, package: pkg } as unknown as Action}
        tableId="table-1"
        tableColumns={[]}
        onSave={vi.fn()}
      />
    );
    expect(await screen.findByText('Lead Search uses TexAu’s account.')).toBeTruthy();
    expect(screen.queryByText(/AI Ark API key|Account required/i)).toBeNull();
  });

  test('[QA26] unavailable hosted action cannot be run or prompt for a key', () => {
    caps.richApiRequired = false;
    render(<DataSourceDetail action={{ ...texauProvided, isActive: false }} tableId="table-1" tableColumns={[]} onSave={vi.fn()} />);
    expect(screen.getByText('Lead Search is unavailable.')).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.queryByText(/Connect AI Ark API key/i)).toBeNull();
  });

  test('renders inline AI Ark API key connection when not connected, connects via addApiKey, and passes accountId on save', async () => {
    const onSave = vi.fn();
    integrationsApi.addApiKey
      .mockRejectedValueOnce(Object.assign(new Error('Unauthorized'), { status: 401 }))
      .mockResolvedValueOnce({
        message: 'Connected successfully',
        data: {
          id: 'conn-ai-ark-1',
          packageId: leadSearchActionBase.packageId,
          packageKey: 'ai-ark',
          providerName: 'AI Ark',
          keyName: 'AI Ark key',
          description: '',
          authType: 'api_key',
          isActive: true,
          verificationStatus: 'verified',
          lastVerifiedAt: '2026-12-08T00:00:00Z',
          createdAt: '2026-12-08T00:00:00Z',
          updatedAt: '2026-12-08T00:00:00Z',
        },
      });

    tablesApi.createColumn.mockResolvedValue({
      data: { id: 'col-lead-1', displayName: 'Lead Search Data' },
    });
    tablesApi.runTable.mockResolvedValue({
      data: [{ jobId: 'job-lead-1', rowCount: 1 }],
    });

    // Action payload mirrors GET /actions/:id (where `package` is stripped on the wire)
    render(
      <DataSourceDetail
        action={leadSearchActionBase}
        tableId="table-1"
        tableColumns={[]}
        initialFormValues={{ job_titles: 'CTO', limit: '25' }}
        onSave={onSave}
      />
    );

    const keyInput = await screen.findByPlaceholderText('Enter your AI Ark API key');
    expect(screen.getByText(/Connect AI Ark API key/i)).toBeTruthy();

    const saveBtn = screen.getByRole('button', { name: /^Save$/i }) as HTMLButtonElement;
    expect(saveBtn.disabled).toBe(true);

    // Invalid key shows inline error
    fireEvent.change(keyInput, { target: { value: 'bad-key' } });
    fireEvent.click(screen.getByRole('button', { name: /Save & connect/i }));

    expect(await screen.findByText(/AI Ark did not accept this key/i)).toBeTruthy();
    expect(saveBtn.disabled).toBe(true);

    // Valid key connects and unlocks Save
    fireEvent.change(keyInput, { target: { value: 'ark-valid-key' } });
    fireEvent.click(screen.getByRole('button', { name: /Save & connect/i }));

    await waitFor(() => {
      expect(integrationsApi.addApiKey).toHaveBeenLastCalledWith({
        packageId: leadSearchActionBase.packageId,
        credentials: { api_key: 'ark-valid-key' },
        keyName: 'AI Ark key',
      });
    });

    expect(await screen.findByText(/AI Ark · AI Ark key/i)).toBeTruthy();
    await waitFor(() => expect(saveBtn.disabled).toBe(false));

    fireEvent.click(saveBtn);

    await waitFor(() => {
      expect(tablesApi.createColumn).toHaveBeenCalledWith(
        'table-1',
        expect.objectContaining({
          actionId: leadSearchActionBase.id,
          accountId: 'conn-ai-ark-1',
        })
      );
      expect(tablesApi.runTable).toHaveBeenCalledWith('table-1', {
        organizationId: 'org-active',
        userId: 'user-1',
        targetType: 'column',
        columnIds: ['col-lead-1'],
        jobType: 'table_execution',
      });
      expect(onSave).toHaveBeenCalledWith('table-1', {
        columnId: 'col-lead-1',
        jobId: 'job-lead-1',
      });
    });
  });

  test('does not navigate via onSave when runTable fails, surfaces error, and retries runTable without recreating table/column', async () => {
    integrationsApi.getConnectionsByPackageId.mockResolvedValue({
      data: [
        {
          id: 'conn-ai-ark-1',
          packageId: leadSearchActionBase.packageId,
          packageKey: 'ai-ark',
          providerName: 'AI Ark',
          keyName: 'AI Ark key',
          description: '',
          authType: 'api_key',
          isActive: true,
          verificationStatus: 'verified',
          lastVerifiedAt: '2026-12-08T00:00:00Z',
          expiresAt: '',
          createdAt: '2026-12-08T00:00:00Z',
          updatedAt: '2026-12-08T00:00:00Z',
        },
      ],
    });

    const resolveTableId = vi.fn().mockResolvedValue('deferred-table-1');
    const onSave = vi.fn();

    tablesApi.createColumn.mockResolvedValue({
      data: { id: 'col-lead-1', displayName: 'Lead Search Data' },
    });
    tablesApi.runTable
      .mockRejectedValueOnce(new Error('Provider quota exceeded'))
      .mockResolvedValueOnce({
        data: [{ jobId: 'job-retry-1', rowCount: 1 }],
      });

    render(
      <DataSourceDetail
        action={leadSearchActionBase}
        tableId=""
        tableColumns={[]}
        resolveTableId={resolveTableId}
        initialFormValues={{ job_titles: 'CTO', limit: '25' }}
        onSave={onSave}
      />
    );

    const saveBtn = (await screen.findByRole('button', { name: /^Save$/i })) as HTMLButtonElement;
    await waitFor(() => expect(saveBtn.disabled).toBe(false));

    fireEvent.click(saveBtn);

    // Inline error shown, onSave NOT called
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(/Provider quota exceeded/i);
    expect(onSave).not.toHaveBeenCalled();
    expect(toastMock.error).toHaveBeenCalled();

    // Retry only re-runs runTable against the already created column
    fireEvent.click(screen.getByRole('button', { name: /Retry run|Save/i }));

    await waitFor(() => {
      expect(resolveTableId).toHaveBeenCalledTimes(1);
      expect(tablesApi.createColumn).toHaveBeenCalledTimes(1);
      expect(tablesApi.runTable).toHaveBeenCalledTimes(2);
      expect(onSave).toHaveBeenCalledWith('deferred-table-1', {
        columnId: 'col-lead-1',
        jobId: 'job-retry-1',
      });
    });
  });

  test('surfaces error and stays open when runTable returns no job IDs', async () => {
    integrationsApi.getConnectionsByPackageId.mockResolvedValue({
      data: [
        {
          id: 'conn-ai-ark-1',
          packageId: leadSearchActionBase.packageId,
          packageKey: 'ai-ark',
          providerName: 'AI Ark',
          keyName: 'AI Ark key',
          description: '',
          authType: 'api_key',
          isActive: true,
          verificationStatus: 'verified',
          lastVerifiedAt: '2026-12-08T00:00:00Z',
          expiresAt: '',
          createdAt: '2026-12-08T00:00:00Z',
          updatedAt: '2026-12-08T00:00:00Z',
        },
      ],
    });

    const onSave = vi.fn();
    tablesApi.createColumn.mockResolvedValue({
      data: { id: 'col-lead-1', displayName: 'Lead Search Data' },
    });
    tablesApi.runTable.mockResolvedValue({ data: [] });

    render(
      <DataSourceDetail
        action={leadSearchActionBase}
        tableId="table-1"
        tableColumns={[]}
        initialFormValues={{ job_titles: 'CTO', limit: '25' }}
        onSave={onSave}
      />
    );

    const saveBtn = (await screen.findByRole('button', { name: /^Save$/i })) as HTMLButtonElement;
    await waitFor(() => expect(saveBtn.disabled).toBe(false));

    fireEvent.click(saveBtn);

    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(/no job was scheduled/i);
    expect(onSave).not.toHaveBeenCalled();
  });

  test('persists edited inputs and outputs via updateColumn before retrying runTable', async () => {
    integrationsApi.getConnectionsByPackageId.mockResolvedValue({
      data: [
        {
          id: 'conn-ai-ark-1',
          packageId: leadSearchActionBase.packageId,
          packageKey: 'ai-ark',
          providerName: 'AI Ark',
          keyName: 'AI Ark key',
          description: '',
          authType: 'api_key',
          isActive: true,
          verificationStatus: 'verified',
          lastVerifiedAt: '2026-12-08T00:00:00Z',
          expiresAt: '',
          createdAt: '2026-12-08T00:00:00Z',
          updatedAt: '2026-12-08T00:00:00Z',
        },
      ],
    });

    const resolveTableId = vi.fn().mockResolvedValue('deferred-table-1');
    const onSave = vi.fn();

    tablesApi.createColumn.mockResolvedValue({
      data: { id: 'col-lead-1', displayName: 'Lead Search Data' },
    });
    tablesApi.updateColumn.mockResolvedValue({
      data: { id: 'col-lead-1', displayName: 'Lead Search Data' },
    });
    tablesApi.runTable
      .mockRejectedValueOnce(new Error('Invalid filter query'))
      .mockResolvedValueOnce({
        data: [{ jobId: 'job-retry-edited', rowCount: 1 }],
      });

    render(
      <DataSourceDetail
        action={leadSearchActionBase}
        tableId=""
        tableColumns={[]}
        resolveTableId={resolveTableId}
        initialFormValues={{ job_titles: 'CTO', limit: '25' }}
        onSave={onSave}
      />
    );

    const saveBtn = (await screen.findByRole('button', { name: /^Save$/i })) as HTMLButtonElement;
    await waitFor(() => expect(saveBtn.disabled).toBe(false));

    fireEvent.click(saveBtn);

    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(/Invalid filter query/i);
    expect(onSave).not.toHaveBeenCalled();

    // Edit input field and toggle an optional output before clicking Retry run
    const titleInput = screen.getByPlaceholderText(/enter job title/i) as HTMLInputElement;
    fireEvent.change(titleInput, { target: { value: 'VP Engineering' } });

    fireEvent.click(screen.getByRole('button', { name: /Add more output fields/i }));
    fireEvent.click(screen.getByRole('button', { name: /Headline/i }));

    fireEvent.click(screen.getByRole('button', { name: /Retry run/i }));

    await waitFor(() => {
      expect(resolveTableId).toHaveBeenCalledTimes(1);
      expect(tablesApi.createColumn).toHaveBeenCalledTimes(1);
      expect(tablesApi.updateColumn).toHaveBeenCalledTimes(1);
      expect(tablesApi.updateColumn).toHaveBeenCalledWith(
        'deferred-table-1',
        'col-lead-1',
        expect.objectContaining({
          accountId: 'conn-ai-ark-1',
          datasourceConfig: expect.objectContaining({
            action_id: leadSearchActionBase.id,
            input_mapping: { job_titles: 'VP Engineering', limit: '25' },
            output_mapping: expect.objectContaining({
              linkedin_url: true,
              full_name: true,
              headline: true,
            }),
          }),
        })
      );
      expect(tablesApi.runTable).toHaveBeenCalledTimes(2);
      expect(onSave).toHaveBeenCalledWith('deferred-table-1', {
        columnId: 'col-lead-1',
        jobId: 'job-retry-edited',
      });
    });

    // updateColumn must run before the retry runTable call
    expect(tablesApi.updateColumn.mock.invocationCallOrder[0]).toBeLessThan(
      tablesApi.runTable.mock.invocationCallOrder[1]
    );
  });

  test('surfaces updateColumn error on Retry run without calling runTable', async () => {
    integrationsApi.getConnectionsByPackageId.mockResolvedValue({
      data: [
        {
          id: 'conn-ai-ark-1',
          packageId: leadSearchActionBase.packageId,
          packageKey: 'ai-ark',
          providerName: 'AI Ark',
          keyName: 'AI Ark key',
          description: '',
          authType: 'api_key',
          isActive: true,
          verificationStatus: 'verified',
          lastVerifiedAt: '2026-12-08T00:00:00Z',
          expiresAt: '',
          createdAt: '2026-12-08T00:00:00Z',
          updatedAt: '2026-12-08T00:00:00Z',
        },
      ],
    });

    const onSave = vi.fn();
    tablesApi.createColumn.mockResolvedValue({
      data: { id: 'col-lead-1', displayName: 'Lead Search Data' },
    });
    tablesApi.updateColumn.mockRejectedValueOnce(new Error('Validation rejected input'));
    tablesApi.runTable.mockRejectedValueOnce(new Error('Run failed initially'));

    render(
      <DataSourceDetail
        action={leadSearchActionBase}
        tableId="table-1"
        tableColumns={[]}
        initialFormValues={{ job_titles: 'CTO', limit: '25' }}
        onSave={onSave}
      />
    );

    const saveBtn = (await screen.findByRole('button', { name: /^Save$/i })) as HTMLButtonElement;
    await waitFor(() => expect(saveBtn.disabled).toBe(false));

    fireEvent.click(saveBtn);
    await screen.findByRole('alert');

    const titleInput = screen.getByPlaceholderText(/enter job title/i);
    fireEvent.change(titleInput, { target: { value: 'CEO' } });

    fireEvent.click(screen.getByRole('button', { name: /Retry run/i }));

    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toMatch(/Validation rejected input/i);
    expect(tablesApi.runTable).toHaveBeenCalledTimes(1);
    expect(onSave).not.toHaveBeenCalled();
  });
});

test.each([
  [true, undefined, 'RichAPI key required'],
  [false, undefined, 'Uses TexAu credits'],
  [false, 0, '0 credits per record'],
  [false, 1, '1 credit per record'],
  [false, 3, '3 credits per record'],
] as const)('Lead Search with richApiRequired=%s and rate=%s shows %s', (required, rate, label) => {
  caps.richApiRequired = required;
  const action = {
    ...leadSearchActionBase,
    pricingConfig: { ...leadSearchActionBase.pricingConfig, credits: { basic: 0, success_only: false, per_record: rate } },
  };
  render(<DataSourceDetail action={action} tableId="table-1" tableColumns={[]} onSave={vi.fn()} />);
  expect(screen.getByText(label)).toBeTruthy();
  expect(screen.queryByText('Free')).toBeNull();
  if (!required) expect(screen.queryByText(/RichAPI key/i)).toBeNull();
});

test.each([
  ['connected', 'RichAPI connected'],
  ['unknown', 'Uses RichAPI'],
  ['loading', 'Uses RichAPI'],
])('self-hosted Lead Search shows the %s connection state', (status, label) => {
  richApi.status = status;
  render(<DataSourceDetail action={leadSearchActionBase} tableId="table-1" tableColumns={[]} onSave={vi.fn()} />);
  expect(screen.getByText(label)).toBeTruthy();
  expect(screen.queryByText('RichAPI key required')).toBeNull();
});
