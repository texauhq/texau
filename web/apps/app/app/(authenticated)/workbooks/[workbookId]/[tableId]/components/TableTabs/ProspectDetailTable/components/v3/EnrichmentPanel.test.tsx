import { hasHostedSource } from '@/lib/buildOutput';
import {
  moneyLine as buildMoneyLine,
  spendCheck,
} from '@/billing/money';
import { LEGACY_PRICING, type Pricing } from '@/lib/money';
import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import type { Action } from '@/services/types';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ProviderCard } from '../../../MenuModalBody/Waterfall/ProviderCard';
import {
  EnrichmentPanel,
  EnrichmentPanelView,
  EnrichmentPicker,
  actionBadge,
  actionGoal,
  GOALS,
  actionCostLabel,
  billedProviderName,
  gtmRank,
  columnHasProvider,
  confirmDiscard,
  consumptionLabel,
  enrichmentOpenAction,
  providerLine,
  tryLabel,
  tryResultLabel,
} from './EnrichmentPanel';

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: vi.fn() }),
  useParams: () => ({}),
}));

vi.mock('next/image', () => ({
  default: () => null,
}));

const v3On = vi.hoisted(() => ({ current: false }));
const currentUser = vi.hoisted(() => ({
  value: null as { id: string } | null,
}));
const currentActiveWorkspace = vi.hoisted(() => ({
  value: null as { id?: string; orgId: string } | null,
}));
const runTable = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const openConnectRichApi = vi.hoisted(() => vi.fn());

vi.mock('@/providers/V3Provider', () => ({
  useV3: () => v3On.current,
}));

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({ user: currentUser.value }),
}));

vi.mock('@/hooks/useActiveWorkspace', () => ({
  useActiveWorkspace: () => currentActiveWorkspace.value,
}));

vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi }),
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: Object.assign(vi.fn(), { error: toastError, success: toastSuccess, info: vi.fn() }),
}));

vi.mock('../ActionsPanel/EnrichmentsTab', () => ({
  EnrichmentsTab: ({
    onColumnAdded,
    onHeaderChange,
  }: {
    onColumnAdded?: (id: string) => void;
    onHeaderChange: (header: object | null) => void;
  }) => (
    <>
      <button type="button" onClick={() => onColumnAdded?.('col_new')}>
        Mock add column
      </button>
      {[true, false].map((onTexauCredits) => (
        <button
          key={String(onTexauCredits)}
          type="button"
          onClick={() =>
            onHeaderChange({ title: 'Action', onBack: vi.fn(), onTexauCredits })
          }
        >
          {onTexauCredits ? 'Open TexAu action' : 'Open CRM action'}
        </button>
      ))}
    </>
  ),
}));

vi.mock('../ActionsPanel/EditColumnForm', () => ({
  EditColumnForm: () => null,
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: 'member', can: () => true, deny: () => undefined }),
}));

vi.mock('@/hooks/useMoney', () => ({
  useMoney: () => ({
    pricing: {
      model: 'legacy',
      plan: 'unknown',
      limits: {
        workbooks: null,
        rowsPerWorkbook: null,
        actionsPerMonth: null,
        columns: null,
      },
      carryOverDays: 0,
    },
    left: null,
    moneyLine: null,
    costLines: () => [],
    spendCheck: () => ({ ok: true }),
  }),
}));

vi.mock('@/store/api/runApi', () => ({
  useRunEstimateMutation: () => [vi.fn()],
  useRunTableMutation: () => [runTable],
}));

const V3_PRICING: Pricing = {
  model: 'v3',
  plan: 'free',
  limits: {
    workbooks: 3,
    rowsPerWorkbook: 1000,
    actionsPerMonth: 1000,
    columns: 100,
  },
  carryOverDays: 30,
};

const hunterCard = {
  id: 'act_hunter',
  displayName: 'Hunter',
  description: 'Find work emails',
  package: { displayName: 'Hunter', iconUrl: '' },
  pricingConfig: { credits: { success_only: true } },
} as Action;

