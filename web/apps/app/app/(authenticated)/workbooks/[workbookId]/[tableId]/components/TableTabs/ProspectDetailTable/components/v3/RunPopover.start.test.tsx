import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { ESTIMATE_RETRY, runPopoverColumns } from '@/lib/runPlan';
import { RunPopover } from './RunPopover';

const estimateOk = {
  willRun: 3,
  skipped: 0,
  credits: 3,
  lookups: [] as [],
  aiUsd: 0,
};

const m = vi.hoisted(() => {
  const estimate = vi.fn(async (_arg: { columnIds?: string[] }) => ({
    willRun: 3,
    skipped: 0,
    credits: 3,
    lookups: [] as [],
    aiUsd: 0,
  }));
  const runTable = vi.fn();
  return {
    runTable,
    estimate,
    estimateTrigger: (arg: unknown) => ({
      unwrap: () => estimate(arg as { columnIds?: string[] }),
    }),
    runTrigger: (arg: unknown) => ({ unwrap: () => runTable(arg) }),
    toast: Object.assign(vi.fn(), { error: vi.fn(), info: vi.fn() }),
    openConnectRichApi: vi.fn(),
  };
});

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi: m.openConnectRichApi }),
}));
vi.mock('@/lib/edition', () => ({
  isHosted: () => true,
  edition: () => 'hosted' as const,
}));
vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({ user: { id: 'u1' } }),
}));
vi.mock('@/hooks/useActiveWorkspace', () => ({
  useActiveWorkspace: () => ({ id: 'w1', orgId: 'o1' }),
}));
vi.mock('@/hooks/useMoney', () => ({
  useMoney: () => ({
    pricing: {
      model: 'v3',
      plan: 'free',
      limits: {
        workbooks: 3,
        rowsPerWorkbook: 1000,
        actionsPerMonth: 1000,
        columns: 100,
      },
      carryOverDays: 30,
    },
    left: 500,
  }),
}));
vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: 'member', can: () => true, deny: () => undefined }),
}));
vi.mock('@/store/api/runApi', () => ({
  useRunEstimateMutation: () => [m.estimateTrigger],
  useRunTableMutation: () => [m.runTrigger],
}));
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast: m.toast }));
vi.mock('@repo/design-system/components/ui/popover', () => {
  const Pass = ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  );
  return { Popover: Pass, PopoverTrigger: Pass, PopoverContent: Pass };
});

afterEach(() => {
  cleanup();
  m.runTable.mockReset();
  m.estimate.mockReset();
  m.estimate.mockImplementation(async () => estimateOk);
  m.toast.mockClear();
  m.toast.error.mockClear();
  m.toast.info.mockClear();
  m.openConnectRichApi.mockReset();
});

function renderOpen(
  columns: Array<{
    id: string;
    name: string;
    autoTrigger?: boolean;
    columnOrder?: number;
  }>,
  initialColumnIds?: string[],
  fixture: object = ossFixture
) {
  render(
    <CapabilitiesProvider initial={{ ...fixture, billingEnabled: true } as never} source="backend">
    <RunPopover
      tableId="t1"
      columns={columns}
      selectedRowIds={[]}
      rowCount={3}
      initialColumnIds={initialColumnIds}
      open
      onOpenChange={vi.fn()}
      onRan={vi.fn()}
    >
      <span />
    </RunPopover>
    </CapabilitiesProvider>
  );
}

async function enabledRunButton() {
  const run = await screen.findByRole('button', { name: /^Run / });
  await vi.waitFor(() =>
    expect((run as HTMLButtonElement).disabled).toBe(false)
  );
  return run;
}

test('an auto-trigger column with a later column does not disable Start', async () => {
  m.estimate.mockImplementation(async (arg: { columnIds?: string[] }) => {
    if (arg.columnIds?.[0] === 'echo') {
      throw { status: 400, data: { message: 'refused' } };
    }
    return estimateOk;
  });
  renderOpen([
    { id: 'echo', name: 'Echo', autoTrigger: true, columnOrder: 1 },
    { id: 'email', name: 'Email', columnOrder: 2 },
  ]);
  const run = await enabledRunButton();
  const estimated = m.estimate.mock.calls.map(
    (call) => (call[0] as { columnIds?: string[] }).columnIds?.[0]
  );
  expect(estimated).not.toContain('echo');
  fireEvent.click(run);
  await vi.waitFor(() => expect(m.runTable).toHaveBeenCalled());
  const started = m.runTable.mock.calls.map(
    (call) =>
      (call[0] as { body: { columnIds: string[] } }).body.columnIds[0]
  );
  expect(started).toEqual(['email']);
});

