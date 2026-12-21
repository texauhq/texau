import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';

import { type ReactNode, useState } from 'react';

import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ApiKeyDialog } from './ApiKeyDialog';

const api = vi.hoisted(() => ({
  isAuthReady: true,
  getProviders: vi.fn(),
  getKeyDependents: vi.fn(),
  addApiKey: vi.fn(),
  replaceApiKey: vi.fn(),
}));
const toast = vi.hoisted(() => vi.fn());

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => api,
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: 'admin', can: () => true, deny: vi.fn() }),
}));

vi.mock('@/lib/edition', () => ({
  isHosted: () => true,
  edition: () => 'hosted' as const,
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));

/** Keys for the TexAu services are only added where the instance needs them. */
function renderWithKeys(node: ReactNode) {
  return render(
    <CapabilitiesProvider
      initial={{ ...hostedFixture, richApiRequired: true } as never}
      source="backend"
    >
      {node}
    </CapabilitiesProvider>
  );
}

beforeEach(() => {
  api.getProviders.mockReset();
  api.addApiKey.mockReset();
  api.replaceApiKey.mockReset();
  toast.mockReset();
  api.getKeyDependents.mockResolvedValue({ columns: [], schedules: [] });
  api.getProviders.mockResolvedValue({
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
  api.addApiKey.mockResolvedValue({});
  api.replaceApiKey.mockResolvedValue(undefined);
});

afterEach(cleanup);

test('compact layout, single-line helper, and hidden provider block when locked to richapi', async () => {
  const onOpenChange = vi.fn();
  const onSaved = vi.fn();

  render(
    <CapabilitiesProvider
      initial={{ ...hostedFixture, richApiRequired: true } as never}
      source="backend"
    >
      <ApiKeyDialog
        open
        onOpenChange={onOpenChange}
        providerKey="richapi"
        onSaved={onSaved}
      />
    </CapabilitiesProvider>
  );

  const content = await screen.findByRole('dialog');
  expect(content.className).toContain('p-4');
  expect(content.className).toContain('gap-3');
  expect(content.className).toContain('sm:max-w-md');

  const form = content.querySelector('form');
  expect(form?.className).toContain('gap-2.5');

  expect(screen.getByRole('heading', { name: 'Connect RichAPI' })).toBeTruthy();
  expect(screen.getByText('Tested before saving (0 credits).')).toBeTruthy();
  expect(screen.queryByText('Provider')).toBeNull();

  // Wait for provider fetch to enable Save and test.
  const submit = screen.getByRole('button', {
    name: 'Save and test',
  }) as HTMLButtonElement;
  await vi.waitFor(() => expect(submit.disabled).toBe(false));

  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'rk_test_123' },
  });
  fireEvent.click(submit);

  await vi.waitFor(() =>
    expect(api.addApiKey).toHaveBeenCalledWith({
      packageId: 'pkg_rich',
      credentials: { api_key: 'rk_test_123' },
      keyName: 'RichAPI key',
    })
  );
  expect((await screen.findByRole('status')).textContent).toContain(
    'RichAPI key added.'
  );
  expect(toast).toHaveBeenCalledWith('RichAPI key added.');
  expect(onSaved).toHaveBeenCalledOnce();
  expect(onOpenChange).toHaveBeenCalledWith(false);
});

test('supports selecting richapi, openrouter, and ai-ark in unlocked mode', async () => {
  const onOpenChange = vi.fn();
  const onSaved = vi.fn();

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <ApiKeyDialog open onOpenChange={onOpenChange} onSaved={onSaved} />
    </CapabilitiesProvider>
  );

  const select = (await screen.findByLabelText(
    'Provider'
  )) as HTMLSelectElement;
  expect(Array.from(select.options).map((option) => option.text)).toEqual([
    'RichAPI',
    'OpenRouter',
    'AI Ark',
  ]);

  fireEvent.change(select, { target: { value: 'pkg_ark' } });
  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'ark_key_1' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));

  await vi.waitFor(() =>
    expect(api.addApiKey).toHaveBeenCalledWith({
      packageId: 'pkg_ark',
      credentials: { api_key: 'ark_key_1' },
      keyName: 'AI Ark key',
    })
  );
  expect(toast).toHaveBeenCalledWith('AI Ark key added.');
  expect(onSaved).toHaveBeenCalledOnce();
  expect(onOpenChange).toHaveBeenCalledWith(false);
});

test('shows inline error on empty submit, 422 and 401 rejection, and server failure', async () => {
  api.addApiKey
    .mockRejectedValueOnce({ status: 422 })
    .mockRejectedValueOnce({ status: 401 })
    .mockRejectedValueOnce({ status: 503 });

  renderWithKeys(
    <ApiKeyDialog open onOpenChange={vi.fn()} providerKey="richapi" />
  );

  const submit = screen.getByRole('button', {
    name: 'Save and test',
  }) as HTMLButtonElement;
  await vi.waitFor(() => expect(submit.disabled).toBe(false));

  fireEvent.click(submit);
  expect(
    await screen.findByText('Paste a key first. Nothing was saved.')
  ).toBeTruthy();

  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'bad_key' },
  });
  fireEvent.click(submit);
  expect(
    await screen.findByText('RichAPI did not accept this key. Nothing was saved.')
  ).toBeTruthy();

  fireEvent.click(submit);
  await vi.waitFor(() => expect(api.addApiKey).toHaveBeenCalledTimes(2));
  expect(
    await screen.findByText('RichAPI did not accept this key. Nothing was saved.')
  ).toBeTruthy();

  fireEvent.click(submit);
  expect(
    await screen.findByText(
      'The server could not save the key (error 503). Nothing was saved.'
    )
  ).toBeTruthy();
});