afterEach(() => {
  cleanup();
  v3On.current = false;
  currentUser.value = null;
  currentActiveWorkspace.value = null;
  runTable.mockReset();
  toastError.mockReset();
  openConnectRichApi.mockReset();
});

function renderPanel(
  overrides?: Partial<Parameters<typeof EnrichmentPanelView>[0]>
) {
  const onDelete = vi.fn<(tableId: string, columnId: string) => void>();
  const onClose = vi.fn<() => void>();
  render(
    <EnrichmentPanelView
      tableId="tb_1"
      columnId="col_email"
      title="Edit Work email"
      pricing={V3_PRICING}
      left={100}
      hosted
      moneyLine={buildMoneyLine(V3_PRICING, true)}
      providers={[{ id: 'col_email', key: 'TexAu credits' }]}
      onDelete={onDelete}
      onClose={onClose}
      {...overrides}
    >
      <p>the column form</p>
    </EnrichmentPanelView>
  );
  return { onDelete, onClose };
}

test('try label shows the credit ceiling on hosted and on legacy only', () => {
  expect(tryLabel(V3_PRICING, 5, true)).toBe('Try on 5 rows, up to 5 credits');
  expect(tryLabel(V3_PRICING, 1, true)).toBe('Try on 5 rows, up to 1 credit');
  expect(tryLabel(LEGACY_PRICING, 3, false)).toBe(
    'Try on 5 rows, up to 3 credits'
  );
  expect(tryLabel(V3_PRICING, 5, false)).toBe('Try on 5 rows');
  expect(tryLabel(V3_PRICING, 0, true)).toBe('Try on 5 rows');
  expect(tryLabel(V3_PRICING, null, true)).toBe('Try on 5 rows');
});

test('provider line names the TexAu credit on hosted and the billed key', () => {
  expect(providerLine('TexAu credits', true)).toBe('Runs on TexAu credits.');
  expect(providerLine('your RichAPI key', false)).toBe('Bills your RichAPI key.');
  expect(providerLine('your Hunter key', false)).toBe('Bills your Hunter key.');
});

test('tried rows read as value, running, waiting or the cell message', () => {
  const ctx = {
    provider: 'Hunter',
    key: 'your Hunter key',
  };
  expect(
    tryResultLabel({ value: 'ana@acme.com', status: 'completed' } as never, ctx)
  ).toBe('ana@acme.com');
  expect(
    tryResultLabel({ value: null, status: 'processing' } as never, ctx)
  ).toBe('Running');
  expect(tryResultLabel(undefined, ctx)).toBe('Waiting to run');
  expect(
    tryResultLabel(
      { value: null, status: 'failed', errorCode: 'key_revoked' } as never,
      ctx
    )
  ).toMatch(/Hunter rejected your Hunter key/);
});

test('the panel holds the column form, the money lines and the provider key', () => {
  renderPanel();
  expect(screen.getByRole('heading', { name: 'Edit Work email' })).toBeTruthy();
  expect(screen.getByText('the column form')).toBeTruthy();
  expect(
    screen.getByText(buildMoneyLine(V3_PRICING, true) as string)
  ).toBeTruthy();
  expect(screen.getByText('100 credits left.')).toBeTruthy();
  expect(screen.getByText(providerLine('TexAu credits', true))).toBeTruthy();
});

test.runIf(hasHostedSource)('a failed spend check shows why and how to top up', () => {
  const block = spendCheck(5, 0, V3_PRICING, true, 'buy_credits');
  renderPanel({ left: 0, tryBlock: block });
  if (block.ok) throw new Error('expected a block');
  expect(screen.getByRole('alert').textContent).toContain(block.message);
  expect(
    screen.getByRole('link', { name: 'Buy credits' }).getAttribute('href')
  ).toBe('/settings/usage?topup=1');
  cleanup();
  renderPanel({ left: 0, tryBlock: spendCheck(5, 0, V3_PRICING, true, 'ask_owner') });
  expect(screen.getByRole('alert').textContent).toContain('Ask your workspace owner for more credits.');
  expect(screen.queryByRole('link')).toBeNull();
});