test('one column estimate failure still enables Start for the others', async () => {
  m.estimate.mockImplementation(async (arg: { columnIds?: string[] }) => {
    if (arg.columnIds?.[0] === 'phone') {
      throw { status: 400, data: { message: 'refused' } };
    }
    return estimateOk;
  });
  renderOpen([
    { id: 'email', name: 'Email' },
    { id: 'phone', name: 'Phone' },
  ]);
  const run = await enabledRunButton();
  fireEvent.click(run);
  await vi.waitFor(() => expect(m.runTable).toHaveBeenCalled());
  const started = m.runTable.mock.calls.map(
    (call) =>
      (call[0] as { body: { columnIds: string[] } }).body.columnIds[0]
  );
  expect(started).toEqual(['email']);
});

test('an auto-trigger column followed by a datasource says it runs by itself', async () => {
  const columns = [
    {
      id: 'echo',
      columnType: 'derived' as const,
      displayName: 'Echo',
      columnOrder: 1,
      derivedConfig: { run_settings: { auto_trigger: true } },
    },
    {
      id: 'feed',
      columnType: 'datasource' as const,
      name: 'Feed',
      columnOrder: 2,
    },
  ];
  render(
    <RunPopover
      tableId="t1"
      columns={runPopoverColumns(columns)}
      laterColumns={columns}
      selectedRowIds={[]}
      rowCount={3}
      open
      onOpenChange={vi.fn()}
      onRan={vi.fn()}
    >
      <span />
    </RunPopover>
  );
  expect(
    screen.queryByText('Echo runs by itself when its inputs change')
  ).toBeTruthy();
  expect(m.estimate).not.toHaveBeenCalled();
});

test('a column-scoped run on an omitted auto-trigger column says it runs by itself', async () => {
  renderOpen(
    [
      { id: 'echo', name: 'Echo', autoTrigger: true, columnOrder: 1 },
      { id: 'email', name: 'Email', columnOrder: 2 },
    ],
    ['echo']
  );
  expect(
    await screen.findByText('Echo runs by itself when its inputs change')
  ).toBeTruthy();
});

test('a sole auto-trigger column is estimated and can start', async () => {
  renderOpen([
    { id: 'echo', name: 'Echo', autoTrigger: true, columnOrder: 1 },
  ]);
  const run = await enabledRunButton();
  const estimated = m.estimate.mock.calls.map(
    (call) => (call[0] as { columnIds?: string[] }).columnIds?.[0]
  );
  expect(estimated).toContain('echo');
  fireEvent.click(run);
  await vi.waitFor(() => expect(m.runTable).toHaveBeenCalled());
  expect(
    (m.runTable.mock.calls[0]?.[0] as { body: { columnIds: string[] } }).body
      .columnIds
  ).toEqual(['echo']);
});

test('a column whose estimate failed says it will not run', async () => {
  m.estimate.mockImplementation(async (arg: { columnIds?: string[] }) => {
    if (arg.columnIds?.[0] === 'phone') {
      throw { status: 400, data: { message: 'refused' } };
    }
    return estimateOk;
  });
  renderOpen([
    { id: 'email', name: 'Email' },
    { id: 'phone', name: 'Phone' },
  ]);
  expect(
    await screen.findByText('Phone could not be checked and will not run.')
  ).toBeTruthy();
});

test('every column estimate failing still disables Start', async () => {
  m.estimate.mockImplementation(async () => {
    throw { status: 500, data: { message: 'down' } };
  });
  renderOpen([
    { id: 'email', name: 'Email' },
    { id: 'phone', name: 'Phone' },
  ]);
  const run = await screen.findByRole('button', { name: /^Run / });
  await vi.waitFor(() =>
    expect((run as HTMLButtonElement).disabled).toBe(true)
  );
  expect(screen.getByText(ESTIMATE_RETRY)).toBeTruthy();
});

test('a missing estimate route does not block Start', async () => {
  m.estimate.mockImplementation(async () => {
    throw { status: 404 };
  });
  renderOpen([{ id: 'email', name: 'Email' }]);
  await enabledRunButton();
  expect(screen.queryByText(ESTIMATE_RETRY)).toBeNull();
});

