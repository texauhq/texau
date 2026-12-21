import { hasHostedSource } from '@/lib/buildOutput';
import {
  chargeLines,
  spendCheck,
  type Charges,
} from '@/billing/money';
import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { LEGACY_PRICING } from '@/lib/money';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { RICHAPI_MESSAGE } from '@/lib/richapi';
import type { CellData, TableColumn, TableRowData } from '@/services/types';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { RowDetail, RowSheetSource } from './RowDetail';

const estimate = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());
const toastInfo = vi.hoisted(() => vi.fn());
const openConnectRichApi = vi.hoisted(() => vi.fn());
const wallet = vi.hoisted(() => ({
  left: 10,
  exit: 'buy_credits' as 'buy_credits' | 'ask_owner',
}));
const runTable = vi.hoisted(() => vi.fn());
const tableApi = vi.hoisted(() => ({
  getWorkspaceTable: vi.fn(),
  getTableRows: vi.fn(),
  updateCellValue: vi.fn(),
}));

vi.mock('@/hooks/useMoney', () => ({
  useMoney: () => ({
    pricing: LEGACY_PRICING,
    left: 10,
    costLines: (charges: Charges) => chargeLines(charges, 10, true),
    spendCheck: (needed: number) =>
      spendCheck(needed, wallet.left, V3_HOSTED, true, wallet.exit),
    creditsExit: wallet.exit,
  }),
}));

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));

vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi }),
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: { error: toastError, info: toastInfo },
}));

vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ role: 'member', can: () => true, deny: () => undefined }),
}));

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({
    user: { id: 'user-1' },
  }),
}));

vi.mock('@/hooks/useActiveWorkspace', () => ({
  useActiveWorkspace: () => ({ id: 'ws-1', orgId: 'org-1' }),
}));

vi.mock('@/store/api/runApi', () => ({
  useRunEstimateMutation: () => [estimate],
  useRunTableMutation: () => [runTable],
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => tableApi,
}));

const RERUN_COST = chargeLines(
  { credits: 2, lookups: [], aiUsd: 0 },
  10,
  true
).join(' ');
const V3_HOSTED = { ...LEGACY_PRICING, model: 'v3' as const };

function column(id: string, name: string, columnType: string): TableColumn {
  return {
    id,
    type: columnType,
    name,
    displayName: name,
    description: null,
    columnType,
    createdAt: '',
    updatedAt: '',
  };
}

function cell(partial: Partial<CellData> & Pick<CellData, 'status'>): CellData {
  return {
    value: null,
    userErrorMessage: null,
    validationError: null,
    waterfallSuccessfulProviderId: null,
    ...partial,
  };
}

const columns = [
  column('col_company', 'Company', 'static'),
  {
    ...column('col_email', 'Work email', 'processor'),
    action: { package: { displayName: 'Hunter' } },
  },
];

function row(id: string, company: string, email: CellData): TableRowData {
  return {
    id,
    col_company: cell({ status: 'completed', value: company }),
    col_email: email,
  };
}

const rows = [
  row('r1', 'One', cell({ status: 'completed', value: 'a@one.test' })),
  row('r2', 'Ada Co', cell({ status: 'failed', errorCode: 'interrupted' })),
  row('r3', 'Three', cell({ status: 'completed', value: 'c@three.test' })),
];

beforeEach(() => {
  estimate.mockReset();
  toastError.mockReset();
  toastInfo.mockReset();
  wallet.left = 10;
  runTable.mockReset();
  tableApi.getWorkspaceTable.mockReset();
  tableApi.getTableRows.mockReset();
  tableApi.updateCellValue.mockReset();
  estimate.mockReturnValue({
    unwrap: () =>
      Promise.resolve({
        willRun: 1,
        skipped: 0,
        credits: 2,
        lookups: [],
        aiUsd: 0,
      }),
  });
  runTable.mockReturnValue({ unwrap: () => Promise.resolve({}) });
  tableApi.getWorkspaceTable.mockResolvedValue({ data: { columns } });
  tableApi.getTableRows.mockResolvedValue({
    data: rows,
    pagination: {
      total: rows.length,
      page: 1,
      limit: rows.length,
      totalPages: 1,
    },
  });
  tableApi.updateCellValue.mockResolvedValue({});
});