test('add mode offers Run on N rows after adding with its cost', () => {
  const onChange = vi.fn();
  renderPanel({
    columnId: undefined,
    runAfter: { checked: true, rows: 120, cost: '120 rows.', onChange },
  });
  const box = screen.getByRole('checkbox', {
    name: 'Run on 120 rows after adding',
  });
  fireEvent.click(box);
  expect(onChange).toHaveBeenCalledWith(false);
  expect(screen.getByText('120 rows.')).toBeTruthy();
});

test('tried rows list under the form', () => {
  renderPanel({ results: [{ rowId: 'r1', label: 'ana@acme.com' }] });
  const results = screen.getByRole('region', { name: 'Try results' });
  expect(results.textContent).toContain('Row 1');
  expect(results.textContent).toContain('ana@acme.com');
});

test('back on a draft calls delete', () => {
  const { onDelete, onClose } = renderPanel({
    draft: true,
    columnId: 'col_draft',
  });
  fireEvent.click(screen.getByRole('button', { name: 'Close' }));
  expect(onDelete).toHaveBeenCalledWith('tb_1', 'col_draft');
  expect(onClose).toHaveBeenCalledOnce();
});

test('back on a saved column does not delete', () => {
  const { onDelete, onClose } = renderPanel({
    draft: false,
    columnId: 'col_saved',
  });
  fireEvent.click(screen.getByRole('button', { name: 'Close' }));
  expect(onDelete).not.toHaveBeenCalled();
  expect(onClose).toHaveBeenCalledOnce();
});

test('back inside the form steps back instead of closing', () => {
  const onBack = vi.fn();
  const { onClose } = renderPanel({ onBack });
  fireEvent.click(screen.getByRole('button', { name: 'Back' }));
  expect(onBack).toHaveBeenCalledOnce();
  expect(onClose).not.toHaveBeenCalled();
});

test('back arrow shows only with a previous view, close always', () => {
  renderPanel();
  expect(screen.queryByRole('button', { name: 'Back' })).toBeNull();
  expect(screen.getByRole('button', { name: 'Close' })).toBeTruthy();
  cleanup();
  renderPanel({ onBack: vi.fn() });
  expect(screen.getByRole('button', { name: 'Back' })).toBeTruthy();
});

test('panel can inherit the available width from its host', () => {
  renderPanel();
  const panel = document.querySelector('[data-panel="open"]');
  expect(panel).toBeTruthy();
  expect((panel as HTMLElement).style.width).toBe('');
});

test('a dirty editor asks before another panel opens', () => {
  const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
  expect(confirmDiscard(false)).toBe(true);
  expect(ask).not.toHaveBeenCalled();
  expect(confirmDiscard(true)).toBe(false);
  expect(ask).toHaveBeenCalledWith(
    expect.stringContaining('Discard unsaved changes?')
  );
  ask.mockRestore();
});

test('cancelling discard leaves a draft column and its editor open', () => {
  const { onDelete, onClose } = renderPanel({ draft: true, canClose: () => false });
  fireEvent.click(screen.getByRole('button', { name: 'Close' }));
  expect(onDelete).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();
  expect(screen.getByText('the column form')).toBeTruthy();
});

test('the same saved column stays open and a different column replaces it', () => {
  const saved = { columnId: 'col_email', draft: false };
  expect(enrichmentOpenAction(saved, saved)).toBe('keep');
  expect(
    enrichmentOpenAction(saved, { columnId: 'col_phone', draft: false })
  ).toBe('replace');
  expect(enrichmentOpenAction(saved, { draft: true })).toBe('replace');
  expect(enrichmentOpenAction(null, { draft: true })).toBe('replace');
  expect(
    enrichmentOpenAction(
      { draft: true },
      { columnId: 'col_email', draft: false }
    )
  ).toBe('replace');
});

