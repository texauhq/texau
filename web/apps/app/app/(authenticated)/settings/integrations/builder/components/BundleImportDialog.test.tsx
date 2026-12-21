import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';

const mockState = vi.hoisted(() => ({
  isPlatformAdmin: true,
  v3: false,
  role: 'OWNER',
  actionBuilderAI: false,
  exportBundle: vi.fn(),
  importBundle: vi.fn(),
  getConfig: vi.fn(),
  listPackages: vi.fn(),
  listActions: vi.fn(),
  listWaterfallTemplates: vi.fn(),
  getActionForAdmin: vi.fn(),
  updateAction: vi.fn(),
  saveAction: vi.fn(),
  validateAction: vi.fn(),
  testAction: vi.fn(),
  executeCurl: vi.fn(),
  generateAction: vi.fn(),
  editActionJson: vi.fn(),
}));

vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...rest
  }: {
    href: string;
    children?: ReactNode;
    [key: string]: unknown;
  }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

vi.mock('next/navigation', () => ({
  useSearchParams: () => new URLSearchParams(),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => '/settings/integrations',
}));

vi.mock('react-redux', () => ({
  useSelector: (selector: (state: unknown) => unknown) => {
    const fakeState = {
      user: {
        currentUser: {
          id: 'user-1',
          email: 'admin@example.com',
          isPlatformAdmin: mockState.isPlatformAdmin,
        },
        workspaces: [{ id: 'ws-1', name: 'Main Workspace', role: mockState.role }],
        activeWorkspaceId: 'ws-1',
      },
    };
    try {
      return selector(fakeState);
    } catch {
      return fakeState.user.currentUser;
    }
  },
}));

vi.mock('@/store/selectors', () => ({
  selectCurrentUser: () => ({
    id: 'user-1',
    email: 'admin@example.com',
    isPlatformAdmin: mockState.isPlatformAdmin,
  }),
  selectActiveWorkspace: () => ({
    id: 'ws-1',
    name: 'Main Workspace',
    role: mockState.role,
  }),
  selectActiveWorkspaceOrganizationId: () => 'org-1',
}));

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({
    user: {
      id: 'user-1',
      email: 'admin@example.com',
      isPlatformAdmin: mockState.isPlatformAdmin,
    },
    workspaces: [{ id: 'ws-1', name: 'Main Workspace', role: mockState.role }],
  }),
}));

vi.mock('@/providers/V3Provider', () => ({
  useV3: () => mockState.v3,
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: mockState.role }),
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    getProviders: vi.fn().mockResolvedValue([]),
    testConnection: vi.fn().mockResolvedValue({ ok: true }),
    isAuthReady: true,
  }),
}));

vi.mock('@/services/bundleAdminApi', () => ({
  useBundleAdminApi: () => ({
    isAuthReady: true,
    exportBundle: mockState.exportBundle,
    importBundle: mockState.importBundle,
    getConfig: mockState.getConfig,
    listPackages: mockState.listPackages,
    listActions: mockState.listActions,
    listWaterfallTemplates: mockState.listWaterfallTemplates,
    getActionForAdmin: mockState.getActionForAdmin,
    updateAction: mockState.updateAction,
    saveAction: mockState.saveAction,
    validateAction: mockState.validateAction,
    testAction: mockState.testAction,
    executeCurl: mockState.executeCurl,
    generateAction: mockState.generateAction,
    editActionJson: mockState.editActionJson,
    createPackage: vi.fn(),
    updatePackage: vi.fn(),
    createWaterfallTemplate: vi.fn(),
    updateWaterfallTemplate: vi.fn(),
  }),
}));

vi.mock('../../v3/KeysPanel', () => ({
  KeysPanel: () => <div data-testid="keys-panel" />,
}));

vi.mock('../../components/IntegrationConnectPanel', () => ({
  IntegrationConnectPanel: () => null,
}));

vi.mock('../../components/IntegrationRemoveDialog', () => ({
  IntegrationRemoveDialog: () => null,
}));

import IntegrationsPage from '../../page';
import IntegrationBuilderPage from '../page';
import { BundleImportDialog } from './BundleImportDialog';
import { InAppBuilderWorkspace } from './InAppBuilderWorkspace';

const SAMPLE_BUNDLE = {
  format: 'texau.integration-bundle',
  version: 1,
  packages: [
    {
      packageKey: 'acme_crm',
      displayName: 'Acme CRM',
      iconUrl: 'https://cdn.acme.example/logo.png',
    },
  ],
  actions: [
    {
      actionKey: 'acme_find_contact',
      displayName: 'Find Contact',
      packageKey: 'acme_crm',
      type: 'api',
    },
  ],
};