afterEach(() => {
  cleanup();
});

test('row 2 of 3 moves to the third row on J', async () => {
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  expect(await screen.findByText('Row 2 of 3')).toBeTruthy();
  expect(screen.getByDisplayValue('Ada Co')).toBeTruthy();
  fireEvent.keyDown(window, { key: 'j' });
  expect(screen.getByText('Row 3 of 3')).toBeTruthy();
  expect(screen.getByDisplayValue('Three')).toBeTruthy();
});

test('row shortcuts and Escape pause while the workflow map covers the sheet', async () => {
  const onClose = vi.fn();
  const props = { tableId: 'tb_1', rowId: 'r2', rowIds: ['r1', 'r2', 'r3'], onClose };
  const workbook = (workflowOpen: boolean) => (
    <>
      {workflowOpen && <button type="button">Workflow control</button>}
      <RowDetail {...props} keyboardShortcutsSuspended={workflowOpen} />
    </>
  );
  const { rerender } = render(workbook(false));
  const company = await screen.findByDisplayValue('Ada Co');
  estimate.mockClear();

  rerender(workbook(true));
  const workflowControl = screen.getByRole('button', { name: 'Workflow control' });
  workflowControl.focus();
  for (const key of ['j', 'k', 'ArrowDown', 'ArrowUp', 'Escape']) {
    fireEvent.keyDown(workflowControl, { key });
    expect(screen.getByText('Row 2 of 3')).toBeTruthy();
  }
  expect(estimate).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();

  rerender(workbook(false));
  expect(screen.getByDisplayValue('Ada Co')).toBe(company);
  fireEvent.keyDown(window, { key: 'ArrowDown' });
  expect(screen.getByText('Row 3 of 3')).toBeTruthy();
  expect(estimate).toHaveBeenLastCalledWith({ tableId: 'tb_1', rowIds: ['r3'] });
  fireEvent.keyDown(window, { key: 'Escape' });
  expect(onClose).toHaveBeenCalledOnce();
  await screen.findByText(RERUN_COST);
});

test('a failed cell shows its cell view message', async () => {
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  expect(await screen.findByText('Run interrupted. Not charged.')).toBeTruthy();
});

