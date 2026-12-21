import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { StrictMode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { LEAD_SEARCH_ACTION_ID } from '@/constants/actions';
import { OnboardingV3 } from './OnboardingV3';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const workbooks = vi.hoisted(() => ({
  isAuthReady: true,
  createWorkbook: vi.fn(),
  getWorkbook: vi.fn(),
}));
const tables = vi.hoisted(() => ({ createColumn: vi.fn(), getWorkspaceTable: vi.fn(), createTable: vi.fn() }));
const push = vi.hoisted(() => vi.fn());
const caps = vi.hoisted(() => ({ richApiRequired: true }));
const search = vi.hoisted(() => ({ value: '' }));

vi.mock('@/providers/CapabilitiesProvider', () => ({ useCapabilities: () => caps }));

vi.mock('@/services/tablesApi', () => ({ useTablesApi: () => tables }));

vi.mock('@/services/workbooksApi', () => ({
  useWorkbooksApi: () => workbooks,
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => tables,
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: { id: 'ws_1', name: 'North' } }),
}));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push }),
  useSearchParams: () => new URLSearchParams(search.value),
}));

beforeEach(() => {
  workbooks.createWorkbook.mockReset();
  workbooks.getWorkbook.mockReset();
  tables.createColumn.mockReset();
  tables.getWorkspaceTable.mockReset();
  tables.getWorkspaceTable.mockResolvedValue({ data: { columns: [] } });
  tables.createTable.mockReset();
  caps.richApiRequired = true;
  push.mockReset();
  search.value = '';
  workbooks.createWorkbook.mockResolvedValue({
    id: 'wb_42',
    name: 'Untitled workbook',
    tables: [{ id: 'tbl_1' }],
  });
  tables.createColumn.mockResolvedValue({ data: {} });
});

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
});

const CARD_TITLE = /^(Import a CSV|Build a list|Blank workbook)/;
const cards = () =>
  screen
    .getAllByRole('button')
    .map((button) => CARD_TITLE.exec(button.textContent ?? '')?.[1]);

test('the search goal puts Build a list first and opens Find leads', async () => {
  search.value = 'goal=search';
  render(<OnboardingV3 />);
  expect(cards()).toEqual(['Build a list', 'Import a CSV', 'Blank workbook']);
  expect(
    screen.getByText('Find companies or people, then enrich them.')
  ).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /Build a list/ }));
  expect(
    screen.getByRole('button', { name: /Creating workbook/ }).textContent
  ).toContain('Find companies or people');
  // The table page ignores openDataSource without an action id.
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith(
      `/workbooks/wb_42/tbl_1?openDataSource=1&dataSourceActionId=${LEAD_SEARCH_ACTION_ID}`
    )
  );
  expect(tables.createColumn).toHaveBeenCalledTimes(3);
});

test.each(['', 'goal=list', 'goal=ai', 'goal=crm', 'goal=nope'])(
  '"%s" keeps Import a CSV first',
  (query) => {
    search.value = query;
    render(<OnboardingV3 />);
    expect(cards()).toEqual(['Import a CSV', 'Build a list', 'Blank workbook']);
  }
);

test('Retry setup still opens what the first click asked for', async () => {
  tables.createColumn.mockRejectedValueOnce(new Error('down'));
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Build a list/ }));
  fireEvent.click(await screen.findByRole('button', { name: 'Retry setup' }));
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith(
      expect.stringContaining('?openDataSource=1')
    )
  );
});

test('self-host keeps its two cards', () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  search.value = 'goal=search';
  render(<OnboardingV3 />);
  expect(cards()).toEqual(['Import a CSV', 'Blank workbook']);
});

test('a visit creates nothing and offers the ways in', () => {
  render(
    <StrictMode>
      <OnboardingV3 />
    </StrictMode>
  );

  expect(screen.getByRole('heading', { name: 'North is ready' })).toBeTruthy();
  expect(workbooks.createWorkbook).not.toHaveBeenCalled();
  expect(screen.getByRole('list', { name: 'Setup steps' })).toBeTruthy();
  expect(screen.queryByRole('link', { name: /template/i })).toBeNull();
  expect(screen.queryByRole('link', { name: /Find leads/ })).toBeNull();
  expect(screen.queryByRole('link', { name: /tour/ })).toBeNull();
});

test('an extra workspace skips About you and hides placeholder lead search', () => {
  search.value = 'existing=1';
  render(<OnboardingV3 />);
  expect(screen.queryByRole('link', { name: /Find leads/ })).toBeNull();
  expect(screen.getByText('Step 3 of 3 · Start')).toBeTruthy();
  expect(screen.queryByText('About you')).toBeNull();
});

