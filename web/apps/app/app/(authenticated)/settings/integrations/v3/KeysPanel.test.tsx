import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { KeysPanel, usedBy } from './KeysPanel';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const api = vi.hoisted(() => ({
  isAuthReady: true,
  listConnections: vi.fn(),
  testConnection: vi.fn(),
  getKeyDependents: vi.fn(),
  removeIntegration: vi.fn(),
  getProviders: vi.fn(),
  addApiKey: vi.fn(),
  replaceApiKey: vi.fn(),
  testProviderKey: vi.fn(),
}));
const toast = vi.hoisted(() => vi.fn());
const workspace = vi.hoisted(() => ({ id: 'ws_1' }));

const billing = vi.hoisted(() => ({
  isAuthReady: true,
  getUsageByProvider: vi.fn(),
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => api,
}));

vi.mock('@/billing/useBillingApi', () => ({
  useBillingApi: () => billing,
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: { id: workspace.id },
    isInitialized: true,
  }),
}));

vi.mock('@/lib/edition', () => ({
  isHosted: () => true,
  edition: () => 'hosted' as const,
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));

// Radix dialogs load a second React copy under vitest; a plain stub is enough here.
vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  );
  return {
    Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
      open ? <div role="dialog">{children}</div> : null,
    DialogContent: Pass,
    DialogHeader: Pass,
    DialogFooter: Pass,
    DialogTitle: ({ children }: { children?: ReactNode }) => (
      <h2>{children}</h2>
    ),
    DialogDescription: Pass,
  };
});

// A tool that runs on the workspace's own key on every edition.
const smartlead = {
  id: 'conn_1',
  packageId: 'pkg_1',
  packageKey: 'SmartleadPackage',
  providerName: 'Smartlead',
  keyName: 'Main key',
};
const NOTE = 'Not used on TexAu Cloud. These runs use TexAu credits.';

