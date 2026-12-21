import { hasHostedSource } from '@/lib/buildOutput';
import type { CreditsExit } from '@/billing/creditsExit';
import {
  chargeLines,
  spendCheck,
} from '@/billing/money';
import { LEGACY_PRICING, type Pricing } from '@/lib/money';
import { ESTIMATE_RETRY } from '@/lib/runPlan';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { RunPopover, RunPopoverView, type RunRequest } from './RunPopover';

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({ user: null }),
}));

vi.mock('@/hooks/useActiveWorkspace', () => ({
  useActiveWorkspace: () => null,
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
    moneyLine: '',
    costLines: () => [],
    spendCheck: () => ({ ok: true }),
  }),
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: 'member', can: () => true, deny: () => undefined }),
}));

// Radix popper loads a second React copy in this workspace, so render the popover inline.
vi.mock('@repo/design-system/components/ui/popover', () => ({
  Popover: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  PopoverTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  PopoverContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

const estimateRun = vi.hoisted(() => vi.fn());
const runTable = vi.hoisted(() => vi.fn());

vi.mock('@/store/api/runApi', () => ({
  useRunEstimateMutation: () => [estimateRun],
  useRunTableMutation: () => [runTable],
}));

vi.mock('@/providers/CapabilitiesProvider', () => ({
  useBillingEnabled: () => false,
  useCapabilities: () => ({ richApiRequired: true }),
}));

vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi: vi.fn() }),
}));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: vi.fn() }),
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

const estimate = {
  willRun: 207,
  skipped: 33,
  credits: 207,
  lookups: [{ provider: 'RichAPI', credits: 207 }],
  aiUsd: 0,
};

const email = [{ id: 'col-email', name: 'Email' }];

afterEach(() => {
  cleanup();
});

function renderPopover(overrides?: {
  estimate?: typeof estimate;
  pricing?: Pricing;
  left?: number | null;
  creditsExit?: CreditsExit;
  hosted?: boolean;
  failedCount?: number;
  estimateError?: string | null;
  columns?: { id: string; name: string }[];
  selectedRowIds?: string[];
  firstRowIds?: string[];
  initialScope?: 'empty' | 'first10' | 'all';
}) {
  const onRun = vi.fn<(body: RunRequest) => void>();
  const onCancel = vi.fn();
  const columns = overrides?.columns ?? email;
  const pricing = overrides?.pricing ?? V3_PRICING;
  const left =
    overrides && 'left' in overrides ? (overrides.left ?? null) : 840;
  const hosted = overrides?.hosted ?? true;
  const perColumn = overrides?.estimate ?? estimate;
  render(
    <RunPopoverView
      columns={columns}
      selectedRowIds={overrides?.selectedRowIds ?? []}
      firstRowIds={overrides?.firstRowIds}
      estimates={Object.fromEntries(
        columns.map((column) => [column.id, perColumn])
      )}
      failedCount={overrides?.failedCount}
      estimateError={overrides?.estimateError}
      pricing={pricing}
      left={left}
      creditsExit={overrides?.creditsExit}
      hosted={hosted}
      rowCount={240}
      initialScope={overrides?.initialScope}
      onCancel={onCancel}
      onRun={onRun}
    />
  );
  return { onRun, onCancel, pricing, left, hosted };
}

test('shows the title, per-column count, and the kv summary', () => {
  const { onRun, pricing, left, hosted } = renderPopover();
  expect(screen.getByRole('heading', { name: 'Run Email?' })).toBeTruthy();
  expect(screen.getByText('207 to run')).toBeTruthy();
  expect(screen.getByText('240')).toBeTruthy();
  expect(screen.getByText('33 cells skipped. Not charged.')).toBeTruthy();
  expect(screen.getByText('207 cells in 207 rows')).toBeTruthy();
  expect(
    screen.getByText(chargeLines(estimate, left, hosted).join(' '))
  ).toBeTruthy();
  fireEvent.click(
    screen.getByRole('button', { name: 'Run 207 rows' })
  );
  expect(onRun).toHaveBeenCalledWith({
    columnIds: ['col-email'],
    onlyEmpty: true,
  });
});

