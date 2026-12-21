import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ConnectRichApiBanner } from './ConnectRichApiBanner';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const PROMPT =
  'Connect RichAPI to enrich rows. You can still import a CSV or add rows.';

const pathState = vi.hoisted(() => ({ pathname: '/workbooks' }));
const workspaceState = vi.hoisted(() => ({ id: 'w1' }));
const getProviders = vi.hoisted(() => vi.fn());
const openConnectRichApi = vi.hoisted(() => vi.fn());

vi.mock('next/navigation', () => ({
  usePathname: () => pathState.pathname,
}));

vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi }),
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: { id: workspaceState.id, name: 'Acme' },
  }),
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    getProviders,
    isAuthReady: true,
  }),
}));

type Providers = {
  data: Array<{
    packageKey: string;
    isConnected: boolean;
    connectionStatus?: string;
  }>;
};

function controllable<T>() {
  let resolve: (value: T) => void = () => undefined;
  let reject: (reason: unknown) => void = () => undefined;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function withCapabilities(fixture: object, node: ReactNode) {
  return (
    <CapabilitiesProvider initial={fixture as never} source="backend">
      {node}
    </CapabilitiesProvider>
  );
}

function renderOss() {
  return render(withCapabilities(ossFixture, <ConnectRichApiBanner />));
}

async function renderAndResolve(value: Providers) {
  const pending = controllable<Providers>();
  getProviders.mockReturnValue(pending.promise);
  const calls = getProviders.mock.calls.length;
  renderOss();
  await waitFor(() =>
    expect(getProviders.mock.calls.length).toBeGreaterThan(calls)
  );
  await act(async () => {
    pending.resolve(value);
    await Promise.resolve();
  });
}

const originalLocation = window.location;

beforeEach(() => {
  pathState.pathname = '/workbooks';
  workspaceState.id = 'w1';
  getProviders.mockReset();
  openConnectRichApi.mockReset();
});

afterEach(() => {
  cleanup();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: originalLocation,
  });
});

test('oss with a disconnected RichAPI key shows the prompt and connect button', async () => {
  workspaceState.id = 'w-missing';
  const assign = vi.fn();
  const initialHref = 'http://localhost/workbooks';
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { href: initialHref, assign },
  });

  await renderAndResolve({
    data: [{ packageKey: 'richapi', isConnected: false }],
  });
  expect(screen.getByRole('status').textContent).toContain(PROMPT);
  expect(screen.queryByRole('link', { name: 'Connect RichAPI' })).toBeNull();

  fireEvent.click(screen.getByRole('button', { name: 'Connect RichAPI' }));
  expect(openConnectRichApi).toHaveBeenCalledOnce();
  expect(openConnectRichApi).toHaveBeenCalledWith();
  expect(window.location.href).toBe(initialHref);
  expect(assign).not.toHaveBeenCalled();
});

test('oss with a connected key and no verified flag renders nothing', async () => {
  workspaceState.id = 'w-connected';
  await renderAndResolve({
    data: [{ packageKey: 'richapi', isConnected: true }],
  });
  expect(screen.queryByRole('status')).toBeNull();
  expect(screen.queryByRole('button', { name: 'Connect RichAPI' })).toBeNull();
});