beforeEach(() => {
  workspace.id = 'ws_1';
  for (const fn of Object.values(api)) {
    if (typeof fn === 'function') {
      fn.mockReset();
    }
  }
  billing.isAuthReady = true;
  billing.getUsageByProvider.mockReset();
  billing.getUsageByProvider.mockResolvedValue({ items: [] });
  toast.mockReset();
  api.listConnections.mockResolvedValue({ data: [smartlead] });
  api.testConnection.mockResolvedValue({
    ok: true,
    balance: null,
    charged: false,
  });
  api.getKeyDependents.mockResolvedValue({
    columns: ['Email', 'Company'],
    schedules: ['Nightly'],
  });
  api.removeIntegration.mockResolvedValue({ message: 'ok' });
  api.addApiKey.mockResolvedValue({});
  api.testProviderKey.mockResolvedValue({
    ok: true,
    balance: 5,
    charged: false,
  });
  api.getProviders.mockResolvedValue({
    data: [
      {
        id: 'pkg_2',
        displayName: 'Hunter',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
      {
        id: 'pkg_3',
        displayName: 'HubSpot',
        authConfig: { type: 'oauth2' },
        isConnected: false,
      },
      {
        id: 'pkg_1',
        displayName: 'RichAPI',
        authConfig: { type: 'api_key' },
        isConnected: true,
      },
    ],
  });
});

afterEach(() => {
  cleanup();
});

test('usedBy counts columns and schedules', () => {
  expect(usedBy({ columns: ['A', 'B'], schedules: ['N'] })).toBe(
    'Used by 2 columns and 1 schedule.'
  );
  expect(usedBy({ columns: [], schedules: [] })).toBe('Nothing uses it now.');
  expect(usedBy(null)).toBe('Could not check what uses this key.');
});

test('lists saved keys and Test checks the saved key', async () => {
  render(<KeysPanel role="owner" />);
  expect(await screen.findByText('Smartlead')).toBeTruthy();
  expect(screen.getByText('Main key')).toBeTruthy();

  fireEvent.click(screen.getByRole('button', { name: 'Test' }));

  expect(
    await screen.findByText('Key works. No credits charged.')
  ).toBeTruthy();
  expect(api.testConnection).toHaveBeenCalledWith('conn_1');
});

test('a failing key and a failed test', async () => {
  api.testConnection.mockRejectedValueOnce(new Error('down'));
  render(<KeysPanel role="admin" />);
  fireEvent.click(await screen.findByRole('button', { name: 'Test' }));
  expect(
    await screen.findByText('Could not test this key. Try again.')
  ).toBeTruthy();

  api.testConnection.mockResolvedValueOnce({
    ok: false,
    balance: null,
    charged: false,
  });
  fireEvent.click(screen.getByRole('button', { name: 'Test' }));
  expect(
    await screen.findByText(
      'Smartlead did not accept this key. No credits charged.'
    )
  ).toBeTruthy();
});

test('Remove opens a dialog with the dependents, then removes', async () => {
  render(<KeysPanel role="admin" />);

  fireEvent.click(await screen.findByRole('button', { name: 'Remove' }));
  expect(
    await screen.findByText(/Used by 2 columns and 1 schedule\./)
  ).toBeTruthy();
  expect(api.getKeyDependents).toHaveBeenCalledWith('conn_1');
  for (const name of ['Email', 'Company', 'Nightly']) {
    expect(screen.getByText(name)).toBeTruthy();
  }

  fireEvent.click(screen.getByRole('button', { name: 'Remove key' }));
  await vi.waitFor(() =>
    expect(api.removeIntegration).toHaveBeenCalledWith('conn_1')
  );
  await vi.waitFor(() => expect(api.listConnections).toHaveBeenCalledTimes(2));
  expect(toast).toHaveBeenCalledWith('Smartlead key removed.');
  expect(screen.queryByRole('dialog')).toBeNull();
});

test('a member can test a key but not Replace, Remove or Add', async () => {
  api.testConnection.mockResolvedValueOnce({
    ok: true,
    balance: 1200,
    charged: false,
  });
  render(<KeysPanel role="member" />);

  expect(await screen.findByText('Smartlead')).toBeTruthy();
  expect(
    screen.getByText('Your role is Member. Ask an Admin or Owner to do this.')
  ).toBeTruthy();
  for (const name of [/Replace/, /Remove/, /Add key/]) {
    expect(screen.queryByRole('button', { name })).toBeNull();
  }

  fireEvent.click(screen.getByRole('button', { name: 'Test' }));
  expect(
    await screen.findByText(
      'Key works. 1,200 lookups left on your Smartlead account. No credits charged.'
    )
  ).toBeTruthy();
  expect(api.testConnection).toHaveBeenCalledWith('conn_1');
});

test('a failed load shows an error with Try again', async () => {
  api.listConnections.mockRejectedValueOnce(new Error('down'));
  render(<KeysPanel role="owner" />);
  expect(
    await screen.findByText('Could not load the integration list')
  ).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Smartlead')).toBeTruthy();
});

test('hosted: no keys shows the empty state and no Add key', async () => {
  api.listConnections.mockResolvedValueOnce({ data: [] });
  render(<KeysPanel role="owner" />);
  expect(await screen.findByText('Nothing connected yet')).toBeTruthy();
  expect(screen.queryByRole('button', { name: /Add key/ })).toBeNull();
});

test('Add key offers only RichAPI and tells a rejected key from a server failure', async () => {
  api.listConnections.mockResolvedValueOnce({ data: [] });
  api.getProviders.mockResolvedValueOnce({
    data: [
      {
        id: 'pkg_2',
        packageKey: 'hunter',
        displayName: 'Hunter',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
      {
        id: 'pkg_1',
        packageKey: 'richapi',
        displayName: 'RichAPI',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
    ],
  });
  api.addApiKey
    .mockRejectedValueOnce({ status: 401, message: 'unauthorized' })
    .mockRejectedValueOnce({ status: 500, message: 'internal' })
    .mockResolvedValueOnce({});
  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <KeysPanel role="admin" />
    </CapabilitiesProvider>
  );
  await screen.findByText('No provider keys yet');
  fireEvent.click(screen.getAllByRole('button', { name: /Add key/ })[0]);

  expect(await screen.findByText('RichAPI')).toBeTruthy();
  expect(screen.queryByText('Hunter')).toBeNull();

  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));
  expect(
    await screen.findByText('Paste a key first. Nothing was saved.')
  ).toBeTruthy();

  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'rk_1' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));
  expect(
    await screen.findByText(
      'RichAPI did not accept this key. Nothing was saved.'
    )
  ).toBeTruthy();

  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));
  expect(
    await screen.findByText(
      'The server could not save the key (error 500). Nothing was saved.'
    )
  ).toBeTruthy();

  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));
  await vi.waitFor(() =>
    expect(api.addApiKey).toHaveBeenLastCalledWith({
      packageId: 'pkg_1',
      credentials: { api_key: 'rk_1' },
      keyName: 'RichAPI key',
    })
  );
  await vi.waitFor(() =>
    expect(toast).toHaveBeenCalledWith('RichAPI key added.')
  );
});