test('flag-off cost copy stays on credits and the flag-on copy bills the key', () => {
  expect(actionCostLabel(false, 'Hunter', 2, 'row')).toBe('2 credits / row');
  expect(actionCostLabel(false, 'Hunter', 0, 'row')).toBe('Free');
  expect(actionCostLabel(true, 'Hunter', 2, 'row')).toBe('');
  const hubspot = { displayName: 'List Contacts (HubSpot)', package: { displayName: 'HubSpot', isSystemPackage: true, isTexauProvided: false } };
  expect(actionCostLabel(true, billedProviderName(hubspot), 2, 'row')).toBe('');
  expect(billedProviderName({ package: { displayName: 'Hunter', isTexauProvided: true } })).toBe('RichAPI');
  expect(billedProviderName({ displayName: 'Phone Finder (Waterfall)' })).toBe('RichAPI');
  const aiArk = { package: { displayName: 'AI Ark', packageKey: 'ai-ark', isTexauProvided: true } };
  expect(billedProviderName(aiArk)).toBe('AI Ark');
  expect(billedProviderName(aiArk, false)).toBeNull();
  expect(billedProviderName({ package: { packageKey: 'texau-v3-package', isTexauProvided: true } })).toBe('RichAPI');
  expect(billedProviderName({ displayName: 'Custom action' })).toBeNull();
  expect(billedProviderName({ package: { isTexauProvided: true } }, false)).toBeNull();
  expect(billedProviderName({ displayName: 'Email Finder Using LinkedIn Url (Waterfall)' }, false)).toBeNull();
  expect(billedProviderName({ package: { isTexauProvided: true } })).toBe('RichAPI');
  expect(billedProviderName({ displayName: 'Email Finder Using LinkedIn Url (Waterfall)' })).toBe('RichAPI');
  expect(billedProviderName({ displayName: 'List Contacts (HubSpot)' })).toBe('HubSpot');
  expect(billedProviderName({ displayName: 'Clean Domain URL (Utility)' })).toBeNull();
  expect(actionCostLabel(true, null, 0, 'row')).toBe('');
  expect(consumptionLabel(false, 3)).toBe(
    '3 credits per successful enrichment'
  );
  expect(consumptionLabel(true, 3)).toBe('Each provider bills its own key.');
  const hosted = buildMoneyLine(V3_PRICING, true);
  expect(consumptionLabel(true, 3, hosted)).toBe(hosted);
  expect(actionCostLabel(true, 'Hunter', 2, 'row', hosted)).toBe(hosted);
  expect(consumptionLabel(false, 3, hosted)).toBe(
    '3 credits per successful enrichment'
  );
});

test('no provider card shows a rating or the invented row cost', () => {
  v3On.current = false;
  render(
    <ProviderCard
      provider={hunterCard}
      isSelected={false}
      onToggle={() => undefined}
      selectionIndex={0}
    />
  );
  expect(screen.queryByText('5.0')).toBeNull();
  expect(screen.queryByText('0.5 / row')).toBeNull();
  expect(screen.queryByText(/rating/i)).toBeNull();
});

test('hosted: a provider card of a TexAu service runs on credits', () => {
  v3On.current = true;
  const card = (fixture: object) =>
    render(
      <CapabilitiesProvider initial={fixture as never} source="backend">
        <ProviderCard
          provider={
            {
              ...hunterCard,
              package: { displayName: 'Rich Api', packageKey: 'texau-v3-package', isTexauProvided: true },
            } as Action
          }
          isSelected={false}
          onToggle={() => undefined}
          selectionIndex={0}
        />
      </CapabilitiesProvider>
    );
  card(hostedFixture);
  expect(screen.getByText('Runs on TexAu credits.')).toBeTruthy();
  expect(screen.queryByText(/Bills your/)).toBeNull();
  cleanup();
  card(ossFixture);
  expect(screen.getByText('Bills your Rich Api key.')).toBeTruthy();
});