test('names two columns and sums their estimates', () => {
  renderPopover({
    columns: [
      { id: 'col-email', name: 'Email' },
      { id: 'col-phone', name: 'Phone' },
    ],
  });
  expect(
    screen.getByRole('heading', { name: 'Run Email and Phone?' })
  ).toBeTruthy();
  expect(screen.getByText('414 cells')).toBeTruthy();
  expect(
    screen.getByRole('button', { name: 'Run 414 rows' })
  ).toBeTruthy();
});

test('sends statusIn failed when retry is ticked', () => {
  const { onRun } = renderPopover({
    failedCount: 4,
    selectedRowIds: ['r1', 'r2'],
  });
  expect(screen.getByText('2 selected rows')).toBeTruthy();
  fireEvent.click(
    screen.getByRole('checkbox', { name: 'Also retry 4 failed cells' })
  );
  fireEvent.click(
    screen.getByRole('button', { name: 'Run 207 rows' })
  );
  expect(onRun).toHaveBeenCalledWith({
    columnIds: ['col-email'],
    rowIds: ['r1', 'r2'],
    onlyEmpty: true,
    statusIn: ['failed'],
  });
});

test('hides the retry box with no failed cells and cancels', () => {
  const { onCancel } = renderPopover();
  expect(screen.queryByText(/Also retry/)).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
  expect(onCancel).toHaveBeenCalledOnce();
});

