import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { render, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';

// The provider keeps a module-level fetch, so load a fresh copy per test.
async function load() {
  vi.resetModules();
  return await import('./CapabilitiesProvider');
}

beforeEach(() => {
  vi.stubEnv('NEXT_PUBLIC_API_URL', 'http://api/api/v1');
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

test('outside a provider billing is enabled on the default edition', async () => {
  const { useBillingEnabled } = await load();
  let seen: boolean | undefined;
  function Probe() {
    seen = useBillingEnabled();
    return null;
  }
  render(<Probe />);
  expect(seen).toBe(true);
});

test('backend source never fetches', async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  const { CapabilitiesProvider, useCapabilitiesSource } = await load();
  function Probe() {
    return <span>{useCapabilitiesSource()}</span>;
  }
  const view = render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <Probe />
    </CapabilitiesProvider>
  );
  expect(view.getByText('backend')).toBeTruthy();
  expect(fetchMock).not.toHaveBeenCalled();
});

test('default source fetches once and replaces the value', async () => {
  const fetchMock = vi.fn(async () => Response.json(hostedFixture));
  vi.stubGlobal('fetch', fetchMock);
  const { CapabilitiesProvider, useCapabilities } = await load();
  function Probe() {
    return <span data-testid="edition">{useCapabilities().edition}</span>;
  }
  const tree = (
    <CapabilitiesProvider initial={ossFixture as never} source="default">
      <Probe />
    </CapabilitiesProvider>
  );
  const first = render(tree);
  expect(first.getByTestId('edition').textContent).toBe('oss');
  await waitFor(() =>
    expect(first.getByTestId('edition').textContent).toBe('hosted')
  );
  first.unmount();
  const second = render(tree);
  await waitFor(() =>
    expect(second.getByTestId('edition').textContent).toBe('hosted')
  );
  expect(fetchMock).toHaveBeenCalledTimes(1);
});