test('hosted: AI and RichAPI actions show credits, never a key', () => {
  for (const packageKey of ['openrouter', 'richapi', 'ai-ark']) {
    const action = {
      categories: ['ai'],
      actionLabels: { requiresApiKey: true },
      package: { displayName: 'X', packageKey, isTexauProvided: false },
      pricingConfig: { credits: { basic: 2 } },
    } as never;
    expect(actionBadge(action, true, false)).toEqual({ type: 'paid', amount: 2, unit: 'row' });
    expect(actionBadge(action, false, true)).toEqual({ type: 'key' });
    expect(billedProviderName(action, false)).toBeNull();
    expect(billedProviderName(action, true)).toBe('X');
  }
});

test('a flag-on provider card bills the key', () => {
  v3On.current = true;
  render(
    <ProviderCard
      provider={hunterCard}
      isSelected={false}
      onToggle={() => undefined}
      selectionIndex={0}
    />
  );
  expect(screen.getByText('Bills your Hunter key.')).toBeTruthy();
  expect(screen.queryByText('5.0')).toBeNull();
  expect(screen.queryByText('0.5 / row')).toBeNull();
});

test('a plain column has no provider, so no billing line', () => {
  expect(columnHasProvider({ columnType: 'static' })).toBe(false);
  expect(columnHasProvider({ columnType: 'processor' })).toBe(true);
  expect(columnHasProvider(undefined)).toBe(false);
});

const FAVORITES_KEY = 'texau.enrichment.favorites';

// Node's experimental localStorage shadows jsdom's; use a plain map.
function installStorage() {
  const map = new Map<string, string>();
  const storage = {
    getItem: (key: string) => map.get(key) ?? null,
    setItem: (key: string, value: string) => void map.set(key, value),
    removeItem: (key: string) => void map.delete(key),
    clear: () => map.clear(),
  };
  for (const target of [globalThis, window]) {
    Object.defineProperty(target, 'localStorage', {
      configurable: true,
      value: storage,
    });
  }
  return storage;
}

const pickerActions = [
  { actionKey: 'util', displayName: 'Format Datetime (Utility)' },
  { actionKey: 'web', displayName: 'Get Web Meta Tags' },
  { actionKey: 'phone', displayName: 'Phone Finder (Waterfall)' },
  {
    actionKey: 'email',
    displayName: 'Email Finder Using Name and Company Domain (Waterfall)',
  },
];

function actionKeys() {
  return [...document.querySelectorAll('[data-action-key]')].map((el) =>
    el.getAttribute('data-action-key')
  );
}

test('starring an action shows it under Favorites and persists across a remount', () => {
  installStorage();
  const view = render(
    <EnrichmentPicker actions={pickerActions} search="" onPick={() => undefined} />
  );
  const email = document.querySelector('[data-action-key="email"]') as HTMLElement;
  fireEvent.click(within(email).getByRole('button', { name: 'Add to favorites' }));
  expect(toastSuccess).toHaveBeenCalledWith('Added to favorites');
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Favorites' }));
  expect(actionKeys()).toEqual(['email']);
  expect(
    screen.getByRole('button', { name: 'Remove from favorites' })
  ).toBeTruthy();
  view.unmount();

  render(
    <EnrichmentPicker actions={pickerActions} search="" onPick={() => undefined} />
  );
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Favorites' }));
  expect(actionKeys()).toEqual(['email']);
  expect(JSON.parse(window.localStorage.getItem(FAVORITES_KEY) ?? '[]')).toEqual([
    'email',
  ]);
});

test('Suggested lists actions that match a GTM rank, sorted by gtmRank', () => {
  installStorage();
  render(
    <EnrichmentPicker actions={pickerActions} search="" onPick={() => undefined} />
  );
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Suggested' }));
  expect(actionKeys()).toEqual(['email', 'phone']);
});

test('a Suggested tab with no matches shows the empty message', () => {
  installStorage();
  render(
    <EnrichmentPicker
      actions={pickerActions}
      search="meta"
      empty={<p>Nothing here</p>}
      onPick={() => undefined}
    />
  );
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Suggested' }));
  expect(actionKeys()).toEqual([]);
  expect(screen.getByText('Nothing here')).toBeTruthy();
});