test('Replace swaps the key in place and keeps the old one when it fails', async () => {
  api.replaceApiKey.mockRejectedValueOnce(new Error('invalid API key'));
  api.replaceApiKey.mockResolvedValueOnce(undefined);
  render(<KeysPanel role="owner" />);
  fireEvent.click(await screen.findByRole('button', { name: 'Replace' }));
  fireEvent.change(screen.getByLabelText('Replace key'), {
    target: { value: 'rk_new' },
  });
  const save = screen.getByRole('button', { name: 'Save and test' }) as HTMLButtonElement;
  await vi.waitFor(() => expect(save.disabled).toBe(false));
  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));

  expect(
    await screen.findByText(/Columns keep using the previous key/)
  ).toBeTruthy();

  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));
  await vi.waitFor(() =>
    expect(toast).toHaveBeenCalledWith('Smartlead key replaced.')
  );
  expect(api.replaceApiKey).toHaveBeenCalledWith('conn_1', 'rk_new');
  expect(api.removeIntegration).not.toHaveBeenCalled();
  expect(api.addApiKey).not.toHaveBeenCalled();
});

test.each([
  ['Replace', 'Save and test'],
  ['Remove', 'Remove key'],
])('%s waits for the affected-use check to succeed', async (action, submit) => {
  api.getKeyDependents.mockRejectedValueOnce(new Error('offline'));
  render(<KeysPanel role="owner" />);
  fireEvent.click(await screen.findByRole('button', { name: action }));
  const retry = await screen.findByRole('button', { name: 'Retry usage check' });
  const primary = screen.getByRole('button', { name: submit }) as HTMLButtonElement;
  expect(primary.disabled).toBe(true);
  expect(api.replaceApiKey).not.toHaveBeenCalled();
  expect(api.removeIntegration).not.toHaveBeenCalled();
  fireEvent.click(retry);
  expect(await screen.findByText('Used by 2 columns and 1 schedule.')).toBeTruthy();
  expect(primary.disabled).toBe(false);
  expect(api.getKeyDependents).toHaveBeenCalledTimes(2);
});

test('billing off: add dialog adds nothing to any bill and never says credit', async () => {
  api.listConnections.mockResolvedValueOnce({ data: [] });
  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <KeysPanel role="admin" />
    </CapabilitiesProvider>
  );
  await screen.findByText('No provider keys yet');
  fireEvent.click(screen.getAllByRole('button', { name: /Add key/ })[0]);

  expect(
    await screen.findByText('A test call adds nothing to any bill.')
  ).toBeTruthy();
  expect(screen.getByRole('dialog').textContent).not.toMatch(/credit/i);
});

test('a matched key shows its 30-day spend and an unmatched key shows 0', async () => {
  let resolveUsage: (value: unknown) => void = () => {};
  billing.getUsageByProvider.mockReturnValue(
    new Promise((resolve) => {
      resolveUsage = resolve;
    })
  );
  api.listConnections.mockResolvedValue({
    data: [
      smartlead,
      {
        ...smartlead,
        id: 'conn_2',
        packageKey: 'hunter',
        providerName: 'Hunter',
        keyName: 'Hunt key',
      },
    ],
  });

  render(<KeysPanel role="owner" />);
  expect(await screen.findByText('Smartlead')).toBeTruthy();
  expect(screen.getByText('Hunter')).toBeTruthy();
  // The spend line stays hidden until the usage call settles.
  expect(screen.queryByText(/credits \(30d\)/)).toBeNull();

  resolveUsage({
    items: [
      {
        providerId: 'p_1',
        providerName: 'Smartlead',
        providerKey: 'SmartleadPackage',
        iconUrl: null,
        totalCredits: 334,
        eventCount: 2,
        lastActivity: null,
      },
    ],
  });

  const matched = await screen.findByText('334 credits (30d)');
  expect(matched.className).toContain('tabular-nums');
  expect(matched.className).toContain('text-xs');
  expect(matched.className).toContain('text-muted-foreground');
  expect(screen.getByText('0 credits (30d)')).toBeTruthy();

  const [workspaceId, options] = billing.getUsageByProvider.mock.calls[0];
  expect(workspaceId).toBe('ws_1');
  const start = new Date(options.startTime).getTime();
  const end = new Date(options.endTime).getTime();
  expect(end - start).toBe(30 * 24 * 60 * 60 * 1000);
});