test('rerun this row shows the cost line and runs that one row', async () => {
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  expect(await screen.findByText(RERUN_COST)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  expect(runTable).toHaveBeenCalledWith(
    expect.objectContaining({
      tableId: 'tb_1',
      body: expect.objectContaining({ rowIds: ['r2'] }),
    })
  );
});

test('a missing row says this row is gone', async () => {
  tableApi.getTableRows.mockResolvedValue({
    data: rows,
    pagination: {
      total: rows.length,
      page: 1,
      limit: rows.length,
      totalPages: 1,
    },
  });
  render(<RowDetail tableId="tb_1" rowId="missing" rowIds={['missing']} />);
  expect(
    await screen.findByRole('heading', { name: 'This row is gone' })
  ).toBeTruthy();
  expect(
    screen.getByText('Someone deleted it, or an import was undone.')
  ).toBeTruthy();
});

test('previous is disabled on the first row and next on the last', async () => {
  render(<RowDetail tableId="tb_1" rowId="r1" rowIds={['r1', 'r2', 'r3']} />);
  await screen.findByText('Row 1 of 3');
  const previous = screen.getByRole('button', {
    name: 'Previous row, K or Up arrow',
  });
  const next = screen.getByRole('button', {
    name: 'Next row, J or Down arrow',
  });
  expect((previous as HTMLButtonElement).disabled).toBe(true);
  expect((next as HTMLButtonElement).disabled).toBe(false);
  fireEvent.keyDown(window, { key: 'j' });
  fireEvent.keyDown(window, { key: 'j' });
  expect((next as HTMLButtonElement).disabled).toBe(true);
});

test.runIf(hasHostedSource)('rerun stops at the spend check and offers the top-up action', async () => {
  wallet.left = 0;
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  const gate = spendCheck(2, 0, V3_HOSTED, true, 'buy_credits');
  expect(gate.ok).toBe(false);
  if (!gate.ok) {
    expect(toastError).toHaveBeenCalledWith(
      gate.message,
      expect.objectContaining({
        action: expect.objectContaining({ label: 'Buy credits' }),
      })
    );
  }
  expect(runTable).not.toHaveBeenCalled();
});

test.runIf(hasHostedSource)('a member who is out of credits is sent to the owner, without a button', async () => {
  wallet.left = 0;
  wallet.exit = 'ask_owner';
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  wallet.exit = 'buy_credits';
  const [message, options] = toastError.mock.lastCall as [string, object];
  expect(message).toContain('Ask your workspace owner for more credits.');
  expect(options).not.toHaveProperty('action');
});

test('a rerun that fails to start says so', async () => {
  runTable.mockReturnValue({ unwrap: () => Promise.reject({ status: 500 }) });
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  await vi.waitFor(() =>
    expect(toastError).toHaveBeenCalledWith(
      'This row did not rerun. Not charged.',
      expect.anything()
    )
  );
});

test('a found cell says which provider found it', async () => {
  render(<RowDetail tableId="tb_1" rowId="r1" rowIds={['r1', 'r2', 'r3']} />);
  expect(
    await screen.findByText('Found by Hunter. 1 TexAu credit.')
  ).toBeTruthy();
});

test('enter on a plain field saves and J in the field stays on this row', async () => {
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  const input = await screen.findByRole('textbox', { name: 'Company' });
  fireEvent.change(input, { target: { value: 'Northwind' } });
  fireEvent.keyDown(input, { key: 'j' });
  expect(screen.getByText('Row 2 of 3')).toBeTruthy();
  fireEvent.keyDown(input, { key: 'Enter' });
  expect(tableApi.updateCellValue).toHaveBeenCalledWith(
    'tb_1',
    'r2',
    'col_company',
    'Northwind'
  );
});

// A start failure gets the same reasons the run popover gives, not a generic retry.
test.runIf(hasHostedSource)('a rerun refused for balance offers the top-up action', async () => {
  runTable.mockReturnValue({ unwrap: () => Promise.reject({ status: 402 }) });
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  const gate = spendCheck(1, 0, LEGACY_PRICING, true, 'buy_credits');
  if (gate.ok) throw new Error('expected a blocked gate');
  await vi.waitFor(() =>
    expect(toastError).toHaveBeenCalledWith(
      gate.message,
      expect.objectContaining({
        action: expect.objectContaining({ label: 'Buy credits' }),
      })
    )
  );
});

test('a rerun refused for RichAPI offers to connect it', async () => {
  openConnectRichApi.mockReset();
  runTable.mockReturnValue({
    unwrap: () =>
      Promise.reject({ status: 409, data: { code: 'RICHAPI_NOT_CONNECTED' } }),
  });
  render(
    <CapabilitiesProvider initial={ossFixture as never} source="backend">
      <RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />
    </CapabilitiesProvider>
  );
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  await vi.waitFor(() =>
    expect(toastError).toHaveBeenCalledWith(RICHAPI_MESSAGE)
  );
  expect(openConnectRichApi).toHaveBeenCalledOnce();
});

test('hosted: a refused rerun never asks for a RichAPI key', async () => {
  openConnectRichApi.mockReset();
  runTable.mockReturnValue({
    unwrap: () =>
      Promise.reject({ status: 409, data: { code: 'RICHAPI_NOT_CONNECTED' } }),
  });
  render(
    <CapabilitiesProvider initial={hostedFixture as never} source="backend">
      <RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />
    </CapabilitiesProvider>
  );
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  await vi.waitFor(() =>
    expect(toastError).toHaveBeenCalledWith(
      'This row did not rerun. Not charged.',
      expect.anything()
    )
  );
  expect(openConnectRichApi).not.toHaveBeenCalled();
});

test('a rerun of a row that is already running says so', async () => {
  runTable.mockReturnValue({ unwrap: () => Promise.reject({ status: 409 }) });
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  await screen.findByText(RERUN_COST);
  fireEvent.click(screen.getByRole('button', { name: 'Rerun this row' }));
  await vi.waitFor(() =>
    expect(toastInfo).toHaveBeenCalledWith('This row is already running.')
  );
  expect(toastError).not.toHaveBeenCalled();
});

test('rerun this row sits outside the scrolling area', async () => {
  render(<RowDetail tableId="tb_1" rowId="r2" rowIds={['r1', 'r2', 'r3']} />);
  const button = await screen.findByRole('button', { name: 'Rerun this row' });
  expect(button.closest('.overflow-y-auto')).toBeNull();
});

test('boolean column shows Yes/No, a text column holding "true" stays text', async () => {
  const bool = { ...column('col_flag', 'Verified', 'static'), dataType: 'boolean' } as TableColumn;
  const txt = column('col_note', 'Note', 'static');
  tableApi.getWorkspaceTable.mockResolvedValue({ data: { columns: [bool, txt] } });
  const r = {
    id: 'r1',
    col_flag: cell({ status: 'completed', value: 'true' }),
    col_note: cell({ status: 'completed', value: 'true' }),
  } as TableRowData;
  tableApi.getTableRows.mockResolvedValue({
    data: [r],
    pagination: { total: 1, page: 1, limit: 1, totalPages: 1 },
  });
  render(<RowDetail tableId="tb_1" rowId="r1" rowIds={['r1']} />);
  expect(await screen.findByText('Yes')).toBeTruthy();
  expect(screen.getByDisplayValue('true')).toBeTruthy();
});

test('plain cell saves on blur, skips unchanged blur, and avoids duplicate save on Enter + blur', async () => {
  tableApi.updateCellValue.mockResolvedValue({});
  render(<RowDetail tableId="tb_1" rowId="r1" rowIds={['r1']} />);
  const input = (await screen.findByLabelText('Company')) as HTMLInputElement;

  // Unchanged blur does not save.
  expect(input.hasAttribute('data-workflow-inline-edit')).toBe(false);
  fireEvent.blur(input);
  expect(tableApi.updateCellValue).not.toHaveBeenCalled();

  // Editing and blurring saves once.
  fireEvent.change(input, { target: { value: 'Beta Inc' } });
  fireEvent.blur(input);
  expect(tableApi.updateCellValue).toHaveBeenCalledTimes(1);
  expect(tableApi.updateCellValue).toHaveBeenLastCalledWith('tb_1', 'r1', 'col_company', 'Beta Inc');

  // Pressing Enter then blurring with the same value does not fire a duplicate save.
  tableApi.updateCellValue.mockClear();
  fireEvent.change(input, { target: { value: 'Gamma LLC' } });
  expect(input.hasAttribute('data-workflow-inline-edit')).toBe(true);
  fireEvent.keyDown(input, { key: 'Enter' });
  expect(input.hasAttribute('data-workflow-inline-edit')).toBe(false);
  fireEvent.blur(input);
  expect(tableApi.updateCellValue).toHaveBeenCalledTimes(1);
  expect(tableApi.updateCellValue).toHaveBeenLastCalledWith('tb_1', 'r1', 'col_company', 'Gamma LLC');
});

test('hosted: a cell that failed on an own key no longer asks for that key', async () => {
  const old = row('r1', 'One', cell({
    status: 'failed',
    errorCode: 'RICHAPI_NOT_CONNECTED',
    userErrorMessage: 'Connect your RichAPI key in Integrations to run enrichments.',
  }));
  tableApi.getWorkspaceTable.mockResolvedValue({ data: { columns } });
  tableApi.getTableRows.mockResolvedValue({ data: [old] });
  const show = (fixture: object) =>
    render(
      <CapabilitiesProvider initial={fixture as never} source="backend">
        <RowSheetSource.Provider value={{ columns, rows: [old] } as never}>
          <RowDetail tableId="tb_1" rowId="r1" rowIds={['r1']} />
        </RowSheetSource.Provider>
      </CapabilitiesProvider>
    );
  show(hostedFixture);
  expect(await screen.findByText(/Run it again on TexAu credits\./)).toBeTruthy();
  expect(screen.queryByText(/RichAPI/)).toBeNull();
  cleanup();
  show(ossFixture);
  expect(await screen.findByText(/Connect your RichAPI key/)).toBeTruthy();
});
