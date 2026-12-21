import { Shell } from '@/app/(authenticated)/components/v3/Shell';
import {
  refreshRichApiConnected,
  useRichApiConnected,
} from '@/hooks/useRichApiConnected';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CONNECT_RICHAPI_HREF } from '@/lib/richapi';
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
import {
  ConnectRichApiProvider,
  useConnectRichApi,
} from './ConnectRichApiContext';

const api = vi.hoisted(() => ({
  isAuthReady: true,
  getProviders: vi.fn(),
  addApiKey: vi.fn(),
  replaceApiKey: vi.fn(),
}));
const toast = vi.hoisted(() => vi.fn());
const workspaceState = vi.hoisted(() => ({ id: 'w-banner-dialog' }));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => api,
}));

vi.mock('@/store/api/pricingApi', () => ({
  useGetPricingQuery: () => ({ data: undefined }),
}));

vi.mock('@/lib/edition', () => ({
  isHosted: () => true,
  edition: () => 'hosted' as const,
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/workbooks',
}));

vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...props
  }: {
    href: string;
    children?: ReactNode;
  }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: { id: workspaceState.id, name: 'Acme' },
  }),
}));

vi.mock('@/store/api/creditsApi', () => ({
  useGetCreditsQuery: () => ({
    data: undefined,
    isLoading: false,
    isError: false,
    isSuccess: false,
    isFetching: false,
  }),
}));

vi.mock('@/app/(authenticated)/components/v3/Sidebar', () => ({
  Sidebar: () => null,
}));

vi.mock('@/app/(authenticated)/components/v3/Topbar', () => ({
  Topbar: () => null,
}));

vi.mock('@/app/(authenticated)/components/v3/UpdateBanner', () => ({
  UpdateBanner: () => null,
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));

vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  return {
    Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
      open ? <div role="dialog">{children}</div> : null,
    DialogContent: Pass,
    DialogHeader: Pass,
    DialogFooter: Pass,
    DialogTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
    DialogDescription: Pass,
  };
});

beforeEach(() => {
  workspaceState.id = 'w-banner-dialog';
  api.getProviders.mockReset();
  api.addApiKey.mockReset();
  toast.mockReset();
  api.getProviders.mockResolvedValue({
    data: [
      {
        id: 'pkg_rich',
        packageKey: 'richapi',
        displayName: 'RichAPI',
        authConfig: { type: 'api_key' },
        isConnected: false,
      },
    ],
  });
  api.addApiKey.mockResolvedValue({});
});

const originalLocation = window.location;

afterEach(() => {
  cleanup();
  refreshRichApiConnected();
  vi.unstubAllGlobals();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: originalLocation,
  });
});

function Trigger({
  onConnected,
  label = 'Connect RichAPI',
}: {
  onConnected?: () => void;
  label?: string;
}) {
  const { openConnectRichApi } = useConnectRichApi();
  return (
    <button type="button" onClick={() => openConnectRichApi(onConnected)}>
      {label}
    </button>
  );
}

test('inside ConnectRichApiProvider, openConnectRichApi opens the in-place RichAPI dialog and invokes onConnected', async () => {
  const onConnected = vi.fn();

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <ConnectRichApiProvider>
        <Trigger onConnected={onConnected} />
      </ConnectRichApiProvider>
    </CapabilitiesProvider>
  );

  expect(screen.queryByRole('dialog')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Connect RichAPI' }));

  expect(await screen.findByRole('dialog')).toBeTruthy();
  expect(screen.getByRole('heading', { name: 'Connect RichAPI' })).toBeTruthy();

  const submit = screen.getByRole('button', {
    name: 'Save and test',
  }) as HTMLButtonElement;
  await vi.waitFor(() => expect(submit.disabled).toBe(false));

  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'rk_workbook_1' },
  });
  fireEvent.click(submit);

  await vi.waitFor(() =>
    expect(api.addApiKey).toHaveBeenCalledWith({
      packageId: 'pkg_rich',
      credentials: { api_key: 'rk_workbook_1' },
      keyName: 'RichAPI key',
    })
  );
  await vi.waitFor(() => expect(onConnected).toHaveBeenCalledOnce());
  await vi.waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
});

test('outside ConnectRichApiProvider, useConnectRichApi returns a safe fallback to integrations settings', () => {
  const assign = vi.fn();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign },
  });

  render(<Trigger />);
  fireEvent.click(screen.getByRole('button', { name: 'Connect RichAPI' }));

  expect(assign).toHaveBeenCalledWith(CONNECT_RICHAPI_HREF);
  expect(screen.queryByRole('dialog')).toBeNull();
});

