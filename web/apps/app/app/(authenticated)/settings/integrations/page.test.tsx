import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import IntegrationsPage from './page';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const state = vi.hoisted(() => ({ providers: [] as object[] }));
const getProviders = vi.hoisted(() => vi.fn());
const workspaces = vi.hoisted(() => [{ id: 'ws_1' }]);

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({ getProviders, testConnection: vi.fn(), isAuthReady: true }),
}));
vi.mock('react-redux', () => ({ useSelector: () => ({ id: 'ws_1' }) }));
vi.mock('@/store/selectors', () => ({ selectActiveWorkspace: vi.fn(), selectCurrentUser: vi.fn() }));
vi.mock('@/store/hooks/useUser', () => ({ useUser: () => ({ workspaces }) }));
vi.mock('@/hooks/useRole', () => ({ useRole: () => ({ role: 'owner' }) }));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => false }));
vi.mock('next/navigation', () => ({ useSearchParams: () => new URLSearchParams() }));
vi.mock('../components/FilterDropdown', () => ({
  FilterDropdown: ({ options }: { options: { label: string }[] }) => (
    <p>Filters: {options.map((o) => o.label).join(', ')}</p>
  ),
}));
vi.mock('./v3/KeysPanel', () => ({ KeysPanel: () => null }));
vi.mock('./components/IntegrationConnectPanel', () => ({ IntegrationConnectPanel: () => null }));
vi.mock('./components/IntegrationRemoveDialog', () => ({ IntegrationRemoveDialog: () => null }));
vi.mock('@repo/design-system/components/ui/tooltip', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <>{children}</>;
  return { Tooltip: Pass, TooltipTrigger: Pass, TooltipContent: () => null };
});
vi.mock('@repo/design-system/components/ui/dropdown-menu', () => {
  const Pass = ({ children, onClick }: { children?: ReactNode; onClick?: () => void }) => (
    <div onClick={onClick}>{children}</div>
  );
  return { DropdownMenu: Pass, DropdownMenuContent: Pass, DropdownMenuItem: Pass, DropdownMenuTrigger: Pass };
});

const integration = (packageKey: string, displayName: string, category: string, isConnected = false) => ({
  id: packageKey,
  packageKey,
  displayName,
  description: '',
  iconUrl: '',
  categories: [category],
  isActive: true,
  isConnected,
  connectionId: isConnected ? `c_${packageKey}` : undefined,
  authConfig: { type: 'api_key' },
});

const NOTE = 'Not used on TexAu Cloud. These runs use TexAu credits.';

async function show(fixture: object) {
  getProviders.mockResolvedValue({ data: state.providers });
  render(
    <CapabilitiesProvider initial={fixture as never} source="backend">
      <IntegrationsPage />
    </CapabilitiesProvider>
  );
  await screen.findByText('Lemlist');
}

afterEach(cleanup);

test('hosted hides unconnected TexAu services and keeps a connected one with only Remove', async () => {
  state.providers = [
    integration('lemlist-package', 'Lemlist', 'crm'),
    integration('openrouter', 'OpenRouter', 'ai', true),
    integration('ai-ark', 'AI Ark', 'integration'),
  ];
  await show(hostedFixture);
  expect(screen.queryByText('AI Ark')).toBeNull();
  const row = screen.getByText('OpenRouter').closest('tr') as HTMLElement;
  expect(within(row).getByText(NOTE)).toBeTruthy();
  expect(within(row).getByText('Remove')).toBeTruthy();
  expect(within(row).queryByText(/Test connection|Replace|Connect$/)).toBeNull();
  expect(screen.getAllByRole('button', { name: 'Connect' })).toHaveLength(1);
});

test('hosted drops the filter of a hidden service', async () => {
  state.providers = [
    integration('lemlist-package', 'Lemlist', 'crm'),
    integration('openrouter', 'OpenRouter', 'ai'),
  ];
  await show(hostedFixture);
  expect(screen.getByText('Filters: CRM')).toBeTruthy();
});

test('self-hosted lists every provider as before', async () => {
  state.providers = [
    integration('lemlist-package', 'Lemlist', 'crm'),
    integration('openrouter', 'OpenRouter', 'ai', true),
    integration('ai-ark', 'AI Ark', 'integration'),
  ];
  await show(ossFixture);
  expect(screen.getByText('AI Ark')).toBeTruthy();
  expect(screen.getAllByRole('button', { name: 'Connect' })).toHaveLength(2);
  expect(screen.getByText('Test connection')).toBeTruthy();
  expect(screen.queryByText(NOTE)).toBeNull();
});

test('a saved key the provider rejected or never verified is not shown as Connected', async () => {
  state.providers = [
    integration('lemlist-package', 'Lemlist', 'crm'),
    { ...integration('zerobounce', 'ZeroBounce', 'crm', true), connectionStatus: 'error' },
    { ...integration('hunter', 'Hunter', 'crm', true), connectionStatus: 'expired' },
    { ...integration('apollo', 'Apollo', 'crm', true), connectionStatus: 'pending' },
    { ...integration('openrouter', 'OpenRouter', 'ai', true), connectionStatus: 'verified' },
  ];
  await show(ossFixture);
  const status = (name: string) => screen.getByText(name).closest('tr') as HTMLElement;
  expect(within(status('ZeroBounce')).getAllByText('Key rejected').length).toBeGreaterThan(0);
  expect(within(status('Hunter')).getAllByText('Key expired').length).toBeGreaterThan(0);
  expect(within(status('Apollo')).getAllByText('Not verified').length).toBeGreaterThan(0);
  expect(within(status('ZeroBounce')).queryByText('Connected')).toBeNull();
  expect(within(status('OpenRouter')).getAllByText('Connected').length).toBeGreaterThan(0);
});