test('Run all starts one run for every column and Retry starts it again', async () => {
  m.runTable.mockImplementation(
    async ({ body }: { body: { columnIds: string[] } }) => {
      if (m.runTable.mock.calls.length === 1) {
        throw { status: 500, data: { message: 'boom' } };
      }
      // The backend answers 201 with one entry per job batch.
      return { data: [{ jobId: 'job-1', rowCount: 3 }] };
    }
  );
  const onRan = vi.fn();
  const onOpenChange = vi.fn();
  render(
    <RunPopover
      tableId="t1"
      columns={[
        { id: 'a', name: 'Email' },
        { id: 'b', name: 'Phone' },
      ]}
      selectedRowIds={[]}
      rowCount={3}
      open
      onOpenChange={onOpenChange}
      onRan={onRan}
    >
      <span />
    </RunPopover>
  );
  const run = await screen.findByRole('button', { name: /^Run / });
  await vi.waitFor(() =>
    expect((run as HTMLButtonElement).disabled).toBe(false)
  );
  fireEvent.click(run);
  expect((run as HTMLButtonElement).disabled).toBe(true);

  await vi.waitFor(() => expect(m.toast.error).toHaveBeenCalled());
  expect(m.runTable).toHaveBeenCalledTimes(1);
  expect(
    (m.runTable.mock.calls[0]?.[0] as { body: { columnIds: string[] } }).body
      .columnIds
  ).toEqual(['a', 'b']);
  expect(onRan).not.toHaveBeenCalled();

  const retry = m.toast.error.mock.calls[0]?.[1]?.action?.onClick as () => void;
  retry();
  await vi.waitFor(() => expect(onRan).toHaveBeenCalledWith(['a', 'b'], ['job-1'], 6));
  expect(onOpenChange).toHaveBeenCalledWith(false);
  expect(m.runTable).toHaveBeenCalledTimes(2);
});

test('a run refused for RichAPI opens Connect RichAPI in-place', async () => {
  m.runTable.mockRejectedValue({
    status: 409,
    data: { code: 'RICHAPI_NOT_CONNECTED' },
  });
  renderOpen([{ id: 'email', name: 'Email' }]);
  const run = await enabledRunButton();
  fireEvent.click(run);

  await vi.waitFor(() => expect(m.toast.error).toHaveBeenCalled());
  expect(m.openConnectRichApi).toHaveBeenCalledOnce();
});

test('hosted: a run refused for a missing RichAPI key never asks for one', async () => {
  m.runTable.mockRejectedValue({
    status: 409,
    data: { code: 'RICHAPI_NOT_CONNECTED' },
  });
  renderOpen([{ id: 'email', name: 'Email' }], undefined, hostedFixture);
  const run = await enabledRunButton();
  fireEvent.click(run);

  await vi.waitFor(() => expect(m.toast.error).toHaveBeenCalledWith('The run did not start.', expect.anything()));
  expect(m.openConnectRichApi).not.toHaveBeenCalled();
});

test('RunPopover forwards autoTrigger in allColumnsForPreview and excludes static/regular child columns', async () => {
  m.estimate.mockResolvedValue(estimateOk);
  const cols = [
    {
      id: 'col-b',
      columnType: 'processor',
      name: 'Auto Desc',
      columnOrder: 1,
      processorConfig: { run_settings: { auto_trigger: true, depends_on: ['col-a'] } },
    },
    {
      id: 'col-a',
      columnType: 'processor',
      name: 'Col A',
      columnOrder: 2,
      processorConfig: { run_settings: { auto_trigger: true } },
    },
    {
      id: 'col-stat',
      columnType: 'static',
      name: 'Static Ignored',
      columnOrder: 3,
      processorConfig: { run_settings: { auto_trigger: true, depends_on: ['col-a'] } },
    },
    {
      id: 'col-child',
      columnType: 'processor',
      name: 'Child Ignored',
      columnOrder: 4,
      parentColumnId: 'col-a',
      waterfallGroupId: null,
      processorConfig: { run_settings: { auto_trigger: true, depends_on: ['col-a'] } },
    },
  ];
  render(
    <RunPopover
      tableId="t1"
      columns={[{ id: 'col-a', name: 'Col A', autoTrigger: true, columnOrder: 2 }]}
      laterColumns={cols}
      selectedRowIds={[]}
      rowCount={3}
      open
      onOpenChange={vi.fn()}
    >
      <span />
    </RunPopover>
  );
  const preview = await screen.findByTestId('downstream-descendants-preview');
  expect(preview.textContent).toContain('Auto Desc');
  expect(preview.textContent).not.toContain('Static Ignored');
  expect(preview.textContent).not.toContain('Child Ignored');
});

test('one column failing the failed-cell estimate keeps the other count', async () => {
  m.estimate.mockImplementation(
    async (arg: { columnIds?: string[]; statusIn?: string[] }) => {
      if (arg.statusIn?.includes('failed')) {
        if (arg.columnIds?.[0] === 'col-a') {
          throw { status: 500, data: { message: 'boom' } };
        }
        return { ...estimateOk, willRun: 12 };
      }
      return estimateOk;
    }
  );
  renderOpen([
    { id: 'col-a', name: 'Col A', columnOrder: 1 },
    { id: 'col-b', name: 'Col B', columnOrder: 2 },
  ]);
  expect(
    await screen.findByText('Also retry 12 failed cells')
  ).toBeTruthy();
});