test('Blank workbook creates one workbook with name, email and company, then opens it', async () => {
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Blank workbook/ }));
  expect(
    screen
      .getByRole('button', { name: /Creating workbook/ })
      .hasAttribute('disabled')
  ).toBe(true);

  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/workbooks/wb_42'));
  expect(workbooks.createWorkbook).toHaveBeenCalledTimes(1);
  expect(workbooks.createWorkbook).toHaveBeenCalledWith(
    { name: 'Untitled workbook', tableName: 'Table 1' },
    { createDefaults: false }
  );
  expect(
    tables.createColumn.mock.calls.map((call) => call[1].displayName)
  ).toEqual(['Name', 'Email', 'Company']);
});

test('a failed create shows an error and the card works again', async () => {
  workbooks.createWorkbook.mockRejectedValueOnce(new Error('down'));
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Blank workbook/ }));
  expect(await screen.findByText('The workbook was not created')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /Blank workbook/ }));
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/workbooks/wb_42'));
});

test('a failed second column leaves the workbook openable and retries only missing columns', async () => {
  tables.createColumn
    .mockResolvedValueOnce({ data: {} })
    .mockRejectedValueOnce(new Error('down'));
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Blank workbook/ }));

  expect(await screen.findByText('The workbook was created')).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Open workbook' }).getAttribute('href')).toBe('/workbooks/wb_42');
  expect(push).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: 'Retry setup' }));
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/workbooks/wb_42'));
  expect(workbooks.createWorkbook).toHaveBeenCalledTimes(1);
  expect(tables.createColumn.mock.calls.map((call) => call[1].displayName)).toEqual([
    'Name', 'Email', 'Company', 'Email',
  ]);
});

test('retry looks up a missing initial table on the existing workbook', async () => {
  workbooks.createWorkbook.mockResolvedValueOnce({ id: 'wb_42', tables: [] });
  workbooks.getWorkbook.mockResolvedValueOnce({ id: 'wb_42', tables: [{ id: 'tbl_1' }] });
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Import a CSV/ }));
  expect(await screen.findByText('The workbook was created')).toBeTruthy();
  expect(screen.getByText(/initial table/)).toBeTruthy();
  expect(tables.createColumn).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: 'Retry setup' }));
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/workbooks/wb_42/tbl_1?guidedOpen=csv'));
  expect(workbooks.getWorkbook).toHaveBeenCalledWith('wb_42', { includeTables: true });
  expect(workbooks.createWorkbook).toHaveBeenCalledTimes(1);
});

test('retry creates Table 1 if the workbook has none', async () => {
  workbooks.createWorkbook.mockResolvedValueOnce({ id: 'wb_42', tables: [] });
  workbooks.getWorkbook.mockResolvedValueOnce({ id: 'wb_42', workspaceId: 'ws_1', tables: [] });
  tables.createTable.mockResolvedValueOnce({ data: { id: 'tbl_1' } });
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Blank workbook/ }));
  fireEvent.click(await screen.findByRole('button', { name: 'Retry setup' }));
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/workbooks/wb_42'));
  expect(tables.createTable).toHaveBeenCalledWith(
    { workspaceId: 'ws_1', workbookId: 'wb_42', name: 'Table 1' },
    { createDefaults: false }
  );
  expect(workbooks.createWorkbook).toHaveBeenCalledTimes(1);
});

test.each(['skipped', 'saved'])('start labels the key step %s', (key) => {
  search.value = `existing=1&keys=${key}`;
  render(<OnboardingV3 />);
  const list = screen.getByRole('list', { name: 'Setup steps' });
  expect(list.querySelectorAll('[aria-current="step"]')).toHaveLength(1);
  expect(list.textContent).toContain(key === 'skipped' ? 'Keys · Skipped' : 'Keys · Saved');
});

test('hosted shows the three-step path with no key step', () => {
  caps.richApiRequired = false;
  render(<OnboardingV3 />);
  expect(screen.getByText('Step 3 of 3 · Start')).toBeTruthy();
  expect(within(screen.getByRole('list', { name: 'Setup steps' })).getAllByRole('listitem')).toHaveLength(3);
  expect(screen.queryByText(/Keys/)).toBeNull();
});

test('Import a CSV makes a blank workbook, then opens its import', async () => {
  render(<OnboardingV3 />);
  fireEvent.click(screen.getByRole('button', { name: /Import a CSV/ }));
  await vi.waitFor(() =>
    expect(push).toHaveBeenCalledWith('/workbooks/wb_42/tbl_1?guidedOpen=csv')
  );
  expect(workbooks.createWorkbook).toHaveBeenCalledTimes(1);
});

test('an extra hosted workspace shows Workspace and Start only', () => {
  caps.richApiRequired = false;
  search.value = 'existing=1';
  render(<OnboardingV3 />);
  expect(screen.getByText('Step 2 of 2 · Start')).toBeTruthy();
  expect(within(screen.getByRole('list', { name: 'Setup steps' })).getAllByRole('listitem')).toHaveLength(2);
  expect(screen.queryByText(/Keys/)).toBeNull();
  expect(screen.queryByText('About you')).toBeNull();
});