test('replace mode calls replaceApiKey and billing-off omits credit copy', async () => {
  const onOpenChange = vi.fn();
  const onSaved = vi.fn();

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <ApiKeyDialog
        open
        onOpenChange={onOpenChange}
        providerKey="richapi"
        onSaved={onSaved}
      />
    </CapabilitiesProvider>
  );

  expect(
    await screen.findByText('A test call adds nothing to any bill.')
  ).toBeTruthy();
  expect(screen.getByRole('dialog').textContent).not.toMatch(/credit/i);
  cleanup();

  renderWithKeys(
    <ApiKeyDialog
      open
      onOpenChange={onOpenChange}
      onSaved={onSaved}
      current={{
        id: 'conn_1',
        packageId: 'pkg_rich',
        packageKey: 'richapi',
        providerName: 'RichAPI',
        keyName: 'Main key',
        description: '',
        authType: 'api_key',
        isActive: true,
        verificationStatus: 'verified',
        lastVerifiedAt: '',
        expiresAt: '',
        createdAt: '',
        updatedAt: '',
      }}
    />
  );

  expect(screen.getByText('Replace the RichAPI key')).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Replace key'), {
    target: { value: 'rk_replaced' },
  });
  const save = screen.getByRole('button', { name: 'Save and test' }) as HTMLButtonElement;
  await vi.waitFor(() => expect(save.disabled).toBe(false));
  fireEvent.click(screen.getByRole('button', { name: 'Save and test' }));

  await vi.waitFor(() =>
    expect(api.replaceApiKey).toHaveBeenCalledWith('conn_1', 'rk_replaced')
  );
  expect(toast).toHaveBeenCalledWith('RichAPI key replaced.');
  expect(onSaved).toHaveBeenCalledOnce();
  expect(onOpenChange).toHaveBeenCalledWith(false);
});

test('picks RichAPI first and links to where the key is made, whatever order the server lists', async () => {
  api.getProviders.mockResolvedValue({
    data: ['ai-ark', 'openrouter', 'richapi'].map((packageKey) => ({
      id: `pkg_${packageKey}`,
      packageKey,
      displayName: packageKey,
      authConfig: { type: 'api_key' },
      isConnected: false,
    })),
  });

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <ApiKeyDialog open onOpenChange={vi.fn()} onSaved={vi.fn()} />
    </CapabilitiesProvider>
  );

  const select = (await screen.findByLabelText(
    'Provider'
  )) as HTMLSelectElement;
  await vi.waitFor(() => expect(select.value).toBe('pkg_richapi'));
  expect(
    screen.getByRole('link', { name: 'Get a RichAPI key' })
  ).toHaveProperty('href', 'https://richapi.ai/?utm_source=texau-v3');

  fireEvent.change(select, { target: { value: 'pkg_openrouter' } });
  expect(screen.queryByRole('link', { name: 'Get a RichAPI key' })).toBeNull();
});

test('hosted offers no TexAu service; self-hosted does', async () => {
  const props = { open: true, onOpenChange: vi.fn() };
  render(
    <CapabilitiesProvider
      initial={{ ...ossFixture, richApiRequired: false } as never}
      source="backend"
    >
      <ApiKeyDialog {...props} />
    </CapabilitiesProvider>
  );
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(api.getProviders).not.toHaveBeenCalled();
  cleanup();

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <ApiKeyDialog {...props} />
    </CapabilitiesProvider>
  );
  expect(await screen.findByText('AI Ark')).toBeTruthy();
});


function OpenKeyDialog() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button onClick={() => setOpen(true)}>Open Add key</button>
      <ApiKeyDialog open={open} onOpenChange={setOpen} />
    </>
  );
}

test('Escape closes a clean dialog and returns focus to its opener', async () => {
  renderWithKeys(<OpenKeyDialog />);
  const trigger = screen.getByRole('button', { name: 'Open Add key' });
  trigger.focus();
  fireEvent.click(trigger);
  await screen.findByRole('dialog');
  fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' });
  await vi.waitFor(() => {
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });
});

test('Cancel lets you keep the key draft or discard it explicitly', async () => {
  renderWithKeys(<OpenKeyDialog />);
  fireEvent.click(screen.getByRole('button', { name: 'Open Add key' }));
  const dialog = await screen.findByRole('dialog');
  const field = within(dialog).getByLabelText('API key') as HTMLInputElement;
  fireEvent.change(field, { target: { value: 'test-key-draft' } });
  fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  fireEvent.click(within(dialog).getByRole('button', { name: 'Keep editing' }));
  expect(field.value).toBe('test-key-draft');
  fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
  fireEvent.click(within(dialog).getByRole('button', { name: 'Discard key' }));
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(api.addApiKey).not.toHaveBeenCalled();
});