test('a failed spend call leaves the key list up and shows no credits', async () => {
  billing.getUsageByProvider.mockRejectedValue(new Error('down'));
  render(<KeysPanel role="owner" />);
  expect(await screen.findByText('Smartlead')).toBeTruthy();
  await vi.waitFor(() => expect(billing.getUsageByProvider).toHaveBeenCalled());
  await act(async () => {
    await billing.getUsageByProvider.mock.results[0]?.value.catch(
      () => undefined
    );
  });
  expect(screen.queryByText(/credits \(30d\)/)).toBeNull();
  expect(screen.queryByText('Could not load the integration list')).toBeNull();
});

test('no spend call before billing auth is ready', async () => {
  billing.isAuthReady = false;
  render(<KeysPanel role="owner" />);
  expect(await screen.findByText('Smartlead')).toBeTruthy();
  expect(billing.getUsageByProvider).not.toHaveBeenCalled();
});

const onSelfHost = (node: ReactNode) => (
  <CapabilitiesProvider initial={ossFixture as never} source="backend">
    {node}
  </CapabilitiesProvider>
);

test('?add=1 opens Add key for an Admin, not for a Member, and never on hosted', async () => {
  window.history.replaceState(null, '', '/settings/integrations?add=1');
  render(onSelfHost(<KeysPanel role="admin" />));
  expect(await screen.findByRole('dialog')).toBeTruthy();
  cleanup();

  render(onSelfHost(<KeysPanel role="member" />));
  await screen.findByText('Smartlead');
  expect(screen.queryByRole('dialog')).toBeNull();
  cleanup();

  render(<KeysPanel role="admin" />);
  await screen.findByText('Smartlead');
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(screen.queryByRole('button', { name: /Add key/ })).toBeNull();
  window.history.replaceState(null, '', '/settings/integrations');
});