test('bad JSON in the favorites key still renders the picker', () => {
  installStorage().setItem(FAVORITES_KEY, '{not json');
  render(
    <EnrichmentPicker actions={pickerActions} search="" onPick={() => undefined} />
  );
  expect(actionKeys()).toHaveLength(pickerActions.length);
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Favorites' }));
  expect(screen.getByText('Star an enrichment to keep it here.')).toBeTruthy();
});

test('search filters inside the active tab', () => {
  installStorage();
  render(
    <EnrichmentPicker
      actions={pickerActions}
      search="phone"
      onPick={() => undefined}
    />
  );
  expect(actionKeys()).toEqual(['phone']);
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Suggested' }));
  expect(actionKeys()).toEqual(['phone']);
});

test('an empty Favorites tab asks the user to star an enrichment', () => {
  installStorage();
  render(
    <EnrichmentPicker actions={pickerActions} search="" onPick={() => undefined} />
  );
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Favorites' }));
  expect(screen.getByText('Star an enrichment to keep it here.')).toBeTruthy();
  expect(actionKeys()).toEqual([]);
});

test('core GTM enrichments rank before scrapers and utilities', () => {
  const names = [
    'Normalize Phone',
    'Get Web Meta Tags',
    'Find LinkedIn Url By Email',
    'Enrich Profile',
    'Phone Finder (Waterfall)',
    'Email Finder Using Name and Company Domain (Waterfall)',
    'Format Datetime (Utility)',
  ];
  const sorted = [...names].sort((a, b) => gtmRank(a) - gtmRank(b));
  expect(sorted).toEqual([
    'Email Finder Using Name and Company Domain (Waterfall)',
    'Phone Finder (Waterfall)',
    'Enrich Profile',
    'Find LinkedIn Url By Email',
    'Get Web Meta Tags',
    'Normalize Phone',
    'Format Datetime (Utility)',
  ]);
});

test('actionGoal puts waterfalls first and sorts CRM and utilities', () => {
  expect(GOALS[0]).toBe('Waterfalls');
  expect(actionGoal({ displayName: 'Email Finder (Waterfall)' } as never)).toBe('Waterfalls');
  expect(actionGoal({ displayName: 'HubSpot Get Contact' } as never)).toBe('CRM');
  expect(actionGoal({ displayName: 'Clean Domain URL (Utility)' } as never)).toBe('Utilities');
});

test('actionBadge: your key, free, paid, and nothing without billing', () => {
  const byo = { actionLabels: { requiresApiKey: true }, package: { isTexauProvided: false } } as never;
  expect(actionBadge(byo, true)).toEqual({ type: 'key' });
  const paid = { pricingConfig: { credits: { basic: 2, success_only: true } } } as never;
  expect(actionBadge(paid, true)).toEqual({ type: 'paid', amount: 2, unit: 'row' });
  expect(actionBadge(paid, false)).toBeNull();
  expect(actionBadge({ pricingConfig: { credits: { basic: 0, success_only: true } } } as never, true)).toEqual({ type: 'free' });
});

test('actionBadge: TexAu-provided AI Ark is your key on self-hosted, none on hosted', () => {
  const aiArk = { actionLabels: { requiresApiKey: true }, package: { packageKey: 'ai-ark', isTexauProvided: true } } as never;
  expect(actionBadge(aiArk, false)).toEqual({ type: 'key' });
  expect(actionBadge(aiArk, false, false)).toBeNull();
  const rich = { actionLabels: { requiresApiKey: true }, package: { packageKey: 'texau-v3-package', isTexauProvided: true } } as never;
  expect(actionBadge(rich, false)).toBeNull();
});

test('actionBadge: key badge shows without billing, empty action has no badge', () => {
  expect(actionBadge({ actionLabels: { requiresApiKey: true }, package: { isTexauProvided: false } } as never, false)).toEqual({ type: 'key' });
  expect(actionBadge({} as never, true)).toBeNull();
});