test('blocks the run when the estimate failed', () => {
  const { onRun } = renderPopover({ estimateError: ESTIMATE_RETRY });
  expect(screen.getByText(ESTIMATE_RETRY)).toBeTruthy();
  const button = screen.getByRole('button', { name: 'Run 207 rows' });
  expect((button as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(button);
  expect(onRun).not.toHaveBeenCalled();
});

test('disables the run after every column is unticked', () => {
  renderPopover();
  fireEvent.click(screen.getByRole('checkbox', { name: 'Email' }));
  const button = screen.getByRole('button', { name: 'Run' });
  expect((button as HTMLButtonElement).disabled).toBe(true);
});

test.runIf(hasHostedSource)('blocks a legacy run at zero credits and shows the top-up link', () => {
  const { onRun } = renderPopover({ pricing: LEGACY_PRICING, left: 0, creditsExit: 'buy_credits' });
  const check = spendCheck(estimate.credits, 0, LEGACY_PRICING, true, 'buy_credits');
  if (check.ok) {
    throw new Error('expected a blocked spend check');
  }
  expect(screen.getByText(check.message)).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Buy credits' }).getAttribute('href')
  ).toBe('/settings/usage?topup=1');
  fireEvent.click(
    screen.getByRole('button', { name: 'Run 207 rows' })
  );
  expect(onRun).not.toHaveBeenCalled();
});

test.runIf(hasHostedSource)('at zero credits an admin is sent to the owner and sees no link', () => {
  renderPopover({ pricing: LEGACY_PRICING, left: 0, creditsExit: 'ask_owner' });
  expect(screen.getByText(/Ask your workspace owner for more credits\./)).toBeTruthy();
  expect(screen.queryByRole('link')).toBeNull();
});

test('starts a lookup run on v3 even at zero credits charged', () => {
  const { onRun } = renderPopover({
    estimate: { ...estimate, credits: 0 },
    left: 0,
  });
  fireEvent.click(
    screen.getByRole('button', { name: 'Run 207 rows' })
  );
  expect(onRun).toHaveBeenCalledOnce();
});

test('starts the run on v3 when the balance is unknown', () => {
  const { onRun } = renderPopover({ left: null });
  fireEvent.click(
    screen.getByRole('button', { name: 'Run 207 rows' })
  );
  expect(onRun).toHaveBeenCalledOnce();
});

const TEN = Array.from({ length: 10 }, (_, i) => `row-${i}`);

test('All rows sends onlyEmpty false; First 10 rows sends 10 row ids', () => {
  const { onRun } = renderPopover({ firstRowIds: TEN });
  fireEvent.click(screen.getByRole('radio', { name: 'First 10 rows' }));
  fireEvent.click(screen.getByRole('button', { name: 'Run 207 rows' }));
  expect(onRun).toHaveBeenLastCalledWith({
    columnIds: ['col-email'],
    onlyEmpty: true,
    rowIds: TEN,
  });
  fireEvent.click(
    screen.getByRole('radio', { name: 'All rows, run filled cells again' })
  );
  fireEvent.click(screen.getByRole('button', { name: 'Run 207 rows' }));
  expect(onRun).toHaveBeenLastCalledWith({
    columnIds: ['col-email'],
    onlyEmpty: false,
  });
});

test('the scope choice has no credit wording when billing is off', () => {
  renderPopover({ hosted: false, firstRowIds: TEN });
  fireEvent.click(
    screen.getByRole('radio', { name: 'All rows, run filled cells again' })
  );
  const group = screen.getByRole('radiogroup', { name: 'What to run' });
  expect(group.textContent?.toLowerCase()).not.toContain('credit');
});

test('First 10 rows is hidden when rows are selected', () => {
  renderPopover({ selectedRowIds: ['a'], firstRowIds: TEN });
  expect(screen.queryByRole('radio', { name: 'First 10 rows' })).toBeNull();
});

const DOWNSTREAM_TOGGLE_RE = /Also run downstream columns/i;
const COL_B_C_RE = /Col B, Col C/;

test('RunPopover surfaces transitive descendant columns when runDownstream is toggled', () => {
  const onRun = vi.fn<(body: RunRequest) => void>();
  const cols = [
    { id: 'col-a', name: 'Col A', columnOrder: 1 },
    { id: 'col-b', name: 'Col B', columnOrder: 2, dependsOn: ['col-a'] },
    { id: 'col-c', name: 'Col C', columnOrder: 3, dependsOn: ['col-b'] },
    { id: 'col-x', name: 'Unrelated X', columnOrder: 4 },
  ];
  render(
    <RunPopoverView
      columns={cols}
      selectedRowIds={[]}
      estimates={{
        'col-a': estimate,
        'col-b': estimate,
        'col-c': estimate,
        'col-x': estimate,
      }}
      pricing={V3_PRICING}
      left={840}
      hosted
      rowCount={240}
      initialColumnIds={['col-a']}
      onRun={onRun}
    />
  );

  const downstreamToggle = screen.getByRole('checkbox', {
    name: DOWNSTREAM_TOGGLE_RE,
  });
  fireEvent.click(downstreamToggle);

  expect(screen.getByText(COL_B_C_RE)).toBeTruthy();
  const preview = screen.getByTestId('downstream-descendants-preview');
  expect(preview.textContent).toContain('Col B');
  expect(preview.textContent).toContain('Col C');
  expect(preview.textContent).not.toContain('Unrelated X');

  fireEvent.click(screen.getByRole('button', { name: 'Run 207 rows' }));
  expect(onRun).toHaveBeenLastCalledWith({
    columnIds: ['col-a'],
    onlyEmpty: false,
    runDownstream: true,
  });
});

test('RunPopoverView auto-cascade preview includes pure derived feeding autoTrigger and excludes static/regular child', () => {
  const onRun = vi.fn<(body: RunRequest) => void>();
  const cols = [
    { id: 'col-a', name: 'Col A', autoTrigger: true, columnType: 'processor', columnOrder: 1 },
    { id: 'col-d', name: 'Pure Derived', autoTrigger: false, columnType: 'derived', columnOrder: 2, dependsOn: ['col-a'] },
    { id: 'col-b', name: 'Auto B', autoTrigger: true, columnType: 'processor', columnOrder: 3, dependsOn: ['col-d'] },
    { id: 'col-stat', name: 'Static Dep', autoTrigger: true, columnType: 'static', columnOrder: 4, dependsOn: ['col-a'] },
    { id: 'col-child', name: 'Child Dep', autoTrigger: true, columnType: 'processor', parentColumnId: 'col-a', waterfallGroupId: null, columnOrder: 5, dependsOn: ['col-a'] },
  ];
  render(
    <RunPopoverView
      columns={[cols[0]!]}
      allColumnsForPreview={cols}
      selectedRowIds={[]}
      estimates={{ 'col-a': estimate }}
      pricing={V3_PRICING}
      left={840}
      hosted
      rowCount={240}
      initialColumnIds={['col-a']}
      onRun={onRun}
    />
  );

  const preview = screen.getByTestId('downstream-descendants-preview');
  expect(preview.textContent).toContain('Pure Derived');
  expect(preview.textContent).toContain('Auto B');
  expect(preview.textContent).not.toContain('Static Dep');
  expect(preview.textContent).not.toContain('Child Dep');
});


test.runIf(hasHostedSource)('renders the credits the backend charges per column, AI columns included', () => {
  render(
    <RunPopoverView
      columns={[
        { id: 'c_paid', name: 'Email Finder' },
        { id: 'c_free', name: 'Formula' },
        { id: 'c_ai', name: 'AI Summary' },
      ]}
      selectedRowIds={[]}
      estimates={{
        c_paid: { willRun: 10, skipped: 0, credits: 10, lookups: [], aiUsd: 0 },
        c_free: { willRun: 10, skipped: 0, credits: 0, lookups: [], aiUsd: 0 },
        c_ai: { willRun: 5, skipped: 0, credits: 5, lookups: [], aiUsd: 0.02 },
      }}
      pricing={V3_PRICING}
      left={100}
      hosted
      onRun={vi.fn()}
    />
  );

  expect(screen.getByTestId('run-column-credit-badge-c_paid').textContent).toBe('10 cr');
  expect(screen.getByTestId('run-column-credit-badge-c_free').textContent).toBe('Free');
  expect(screen.getByTestId('run-column-credit-badge-c_ai').textContent).toBe('5 cr');
});

test('opens with All rows preselected when asked, so Run sends onlyEmpty false', () => {
  const { onRun } = renderPopover({ initialScope: 'all' });
  fireEvent.click(screen.getByRole('button', { name: 'Run 207 rows' }));
  expect(onRun).toHaveBeenLastCalledWith({ columnIds: ['col-email'], onlyEmpty: false });
});

function mountRunPopover(initialScope: 'empty' | 'all') {
  estimateRun.mockReset();
  estimateRun.mockReturnValue({ unwrap: () => Promise.resolve(estimate) });
  const autoConfig = { run_settings: { auto_trigger: true } };
  const first = {
    id: 'col-a',
    columnType: 'processor',
    name: 'A',
    columnOrder: 1,
    processorConfig: autoConfig,
  };
  const later = { id: 'col-b', columnType: 'processor', name: 'B', columnOrder: 2 };
  render(
    <RunPopover
      tableId="t1"
      columns={[{ id: 'col-a', name: 'A', autoTrigger: true, columnOrder: 1 }]}
      laterColumns={[first, later]}
      selectedRowIds={[]}
      rowCount={240}
      initialScope={initialScope}
      open
      onOpenChange={vi.fn()}
    >
      <button type="button">trigger</button>
    </RunPopover>
  );
}

test('RunPopover keeps an auto-trigger column with a later column in an all-cells run', () => {
  mountRunPopover('all');
  expect(estimateRun).toHaveBeenCalledWith(
    expect.objectContaining({ columnIds: ['col-a'], onlyEmpty: false })
  );
});

test('RunPopover first estimate uses initialScope', () => {
  mountRunPopover('all');
  expect(estimateRun.mock.calls[0]?.[0]).toMatchObject({ onlyEmpty: false });
});