test('Add key supports selecting openrouter and ai-ark alongside richapi', async () => {
  api.listConnections.mockResolvedValueOnce({ data: [] });
  api.getProviders.mockResolvedValueOnce({
    data: [
      {
        id: 'pkg_rich',
        packageKey: 'richapi',
        displayName: 'RichAPI',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
      {
        id: 'pkg_or',
        packageKey: 'openrouter',
        displayName: 'OpenRouter',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
      {
        id: 'pkg_ark',
        packageKey: 'ai-ark',
        displayName: 'AI Ark',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
      {
        id: 'pkg_hunter',
        packageKey: 'hunter',
        displayName: 'Hunter',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
    ],
  });
  api.addApiKey.mockResolvedValueOnce({});

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <KeysPanel role="admin" />
    </CapabilitiesProvider>
  );
  await screen.findByText('No provider keys yet');
  fireEvent.click(screen.getAllByRole('button', { name: /Add key/ })[0]);

  const select = (await screen.findByLabelText(
    'Provider'
  )) as HTMLSelectElement;
  expect(Array.from(select.options).map((o) => o.text)).toEqual([
    'RichAPI',
    'OpenRouter',
    'AI Ark',
  ]);

  fireEvent.change(select, { target: { value: 'pkg_or' } });
  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'sk-or-v1-test' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));

  await vi.waitFor(() =>
    expect(api.addApiKey).toHaveBeenCalledWith({
      packageId: 'pkg_or',
      credentials: { api_key: 'sk-or-v1-test' },
      keyName: 'OpenRouter key',
    })
  );
  await vi.waitFor(() =>
    expect(toast).toHaveBeenCalledWith('OpenRouter key added.')
  );
});

test('refreshes the list after a key test', async () => {
  api.listConnections
    .mockResolvedValueOnce({
      data: [{ ...smartlead, lastVerifiedAt: '2020-01-05T10:00:00Z' }],
    })
    .mockResolvedValue({
      data: [{ ...smartlead, lastVerifiedAt: new Date().toISOString() }],
    });
  render(<KeysPanel role="owner" />);
  fireEvent.click(await screen.findByRole('button', { name: 'Test' }));
  expect(
    await screen.findByText('Key works. No credits charged.')
  ).toBeTruthy();
  expect(api.listConnections).toHaveBeenCalledTimes(2);
  expect(await screen.findByText(/Checked Today/)).toBeTruthy();
  // The result note survives the refetch.
  expect(screen.getByText('Key works. No credits charged.')).toBeTruthy();
});

test('shows the provider icon, with the letter as fallback', async () => {
  api.listConnections.mockResolvedValue({
    data: [{ ...smartlead, iconUrl: 'https://cdn.example.com/r.png' }],
  });
  const { container } = render(<KeysPanel role="owner" />);
  await screen.findByText('Smartlead');
  const img = container.querySelector('img');
  expect(img?.getAttribute('src')).toBe('https://cdn.example.com/r.png');

  fireEvent.error(img as HTMLImageElement);
  expect(container.querySelector('img')).toBeNull();
  expect(screen.getByText('S')).toBeTruthy();
});

test('shows loading, not the old rows, after a workspace switch', async () => {
  const { rerender } = render(<KeysPanel role="owner" />);
  await screen.findByText('Smartlead');
  let resolveNext: (v: unknown) => void = () => undefined;
  api.listConnections.mockReturnValue(
    new Promise((resolve) => {
      resolveNext = resolve;
    })
  );
  workspace.id = 'ws_2';
  rerender(<KeysPanel role="owner" />);
  await vi.waitFor(() => expect(screen.queryByText('Smartlead')).toBeNull());
  resolveNext({ data: [{ ...smartlead, id: 'conn_2', providerName: 'Other' }] });
  expect(await screen.findByText('Other')).toBeTruthy();
});

test('shows the first letter when there is no icon url', async () => {
  const { container } = render(<KeysPanel role="owner" />);
  await screen.findByText('Smartlead');
  expect(container.querySelector('img')).toBeNull();
  expect(screen.getByText('S')).toBeTruthy();
});

test('hosted says what to connect and names no provider key; self-hosted is unchanged', async () => {
  api.listConnections.mockResolvedValueOnce({ data: [] });
  const { container } = render(
    <CapabilitiesProvider initial={hostedFixture as never} source="backend">
      <KeysPanel role="admin" />
    </CapabilitiesProvider>
  );
  await screen.findByText('Nothing connected yet');
  expect(
    screen.getByText(
      'Connect the tools you use, such as your CRM and email sequencer. Enrichments and AI run on TexAu credits, no key needed.'
    )
  ).toBeTruthy();
  expect(container.textContent).not.toMatch(/RichAPI|AI Ark|OpenRouter/);
  cleanup();

  api.listConnections.mockResolvedValueOnce({ data: [] });
  render(onSelfHost(<KeysPanel role="admin" />));
  expect(
    await screen.findByText(/Use RichAPI for lead enrichment/)
  ).toBeTruthy();
  expect(
    screen.getByText(/Your own keys, billed by each provider\./)
  ).toBeTruthy();
});

test('self-host with billing on still says who bills the keys', async () => {
  api.listConnections.mockResolvedValueOnce({ data: [] });
  render(
    <CapabilitiesProvider
      initial={{ ...ossFixture, billingEnabled: true } as never}
      source="backend"
    >
      <KeysPanel role="admin" />
    </CapabilitiesProvider>
  );
  expect(
    await screen.findByText(/Your own keys, billed by each provider\./)
  ).toBeTruthy();
  expect(screen.queryByText(/No provider keys needed/)).toBeNull();
});

test.each(['richapi', 'texau-v3-package', 'ai-ark', 'openrouter'])(
  'hosted: a saved %s connection shows the note and only Remove',
  async (packageKey) => {
    const item = { ...smartlead, packageKey, providerName: 'Saved service' };
    api.listConnections.mockResolvedValue({ data: [item] });
    render(<KeysPanel role="owner" />);
    await screen.findByText('Saved service');
    expect(screen.getByText(NOTE)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Test' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Replace' })).toBeNull();
    expect(screen.queryByText(/credits \(30d\)/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    expect(await screen.findByRole('button', { name: 'Remove key' })).toBeTruthy();
    cleanup();

    render(onSelfHost(<KeysPanel role="owner" />));
    await screen.findByText('Saved service');
    expect(screen.queryByText(NOTE)).toBeNull();
    for (const name of ['Test', 'Replace', 'Remove']) {
      expect(screen.getByRole('button', { name })).toBeTruthy();
    }
  }
);