test('EnrichmentPanel defaults runAfter to false and does not auto-run on add', async () => {
  currentUser.value = { id: 'u1' };
  currentActiveWorkspace.value = { id: 'ws_1', orgId: 'o1' };

  render(
    <EnrichmentPanel
      tableId="tb_1"
      columns={[]}
      rows={[{ id: 'r1' } as never]}
      rowCount={1}
      onSaved={vi.fn()}
      onDelete={vi.fn()}
      onClose={vi.fn()}
    />
  );

  const checkbox = await screen.findByRole('checkbox', {
    name: /Run on 1 rows after adding/i,
  });
  expect((checkbox as HTMLInputElement).checked).toBe(false);

  fireEvent.click(await screen.findByRole('button', { name: 'Mock add column' }));
  expect(runTable).not.toHaveBeenCalled();
});

test('EnrichmentPanel opens Connect RichAPI in-place when run-after fails with RICHAPI_NOT_CONNECTED', async () => {
  currentUser.value = { id: 'u1' };
  currentActiveWorkspace.value = { id: 'w1', orgId: 'o1' };
  runTable.mockReturnValue({
    unwrap: () =>
      Promise.reject({ status: 409, data: { code: 'RICHAPI_NOT_CONNECTED' } }),
  });

  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
    <EnrichmentPanel
      tableId="tb_1"
      columns={[]}
      rows={[{ id: 'r1' } as never]}
      rowCount={1}
      viewSelection={{ mode: 'all', search: 'acme', excludedRowIds: [] }}
      onSaved={vi.fn()}
      onDelete={vi.fn()}
      onClose={vi.fn()}
    />
    </CapabilitiesProvider>
  );

  const checkbox = await screen.findByRole('checkbox', {
    name: /Run on 1 rows after adding/i,
  });
  fireEvent.click(checkbox);
  fireEvent.click(await screen.findByRole('button', { name: 'Mock add column' }));

  await vi.waitFor(() => expect(toastError).toHaveBeenCalled());
  expect(runTable.mock.calls[0][0].body.selection).toEqual({ mode: 'all', search: 'acme', excludedRowIds: [] });
  expect(openConnectRichApi).toHaveBeenCalledOnce();
});

test('hosted: a run refused for a missing RichAPI key never asks for one', async () => {
  currentUser.value = { id: 'u1' };
  currentActiveWorkspace.value = { id: 'w1', orgId: 'o1' };
  runTable.mockReturnValue({
    unwrap: () =>
      Promise.reject({ status: 409, data: { code: 'RICHAPI_NOT_CONNECTED' } }),
  });

  render(
    <CapabilitiesProvider initial={hostedFixture as never} source="backend">
    <EnrichmentPanel
      tableId="tb_1"
      columns={[]}
      rows={[{ id: 'r1' } as never]}
      rowCount={1}
      viewSelection={{ mode: 'all', search: 'acme', excludedRowIds: [] }}
      onSaved={vi.fn()}
      onDelete={vi.fn()}
      onClose={vi.fn()}
    />
    </CapabilitiesProvider>
  );

  const checkbox = await screen.findByRole('checkbox', {
    name: /Run on 1 rows after adding/i,
  });
  fireEvent.click(checkbox);
  fireEvent.click(await screen.findByRole('button', { name: 'Mock add column' }));

  await vi.waitFor(() => expect(toastError).toHaveBeenCalled());
  expect(runTable.mock.calls[0][0].body.selection).toEqual({ mode: 'all', search: 'acme', excludedRowIds: [] });
  expect(openConnectRichApi).not.toHaveBeenCalled();
  expect(toastError).toHaveBeenCalledWith('The run did not start.');
});