test('reopening while open with a new initial scope resets the draft', async () => {
  const columns = [{ id: 'col-a', name: 'Col A', columnOrder: 1 }];
  const view = (initialScope: 'empty' | 'all') => (
    <RunPopover
      tableId="t1"
      columns={columns}
      selectedRowIds={[]}
      rowCount={3}
      initialScope={initialScope}
      open
      onOpenChange={vi.fn()}
      onRan={vi.fn()}
    >
      <span />
    </RunPopover>
  );
  const { rerender } = render(view('empty'));
  await enabledRunButton();
  m.estimate.mockClear();
  rerender(view('all'));
  await vi.waitFor(() => expect(m.estimate).toHaveBeenCalled());
  for (const call of m.estimate.mock.calls) {
    expect((call[0] as { onlyEmpty?: boolean }).onlyEmpty).toBe(false);
  }
});

test('a waterfall parent opens with a supported run scope and keeps the view filter', async () => {
  const selection = { mode: 'all' as const, search: 'acme', excludedRowIds: [] };
  render(
    <RunPopover
      tableId="t1"
      columns={[{ id: 'email', name: 'Email' }]}
      laterColumns={[{ id: 'email', waterfallGroupId: 'group', columnType: 'derived' }]}
      initialColumnIds={['email']}
      selectedRowIds={[]}
      rowCount={3}
      selection={selection}
      open
      onOpenChange={vi.fn()}
    >
      <span />
    </RunPopover>
  );
  fireEvent.click(await enabledRunButton());
  await vi.waitFor(() => expect(m.runTable).toHaveBeenCalled());
  expect(screen.queryByText('Empty cells')).toBeNull();
  expect(m.estimate).toHaveBeenCalledWith(expect.objectContaining({ selection, onlyEmpty: false, statusIn: undefined }));
  expect(m.runTable.mock.calls[0][0].body).toMatchObject({ columnIds: ['email'], selection, onlyEmpty: false });
});

test('rechecks the filtered scope when a row is deleted with the run popover open', async () => {
  const selection = { mode: 'all' as const, search: 'acme', excludedRowIds: ['excluded'] };
  const columns = [{ id: 'email', name: 'Email' }];
  const panel = (count: number) => (
    <RunPopover tableId="t1" columns={columns} selection={selection} selectedRowIds={[]}
      rowCount={count} open onOpenChange={vi.fn()}>
      <span />
    </RunPopover>
  );
  const { rerender } = render(panel(3));
  await enabledRunButton();
  m.estimate.mockClear();
  rerender(panel(2));
  expect(screen.getByText('2 matching rows')).toBeTruthy();
  await vi.waitFor(() => expect(m.estimate).toHaveBeenCalledWith(expect.objectContaining({ selection })));
  fireEvent.click(await enabledRunButton());
  await vi.waitFor(() => expect(m.runTable).toHaveBeenCalled());
  expect(m.runTable.mock.calls[0][0].body).toMatchObject({ selection });
});

test('[QA10] confirmation submits 49 eligible rows once even if invoked twice', async () => {
  m.estimate.mockResolvedValue({ ...estimateOk, willRun: 49, skipped: 1 });
  m.runTable.mockResolvedValue({ data: [{ jobId: 'job-49', rowCount: 49 }] });
  const confirmRun = vi.fn<(execute: () => void) => void>();
  const onRan = vi.fn();
  render(
    <RunPopover
      tableId="t1"
      columns={[{ id: 'email', name: 'Email' }]}
      selectedRowIds={[]}
      rowCount={50}
      open
      onOpenChange={vi.fn()}
      confirmRun={confirmRun}
      onRan={onRan}
    >
      <span />
    </RunPopover>
  );
  fireEvent.click(await enabledRunButton());
  expect(m.runTable).not.toHaveBeenCalled();
  const confirm = confirmRun.mock.calls[0][0];
  confirm();
  confirm();
  await vi.waitFor(() => expect(onRan).toHaveBeenCalledWith(['email'], ['job-49'], 49));
  expect(m.runTable).toHaveBeenCalledTimes(1);
});

test('[QA10] a zero-match estimate cannot submit a run', async () => {
  m.estimate.mockResolvedValue({ ...estimateOk, willRun: 0, skipped: 50, credits: 0 });
  renderOpen([{ id: 'email', name: 'Email' }]);
  await screen.findByText('No cells match this run.');
  const run = screen.getByRole('button', { name: /^Run$/ });
  expect((run as HTMLButtonElement).disabled).toBe(true);
  fireEvent.click(run);
  expect(m.runTable).not.toHaveBeenCalled();
});
