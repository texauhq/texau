import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import type { Action } from '@/services/types';
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { SelectProvider } from './SelectProvider';

const MONEY = 'Enrichments and AI run on TexAu credits. No provider keys needed.';

vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
vi.mock('@/hooks/useMoney', () => ({ useMoney: () => ({ moneyLine: MONEY }) }));
vi.mock('./ProviderCard', () => ({ ProviderCard: () => null }));
vi.mock('../../ProspectDetailTable/components/v3/EnrichmentPanel', () => ({
  consumptionLabel: (_v3: boolean, _credits: number, money: string | null) =>
    money ?? 'Each provider bills its own key.',
}));
// Radix dialogs load a second React copy under vitest; a plain stub is enough here.
vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  return { DialogFooter: Pass, DialogHeader: Pass, DialogTitle: Pass };
});

const richApi = { id: 'r', package: { packageKey: 'texau-v3-package', isTexauProvided: true } } as Action;
const hunter = { id: 'h', package: { packageKey: 'hunter', displayName: 'Hunter' } } as Action;

function show(fixture: object, selected: Action[], all = [richApi, hunter]) {
  render(
    <CapabilitiesProvider initial={fixture as never} source="backend">
      <SelectProvider
        selectedProviders={selected}
        maxProviderSelection={3}
        estimatedCredits={1}
        availableCredits={10}
        searchTerm=""
        onSearchChange={vi.fn()}
        isLoadingProviders={false}
        providersError={null}
        filteredSuggestedProviders={[]}
        filteredAllProviders={all}
        onProviderToggle={vi.fn()}
        onResetSelections={vi.fn()}
        onCancel={vi.fn()}
        onContinue={vi.fn()}
      />
    </CapabilitiesProvider>
  );
}

afterEach(cleanup);

test('hosted says no key is needed only when every chosen provider runs on TexAu credits', () => {
  show(hostedFixture, [richApi]);
  expect(screen.getByText(MONEY)).toBeTruthy();
  cleanup();
  show(hostedFixture, [], [richApi]);
  expect(screen.getByText(MONEY)).toBeTruthy();
  cleanup();
  for (const selected of [[richApi, hunter], [hunter], []]) {
    show(hostedFixture, selected);
    expect(screen.queryByText(/provider keys|bills its own key/i)).toBeNull();
    cleanup();
  }
});

test('self-hosted keeps its key line', () => {
  show(ossFixture, [hunter]);
  expect(screen.getByText('Each provider bills its own key.')).toBeTruthy();
});