test('[QA22] favourite star button sits inside the card wrapper without triggering card click', () => {
  installStorage();
  toastSuccess.mockClear();
  const onCardClick = vi.fn();
  render(
    <EnrichmentPicker
      actions={pickerActions}
      search=""
      renderAction={(action) => (
        <button
          type="button"
          data-testid={`card-${action.actionKey}`}
          onClick={onCardClick}
        >
          {action.displayName}
        </button>
      )}
    />
  );
  const card = screen.getByTestId('card-email');
  const cardWrapper = card.parentElement as HTMLElement;
  const row = document.querySelector('[data-action-key="email"]') as HTMLElement;
  const starButton = within(row).getByRole('button', { name: 'Add to favorites' });
  expect(cardWrapper.contains(starButton)).toBe(true);
  expect(cardWrapper.className).toContain('relative');
  expect(cardWrapper.className).not.toContain('pr-8');
  expect(cardWrapper.className).toContain('[&>button:first-child]:pr-10');
  expect(starButton.className).toContain('absolute');
  expect(starButton.className).toContain('right-2');
  expect(starButton.className).toContain('top-2');

  fireEvent.click(starButton);
  expect(onCardClick).not.toHaveBeenCalled();
  expect(starButton.getAttribute('aria-pressed')).toBe('true');
  expect(starButton.getAttribute('aria-label')).toBe('Remove from favorites');
  expect(toastSuccess).toHaveBeenCalledExactlyOnceWith('Added to favorites');
});

test('[QA22] starring a lightweight search result keeps other results unstarred', () => {
  installStorage();
  render(<EnrichmentPicker actions={[
    { actionKey: '', id: 'one', displayName: 'First action' },
    { actionKey: '', id: 'two', displayName: 'Second action' },
  ]} search="" />);
  fireEvent.click(screen.getAllByRole('button', { name: 'Add to favorites' })[0]);
  expect(screen.getAllByRole('button', { name: 'Remove from favorites' })).toHaveLength(1);
  fireEvent.mouseDown(screen.getByRole('tab', { name: 'Favorites' }));
  expect(screen.getByRole('button', { name: 'First action' })).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Second action' })).toBeNull();
});

const KEYLESS = 'Enrichments and AI run on TexAu credits. No provider keys needed.';

function showPanel(fixture: object, column?: object) {
  return render(
    <CapabilitiesProvider initial={fixture as never} source="backend">
      <EnrichmentPanel
        tableId="tb_1"
        columnId={column ? 'c1' : undefined}
        columns={column ? [{ id: 'c1', name: 'C', columnType: 'processor', ...column } as never] : []}
        rows={[]}
        rowCount={0}
        onSaved={vi.fn()}
        onDelete={vi.fn()}
        onClose={vi.fn()}
      />
    </CapabilitiesProvider>
  );
}

test.runIf(hasHostedSource)('hosted: the add panel says no key is needed only for an action on TexAu credits', () => {
  showPanel(hostedFixture);
  expect(screen.queryByText(KEYLESS)).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Open TexAu action' }));
  expect(screen.getByText(KEYLESS)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Open CRM action' }));
  expect(screen.queryByText(KEYLESS)).toBeNull();
});

test.runIf(hasHostedSource)('hosted: the edit panel says no key is needed only for a column on TexAu credits', () => {
  showPanel(hostedFixture, {
    action: { package: { packageKey: 'texau-v3-package', displayName: 'Rich Api', isTexauProvided: true } },
  });
  expect(screen.getByText(KEYLESS)).toBeTruthy();
  cleanup();
  showPanel(hostedFixture, {
    action: { package: { packageKey: 'HubspotPackage', displayName: 'HubSpot' } },
  });
  expect(screen.queryByText(KEYLESS)).toBeNull();
});

test('self-hosted: the panel keeps its key line for every action', () => {
  const line = 'Each provider bills its own key.';
  showPanel(ossFixture);
  expect(screen.getByText(line)).toBeTruthy();
  cleanup();
  showPanel(ossFixture, {
    action: { package: { packageKey: 'HubspotPackage', displayName: 'HubSpot' } },
  });
  expect(screen.getByText(line)).toBeTruthy();
});
