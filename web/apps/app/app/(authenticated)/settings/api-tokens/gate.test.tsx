import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { parseCapabilities } from '@/lib/capabilities';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { V3Provider } from '@/providers/V3Provider';
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import SettingsLayout from '../layout';
import ApiTokensPage from './page';

const caps = vi.hoisted(() => ({ agentAccessEnabled: false }));
const notFound = vi.hoisted(() =>
  vi.fn(() => {
    throw new Error('NEXT_NOT_FOUND');
  })
);

vi.mock('@/lib/capabilities.server', () => ({
  getCapabilities: async () => ({
    capabilities: { agentAccessEnabled: caps.agentAccessEnabled },
    source: 'backend',
  }),
}));

vi.mock('next/navigation', () => ({
  notFound,
  usePathname: () => '/settings/profile',
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));

vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => (
    <a href={href}>{children}</a>
  ),
}));

vi.mock('react-redux', () => ({
  useSelector: () => ({ id: 'ws1', role: 'OWNER' }),
}));

vi.mock('./ApiTokensPanel', () => ({
  ApiTokensPanel: () => <p>panel</p>,
}));

afterEach(() => {
  cleanup();
  notFound.mockClear();
  caps.agentAccessEnabled = false;
});

function renderNav(fixture: object, v3: boolean) {
  return render(
    <CapabilitiesProvider initial={fixture as never} source="backend">
      <V3Provider initial={v3}>
        <SettingsLayout>
          <p>child</p>
        </SettingsLayout>
      </V3Provider>
    </CapabilitiesProvider>
  );
}

const withFlag = (fixture: object, on: boolean) =>
  parseCapabilities({ ...fixture, agentAccessEnabled: on });

describe('the API tokens page', () => {
  test('is the 404 when the backend has agent access off', async () => {
    await expect(ApiTokensPage()).rejects.toThrow('NEXT_NOT_FOUND');
    expect(notFound).toHaveBeenCalledTimes(1);
  });

  test('renders the panel when agent access is on', async () => {
    caps.agentAccessEnabled = true;
    const page = await ApiTokensPage();
    render(page);
    expect(screen.getByText('panel')).toBeTruthy();
    expect(notFound).not.toHaveBeenCalled();
  });
});

describe('the settings nav entry', () => {
  test('older servers without the flag parse as off', () => {
    expect(parseCapabilities(ossFixture)?.agentAccessEnabled).toBe(false);
  });

  for (const [edition, fixture] of [
    ['hosted', hostedFixture],
    ['oss', ossFixture],
  ] as const) {
    for (const v3 of [true, false]) {
      test(`${edition}, v3 ${v3}: hidden when off, shown when on`, () => {
        renderNav(withFlag(fixture, false) as object, v3);
        expect(screen.queryByRole('link', { name: 'API tokens' })).toBeNull();
        cleanup();
        renderNav(withFlag(fixture, true) as object, v3);
        expect(
          screen.getByRole('link', { name: 'API tokens' }).getAttribute('href')
        ).toBe('/settings/api-tokens');
      });
    }
  }
});
