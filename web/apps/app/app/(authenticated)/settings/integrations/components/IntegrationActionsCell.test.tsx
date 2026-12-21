import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import type { Capabilities } from '@/lib/capabilities';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import type { IntegrationProvider } from '@/services/integrationsApi';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { ActionsCell } from './IntegrationActionsCell';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

// Radix menus load a second React copy under vitest; the connect path never opens one.
vi.mock('@repo/design-system/components/ui/dropdown-menu', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  return {
    DropdownMenu: Pass,
    DropdownMenuContent: Pass,
    DropdownMenuItem: Pass,
    DropdownMenuTrigger: Pass,
  };
});

afterEach(cleanup);

function provider(
  packageKey: string,
  type: string
): IntegrationProvider {
  return {
    id: packageKey,
    packageKey,
    displayName: packageKey,
    description: '',
    iconUrl: '',
    categories: [],
    isActive: true,
    isConnected: false,
    authConfig: { type },
  };
}

function renderCell(
  integration: IntegrationProvider,
  integrations: { hubspot: boolean; pipedrive: boolean; gohighlevel: boolean }
) {
  const context = { onConnect: vi.fn(), onRemove: vi.fn() };
  render(
    <CapabilitiesProvider
      initial={{ ...ossFixture, integrations } as Capabilities}
      source="backend"
    >
      <ActionsCell integration={integration} context={context} />
    </CapabilitiesProvider>
  );
  return context;
}

const off = { hubspot: false, pipedrive: false, gohighlevel: false };

test('an unconfigured OAuth CRM is disabled and names the bundled setup guide', () => {
  const context = renderCell(provider('HubspotPackage', 'oauth2'), off);
  const connect = screen.getByRole('button', { name: 'Connect' });
  expect((connect as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(connect);
  expect(context.onConnect).not.toHaveBeenCalled();
  expect(screen.getByText(/Not set up on this server/)).toBeTruthy();
  expect(screen.getByText('docs/public/self-hosting-crm-oauth.md')).toBeTruthy();
});

test('a configured OAuth CRM can connect', () => {
  const context = renderCell(provider('HubspotPackage', 'oauth2'), {
    ...off,
    hubspot: true,
  });
  fireEvent.click(screen.getByRole('button', { name: 'Connect' }));
  expect(context.onConnect).toHaveBeenCalledTimes(1);
  expect(screen.queryByText(/Not set up on this server/)).toBeNull();
});

test('providers that need no server credentials are never gated', () => {
  renderCell(provider('PipedrivePackage', 'api_key'), off);
  const connect = screen.getByRole('button', { name: 'Connect' });
  expect((connect as HTMLButtonElement).disabled).toBe(false);
});

test('composio providers are never gated by native CRM OAuth flags and can connect', () => {
  const context = renderCell(provider('SalesforcePackage', 'composio'), off);
  const connect = screen.getByRole('button', { name: 'Connect' });
  expect((connect as HTMLButtonElement).disabled).toBe(false);
  fireEvent.click(connect);
  expect(context.onConnect).toHaveBeenCalledTimes(1);
});

test('hosted: a TexAu service has no Connect, and a connected one has only Remove', () => {
  const show = (isConnected: boolean, fixture: object) => {
    const context = { onConnect: vi.fn(), onRemove: vi.fn(), onTest: vi.fn(), onReplace: vi.fn() };
    render(
      <CapabilitiesProvider initial={fixture as Capabilities} source="backend">
        <ActionsCell
          integration={{ ...provider('openrouter', 'api_key'), isConnected, connectionId: 'c1' }}
          context={context}
        />
      </CapabilitiesProvider>
    );
  };
  show(false, hostedFixture);
  expect(screen.queryByRole('button')).toBeNull();
  cleanup();
  show(true, hostedFixture);
  expect(screen.getByText('Remove')).toBeTruthy();
  expect(screen.queryByText(/Test connection|Replace|Disconnect/)).toBeNull();
  cleanup();
  show(true, ossFixture);
  expect(screen.getByText('Test connection')).toBeTruthy();
  expect(screen.getByText('Replace')).toBeTruthy();
});