beforeEach(() => {
  mockState.isPlatformAdmin = true;
  mockState.v3 = false;
  mockState.role = 'OWNER';
  mockState.actionBuilderAI = false;

  mockState.getConfig.mockResolvedValue({
    capabilities: { actionBuilderAI: mockState.actionBuilderAI },
  });
  mockState.listPackages.mockResolvedValue({
    data: [
      {
        id: 'pkg-1',
        packageKey: 'acme_crm',
        displayName: 'Acme CRM',
        description: 'CRM provider',
        iconUrl: 'https://cdn.acme.example/logo.png',
        categories: ['crm'],
        isActive: true,
        isSystemPackage: false,
      },
      {
        id: 'pkg-2',
        packageKey: 'unsafe_pkg',
        displayName: 'Unsafe Icon Pkg',
        description: 'Has non-https icon',
        iconUrl: 'javascript:alert(1)',
        categories: ['crm'],
        isActive: true,
        isSystemPackage: false,
      },
    ],
  });
  mockState.listActions.mockResolvedValue({
    data: [
      {
        id: 'act-1',
        actionKey: 'acme_find_contact',
        displayName: 'Find Contact',
        description: 'Look up a contact',
        packageId: 'pkg-1',
        packageKey: 'acme_crm',
        iconUrl: 'https://cdn.acme.example/action.png',
        type: 'api',
        isActive: true,
      },
    ],
  });
  mockState.listWaterfallTemplates.mockResolvedValue({
    data: [
      {
        id: 'wf-1',
        templateKey: 'work_email_waterfall',
        templateName: 'Work Email Waterfall',
        description: 'Finds verified work emails across providers',
        isSystemTemplate: true,
        actionSequence: ['acme_find_contact'],
      },
    ],
  });
  mockState.getActionForAdmin.mockResolvedValue({
    success: true,
    data: {
      id: 'act-1',
      actionKey: 'acme_find_contact',
      displayName: 'Find Contact',
      packageId: 'pkg-1',
      actionConfig: { method: 'GET', url: 'https://api.acme.example/contacts' },
    },
  });
  mockState.exportBundle.mockResolvedValue(SAMPLE_BUNDLE);
  mockState.importBundle.mockResolvedValue({
    valid: true,
    dryRun: true,
    outboundHosts: ['api.acme.example', 'auth.acme.example'],
    items: [
      { kind: 'package', key: 'acme_crm', action: 'create' },
      { kind: 'action', key: 'acme_find_contact', action: 'create' },
    ],
    errors: [],
    warnings: [],
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('Admin-only Builder visibility', () => {
  test('non-admin users do not see the Builder link on settings/integrations', async () => {
    mockState.isPlatformAdmin = false;
    render(<IntegrationsPage />);
    await waitFor(() => {
      expect(screen.queryByRole('link', { name: /builder/i })).toBeNull();
    });
  });

  test('platform admins see the Builder link pointing to /settings/integrations/builder', async () => {
    mockState.isPlatformAdmin = true;
    render(<IntegrationsPage />);
    const link = await screen.findByRole('link', { name: /builder/i });
    expect(link.getAttribute('href')).toBe('/settings/integrations/builder');
  });

  test('non-admin users on /settings/integrations/builder see a forbidden state and no workspace controls', () => {
    mockState.isPlatformAdmin = false;
    render(<IntegrationBuilderPage />);
    expect(screen.getByText(/platform administrators only/i)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /import bundle/i })).toBeNull();
  });
});

describe('BundleImportDialog', () => {
  test('renders the instance-wide visibility notice', () => {
    render(
      <BundleImportDialog
        open={true}
        onOpenChange={vi.fn()}
        onImported={vi.fn()}
      />
    );

    expect(
      screen.getByText(
        'Packages, actions, and waterfalls saved here are available to all workspaces on this instance.'
      )
    ).toBeTruthy();
  });

  test('uploading a bundle runs dryRun=true first, displays every outbound host, and enables Commit when valid', async () => {
    const onImported = vi.fn();
    mockState.importBundle
      .mockResolvedValueOnce({
        valid: true,
        dryRun: true,
        outboundHosts: ['api.acme.example', 'hooks.acme.example'],
        items: [
          { kind: 'package', key: 'acme_crm', action: 'create' },
          { kind: 'action', key: 'acme_find_contact', action: 'update' },
        ],
        errors: [],
        warnings: [
          {
            path: 'actions[0].description',
            code: 'MISSING_DESCRIPTION',
            message: 'Description is recommended',
            severity: 'warning',
          },
        ],
      })
      .mockResolvedValueOnce({
        valid: true,
        dryRun: false,
        outboundHosts: ['api.acme.example', 'hooks.acme.example'],
        items: [
          { kind: 'package', key: 'acme_crm', action: 'create', id: 'pkg-1' },
          { kind: 'action', key: 'acme_find_contact', action: 'update', id: 'act-1' },
        ],
        errors: [],
        warnings: [],
      });

    render(
      <BundleImportDialog
        open={true}
        onOpenChange={vi.fn()}
        onImported={onImported}
      />
    );

    const textarea = screen.getByLabelText(/bundle json/i);
    fireEvent.change(textarea, {
      target: { value: JSON.stringify(SAMPLE_BUNDLE) },
    });

    fireEvent.click(screen.getByRole('button', { name: /validate|preview|dry run/i }));

    await waitFor(() => {
      expect(mockState.importBundle).toHaveBeenCalledWith(SAMPLE_BUNDLE, {
        dryRun: true,
        overwrite: false,
        allowSystemOverwrite: false,
      });
    });

    expect(await screen.findByText('api.acme.example')).toBeTruthy();
    expect(screen.getByText('hooks.acme.example')).toBeTruthy();
    expect(screen.getByText('acme_crm')).toBeTruthy();
    expect(screen.getByText('acme_find_contact')).toBeTruthy();
    expect(screen.getByText('Description is recommended')).toBeTruthy();

    const commitBtn = screen.getByRole('button', { name: /commit import/i });
    expect((commitBtn as HTMLButtonElement).disabled).toBe(false);

    fireEvent.click(commitBtn);

    await waitFor(() => {
      expect(mockState.importBundle).toHaveBeenLastCalledWith(SAMPLE_BUNDLE, {
        dryRun: false,
        overwrite: false,
        allowSystemOverwrite: false,
      });
    });
    expect(onImported).toHaveBeenCalledTimes(1);
  });

  test('disables Commit when any item is invalid and displays errors', async () => {
    mockState.importBundle.mockResolvedValueOnce({
      valid: false,
      dryRun: true,
      outboundHosts: ['api.acme.example'],
      items: [
        {
          kind: 'action',
          key: 'acme_find_contact',
          action: 'invalid',
          errors: [
            {
              path: 'actions[0].actionConfig.url',
              code: 'INVALID_URL',
              message: 'URL must use https',
              severity: 'error',
            },
          ],
        },
      ],
      errors: [
        {
          path: 'actions[0].actionConfig.url',
          code: 'INVALID_URL',
          message: 'URL must use https',
          severity: 'error',
        },
      ],
      warnings: [],
    });

    render(
      <BundleImportDialog
        open={true}
        onOpenChange={vi.fn()}
        onImported={vi.fn()}
      />
    );

    const textarea = screen.getByLabelText(/bundle json/i);
    fireEvent.change(textarea, {
      target: { value: JSON.stringify(SAMPLE_BUNDLE) },
    });

    fireEvent.click(screen.getByRole('button', { name: /validate|preview|dry run/i }));

    expect(await screen.findByText('api.acme.example')).toBeTruthy();
    expect(screen.getAllByText(/URL must use https/i).length).toBeGreaterThan(0);

    const commitBtn = screen.getByRole('button', { name: /commit import/i });
    expect((commitBtn as HTMLButtonElement).disabled).toBe(true);
  });

  test('passes overwrite and allowSystemOverwrite toggles to dry-run and commit', async () => {
    render(
      <BundleImportDialog
        open={true}
        onOpenChange={vi.fn()}
        onImported={vi.fn()}
      />
    );

    const textarea = screen.getByLabelText(/bundle json/i);
    fireEvent.change(textarea, {
      target: { value: JSON.stringify(SAMPLE_BUNDLE) },
    });

    fireEvent.click(screen.getByLabelText(/overwrite existing/i));
    fireEvent.click(screen.getByLabelText(/allow system package overwrite/i));

    fireEvent.click(screen.getByRole('button', { name: /validate|preview|dry run/i }));

    await waitFor(() => {
      expect(mockState.importBundle).toHaveBeenCalledWith(SAMPLE_BUNDLE, {
        dryRun: true,
        overwrite: true,
        allowSystemOverwrite: true,
      });
    });
  });

  test('handles null items array from backend without crashing', async () => {
    mockState.importBundle.mockResolvedValueOnce({
      valid: false,
      dryRun: true,
      outboundHosts: null,
      items: null,
      errors: [
        {
          path: 'format',
          code: 'INVALID_FORMAT',
          message: 'Unsupported bundle format',
          severity: 'error',
        },
      ],
      warnings: null,
    });

    render(
      <BundleImportDialog
        open={true}
        onOpenChange={vi.fn()}
        onImported={vi.fn()}
      />
    );

    const textarea = screen.getByLabelText(/bundle json/i);
    fireEvent.change(textarea, {
      target: { value: JSON.stringify(SAMPLE_BUNDLE) },
    });

    fireEvent.click(
      screen.getByRole('button', { name: /validate|preview|dry run/i })
    );

    expect(await screen.findByText(/Unsupported bundle format/i)).toBeTruthy();
    expect(screen.getByText(/No items in bundle/i)).toBeTruthy();
    const commitBtn = screen.getByRole('button', { name: /commit import/i });
    expect((commitBtn as HTMLButtonElement).disabled).toBe(true);
  });
});

describe('InAppBuilderWorkspace', () => {
  test('hides AI Generate and AI Edit buttons when capabilities.actionBuilderAI is false', async () => {
    mockState.actionBuilderAI = false;
    mockState.getConfig.mockResolvedValue({
      capabilities: { actionBuilderAI: false },
    });

    render(<InAppBuilderWorkspace />);

    expect(await screen.findByText('Acme CRM')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /ai generate/i })).toBeNull();
    expect(screen.queryByRole('button', { name: /ai edit/i })).toBeNull();
  });

  test('shows AI buttons when capabilities.actionBuilderAI is true and safely renders https iconUrl only', async () => {
    mockState.actionBuilderAI = true;
    mockState.getConfig.mockResolvedValue({
      capabilities: { actionBuilderAI: true },
    });

    render(<InAppBuilderWorkspace />);

    expect(await screen.findByText('Acme CRM')).toBeTruthy();
    expect(screen.getByRole('button', { name: /ai generate/i })).toBeTruthy();

    const safeImg = screen.getByAltText('Acme CRM') as HTMLImageElement;
    expect(safeImg.tagName).toBe('IMG');
    expect(safeImg.getAttribute('src')).toBe('https://cdn.acme.example/logo.png');
    expect(safeImg.getAttribute('referrerpolicy')).toBe('no-referrer');

    expect(screen.queryByAltText('Unsafe Icon Pkg')).toBeNull();
  });

  test('shows "Open a table with this action" CTA after saving an action', async () => {
    mockState.updateAction.mockResolvedValueOnce({
      success: true,
      data: {
        id: 'act-1',
        actionKey: 'acme_find_contact',
        displayName: 'Find Contact',
      },
    });

    render(<InAppBuilderWorkspace />);

    expect(await screen.findByText('Find Contact')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /edit & test/i }));

    const saveBtn = await screen.findByRole('button', { name: /save action/i });
    fireEvent.click(saveBtn);

    const ctaLink = await screen.findByRole('link', {
      name: /open a table with this action/i,
    });
    expect(ctaLink.getAttribute('href')).toBe(
      '/workbooks?actionKey=acme_find_contact'
    );
  });

  test('lists existing waterfall templates and exports a waterfall bundle by waterfallKey', async () => {
    const createObjectUrlSpy = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValue('blob:test');
    const revokeObjectUrlSpy = vi
      .spyOn(URL, 'revokeObjectURL')
      .mockImplementation(() => {});

    try {
      render(<InAppBuilderWorkspace />);

      expect(await screen.findByText('Work Email Waterfall')).toBeTruthy();
      fireEvent.click(
        screen.getByRole('button', {
          name: /export waterfall work email waterfall/i,
        })
      );

      await waitFor(() => {
        expect(mockState.exportBundle).toHaveBeenCalledWith({
          waterfallKey: 'work_email_waterfall',
        });
      });
    } finally {
      createObjectUrlSpy.mockRestore();
      revokeObjectUrlSpy.mockRestore();
    }
  });

  test('catches API errors in live action test and save handlers and surfaces them in output', async () => {
    mockState.testAction.mockRejectedValueOnce({
      message: 'Workspace credential not configured',
      status: 400,
    });
    mockState.updateAction.mockRejectedValueOnce(new Error('Database timeout'));

    render(<InAppBuilderWorkspace />);

    expect(await screen.findByText('Find Contact')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /edit & test/i }));

    const testBtn = await screen.findByRole('button', {
      name: /test with workspace credentials/i,
    });
    fireEvent.click(testBtn);

    expect(
      await screen.findByText('Workspace credential not configured')
    ).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /save action/i }));
    expect(await screen.findByText('Database timeout')).toBeTruthy();
  });
});