test('a connected key hides the banner only when the verified flag says verified', async () => {
  workspaceState.id = 'w-pending';
  await renderAndResolve({
    data: [
      { packageKey: 'richapi', isConnected: true, connectionStatus: 'pending' },
    ],
  });
  expect(screen.getByRole('status').textContent).toContain(PROMPT);
  expect(screen.queryByRole('link', { name: 'Connect RichAPI' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Connect RichAPI' }));
  expect(openConnectRichApi).toHaveBeenCalledOnce();
  expect(openConnectRichApi).toHaveBeenCalledWith();

  cleanup();
  workspaceState.id = 'w-verified';
  await renderAndResolve({
    data: [
      {
        packageKey: 'richapi',
        isConnected: true,
        connectionStatus: 'verified',
      },
    ],
  });
  expect(screen.queryByRole('status')).toBeNull();
});

test('hosted does not render the banner and does not call getProviders', async () => {
  workspaceState.id = 'w-hosted';
  getProviders.mockResolvedValue({
    data: [{ packageKey: 'richapi', isConnected: false }],
  });
  render(withCapabilities(hostedFixture, <ConnectRichApiBanner />));
  await act(async () => {
    await Promise.resolve();
  });
  expect(getProviders).not.toHaveBeenCalled();
  expect(screen.queryByRole('status')).toBeNull();
  expect(screen.queryByText(PROMPT)).toBeNull();
});

test('oss renders nothing when getProviders rejects', async () => {
  workspaceState.id = 'w-error';
  const pending = controllable<Providers>();
  getProviders.mockReturnValue(pending.promise);
  renderOss();
  await waitFor(() => expect(getProviders).toHaveBeenCalledTimes(1));
  await act(async () => {
    pending.reject(new Error('providers down'));
    await Promise.resolve();
  });
  expect(screen.queryByRole('status')).toBeNull();
  expect(screen.queryByText(PROMPT)).toBeNull();
});

test('oss renders nothing on the integrations path', async () => {
  workspaceState.id = 'w-integrations';
  pathState.pathname = '/settings/integrations';
  await renderAndResolve({
    data: [{ packageKey: 'richapi', isConnected: false }],
  });
  expect(screen.queryByRole('status')).toBeNull();
  expect(screen.queryByText(PROMPT)).toBeNull();

  cleanup();
  workspaceState.id = 'w-integrations-child';
  pathState.pathname = '/settings/integrations/richapi';
  await renderAndResolve({
    data: [{ packageKey: 'richapi', isConnected: false }],
  });
  expect(screen.queryByRole('status')).toBeNull();
});

test('getProviders runs once for a workspace id', async () => {
  workspaceState.id = 'w-once';
  await renderAndResolve({
    data: [{ packageKey: 'richapi', isConnected: false }],
  });
  expect(getProviders).toHaveBeenCalledTimes(1);
  cleanup();
  getProviders.mockResolvedValue({
    data: [
      {
        packageKey: 'richapi',
        isConnected: true,
        connectionStatus: 'verified',
      },
    ],
  });
  renderOss();
  await act(async () => {
    await Promise.resolve();
  });
  expect(getProviders).toHaveBeenCalledTimes(1);
  expect(screen.getByRole('status').textContent).toContain(PROMPT);
});

test('leaving the integrations screen checks the key again', async () => {
  workspaceState.id = 'w-return';
  pathState.pathname = '/workbooks';
  const pending = controllable<Providers>();
  getProviders.mockReturnValue(pending.promise);
  const view = renderOss();
  await waitFor(() => expect(getProviders).toHaveBeenCalledTimes(1));
  await act(async () => {
    pending.resolve({ data: [{ packageKey: 'richapi', isConnected: false }] });
    await Promise.resolve();
  });
  expect(screen.getByRole('status').textContent).toContain(PROMPT);

  pathState.pathname = '/settings/integrations';
  view.rerender(withCapabilities(ossFixture, <ConnectRichApiBanner />));
  expect(screen.queryByRole('status')).toBeNull();
  expect(getProviders).toHaveBeenCalledTimes(1);

  pathState.pathname = '/workbooks';
  getProviders.mockResolvedValue({
    data: [
      {
        packageKey: 'richapi',
        isConnected: true,
        connectionStatus: 'verified',
      },
    ],
  });
  view.rerender(withCapabilities(ossFixture, <ConnectRichApiBanner />));
  await waitFor(() => expect(getProviders).toHaveBeenCalledTimes(2));
  await act(async () => {
    await Promise.resolve();
  });
  expect(screen.queryByRole('status')).toBeNull();
});

test.each(['profile', 'members', 'api-tokens'])('no key banner in settings/%s', async (page) => {
  workspaceState.id = page;
  pathState.pathname = `/settings/${page}`;
  await renderAndResolve({ data: [] });
  expect(screen.queryByRole('status')).toBeNull();
});