test('banner opens the connect dialog', async () => {
  const assign = vi.fn();
  const initialHref = 'http://localhost/workbooks';
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { href: initialHref, assign },
  });

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <Shell>
        <p>body</p>
      </Shell>
    </CapabilitiesProvider>
  );

  await screen.findByRole('status');
  fireEvent.click(screen.getByRole('button', { name: 'Connect RichAPI' }));

  expect(await screen.findByRole('dialog')).toBeTruthy();
  expect(
    screen.getByRole('heading', { name: 'Connect RichAPI' })
  ).toBeTruthy();
  expect(window.location.href).toBe(initialHref);
  expect(assign).not.toHaveBeenCalled();
});

test('banner hides after saving a RichAPI key from its dialog', async () => {
  workspaceState.id = 'w-banner-save';

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <Shell>
        <p>body</p>
      </Shell>
    </CapabilitiesProvider>
  );

  await screen.findByRole('status');
  fireEvent.click(screen.getByRole('button', { name: 'Connect RichAPI' }));

  expect(await screen.findByRole('dialog')).toBeTruthy();

  const submit = screen.getByRole('button', {
    name: 'Save and test',
  }) as HTMLButtonElement;
  await vi.waitFor(() => expect(submit.disabled).toBe(false));

  api.getProviders.mockResolvedValue({
    data: [
      {
        id: 'pkg_rich',
        packageKey: 'richapi',
        displayName: 'RichAPI',
        authConfig: { type: 'api_key' },
        isConnected: true,
        connectionStatus: 'verified',
      },
    ],
  });

  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'rk_banner_1' },
  });
  fireEvent.click(submit);

  await vi.waitFor(() =>
    expect(api.addApiKey).toHaveBeenCalledWith({
      packageId: 'pkg_rich',
      credentials: { api_key: 'rk_banner_1' },
      keyName: 'RichAPI key',
    })
  );
  await vi.waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  await vi.waitFor(() => expect(screen.queryByRole('status')).toBeNull());
});

test('saving from a child trigger with its own callback fires the callback and hides the banner', async () => {
  workspaceState.id = 'w-child-trigger';
  const onConnected = vi.fn();

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <Shell>
        <Trigger onConnected={onConnected} label="Retry enrichment" />
      </Shell>
    </CapabilitiesProvider>
  );

  await screen.findByRole('status');
  fireEvent.click(screen.getByRole('button', { name: 'Retry enrichment' }));

  expect(await screen.findByRole('dialog')).toBeTruthy();

  const submit = screen.getByRole('button', {
    name: 'Save and test',
  }) as HTMLButtonElement;
  await vi.waitFor(() => expect(submit.disabled).toBe(false));

  api.getProviders.mockResolvedValue({
    data: [
      {
        id: 'pkg_rich',
        packageKey: 'richapi',
        displayName: 'RichAPI',
        authConfig: { type: 'api_key' },
        isConnected: true,
        connectionStatus: 'verified',
      },
    ],
  });

  fireEvent.change(screen.getByLabelText('API key'), {
    target: { value: 'rk_child_1' },
  });
  fireEvent.click(submit);

  await vi.waitFor(() => expect(onConnected).toHaveBeenCalledOnce());
  await vi.waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  await vi.waitFor(() => expect(screen.queryByRole('status')).toBeNull());
});

test('unmounting a useRichApiConnected consumer removes its refresh listener', async () => {
  workspaceState.id = 'w-unmount-listener';
  const addSpy = vi.spyOn(Set.prototype, 'add');
  const deleteSpy = vi.spyOn(Set.prototype, 'delete');

  function Probe() {
    const status = useRichApiConnected();
    return <span data-testid="richapi-status">{status}</span>;
  }

  try {
    const { unmount } = render(
      <CapabilitiesProvider initial={ossFixture as never} source="backend">
        <Probe />
      </CapabilitiesProvider>
    );

    await vi.waitFor(() =>
      expect(screen.getByTestId('richapi-status').textContent).toBe('missing')
    );

    const bumpListener = addSpy.mock.calls
      .map(([arg]) => arg)
      .find(
        (arg): arg is () => void =>
          typeof arg === 'function' && arg.name === 'bump'
      );
    expect(bumpListener).toBeDefined();

    unmount();

    expect(deleteSpy).toHaveBeenCalledWith(bumpListener);

    api.getProviders.mockClear();
    act(() => {
      refreshRichApiConnected();
    });
    await Promise.resolve();
    expect(api.getProviders).not.toHaveBeenCalled();
  } finally {
    addSpy.mockRestore();
    deleteSpy.mockRestore();
  }
});
