import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { WorkbookTableIdsContext } from '@/hooks/useWorkbookTableCreation';
import type { TableRowData } from '@/services/types';
import { AGCellRenderer, createValueSetter } from './AGCellRenderer';

vi.mock('next/navigation', () => ({ useParams: () => ({ workbookId: 'book', tableId: 'parent' }) }));

const role = vi.hoisted(() => ({ member: true }));
const v3Flag = vi.hoisted(() => ({ on: true }));
const openConnectRichApi = vi.hoisted(() => vi.fn());

vi.mock('@/providers/V3Provider', () => ({ useV3: () => v3Flag.on }));
vi.mock('@/hooks/useRole', () => ({
  useRole: () => ({ can: () => role.member, deny: vi.fn(), role: 'member' }),
}));
vi.mock('@/store/api/runApi', () => ({ useActiveJobsQuery: () => ({}) }));
vi.mock('@/components/v3/ConnectRichApiContext', () => ({
  useConnectRichApi: () => ({ openConnectRichApi }),
}));

vi.mock('@repo/design-system/components/ui/popover', async () => {
  const { Children, useState } = await import('react');
  const Pass = ({ children }: { children: React.ReactNode }) => <>{children}</>;
  return {
    Popover: ({ children }: { children: React.ReactNode }) => {
      const [open, setOpen] = useState(false);
      const [trigger, content] = Children.toArray(children);
      return <><span onClickCapture={() => setOpen((value) => !value)}>{trigger}</span>{open && content}</>;
    },
    PopoverTrigger: Pass,
    PopoverContent: Pass,
  };
});

afterEach(() => {
  cleanup();
  role.member = true;
  v3Flag.on = true;
  openConnectRichApi.mockReset();
  vi.unstubAllGlobals();
  document.getElementById('tx-cell-value-fade')?.remove();
});

function renderCell(cell: unknown, onRunCell = vi.fn(), fixture: object = ossFixture, service?: 'ai' | 'data') {
  render(
    <CapabilitiesProvider initial={fixture as never} source="backend">
    <AGCellRenderer
      data={{ id: 'row-1', 'col-email': cell } as unknown as TableRowData}
      colDef={{ headerName: 'Work email' }}
      columnId="col-email"
      columnType="processor"
      providerLabel="Hunter"
      service={service}
      onRunCell={onRunCell}
    />
    </CapabilitiesProvider>
  );
  return onRunCell;
}

test('the in-cell run button uses the primary colour', () => {
  v3Flag.on = false;
  renderCell(undefined);
  const icon = screen.getByRole('button', { name: 'Run cell execution' }).querySelector('svg');
  expect(icon?.classList.contains('fill-primary')).toBe(true);
  expect(icon?.classList.contains('text-primary')).toBe(true);
  expect(icon?.classList.contains('fill-warning')).toBe(false);
  expect(icon?.classList.contains('text-warning')).toBe(false);
});

test('an unrun cell shows a visible Run button', () => {
  const onRunCell = renderCell(undefined);
  fireEvent.click(
    screen.getByRole('button', { name: 'Run Work email on this row' })
  );
  expect(onRunCell).toHaveBeenCalledWith('row-1', 'col-email');
});

test('a role without member rights sees no Run', () => {
  role.member = false;
  renderCell(undefined);
  expect(
    screen.queryByRole('button', { name: 'Run Work email on this row' })
  ).toBeNull();
});

test('a failed cell shows the message, the fix link and a separate Retry', () => {
  renderCell({ value: null, status: 'failed', errorCode: 'key_revoked' });
  fireEvent.click(screen.getByRole('button', { name: 'Explain why Work email failed' }));
  expect(screen.getAllByText(/Hunter rejected your Hunter key/)).toHaveLength(2);
  expect(
    screen.getByRole('link', { name: 'Fix key' }).getAttribute('href')
  ).toBe('/settings/integrations');
  expect(
    screen.getByRole('button', { name: 'Retry Work email on this row' })
  ).toBeTruthy();
});

test('a failed cell shows the supplied error before opening its explanation', () => {
  renderCell({ value: null, status: 'failed', userErrorMessage: 'Injected failure text' });
  expect(screen.getByText('Injected failure text').classList.contains('truncate')).toBe(true);
  expect(screen.getByRole('button', { name: 'Explain why Work email failed' })).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Retry Work email on this row' })).toBeTruthy();
});

test('a failed cell with RICHAPI_NOT_CONNECTED opens Connect RichAPI in-place', () => {
  renderCell({ value: null, status: 'failed', errorCode: 'RICHAPI_NOT_CONNECTED' });
  const btn = screen.getByRole('button', { name: 'Connect RichAPI' });
  fireEvent.click(btn);
  expect(openConnectRichApi).toHaveBeenCalledOnce();
});

test('a running cell shows a progress bar and its text', () => {
  renderCell({ value: null, status: 'processing' });
  expect(screen.getByRole('progressbar', { name: 'Running' })).toBeTruthy();
  expect(screen.getByText('Running')).toBeTruthy();
});

test('renders a running chip with the running pair', () => {
  renderCell({ value: null, status: 'processing' });
  const chip = screen.getByText('Running');
  expect(chip.className).toContain('bg-running-soft');
  expect(chip.className).toContain('text-running');
  expect(chip.className).toContain('h-5');
  expect(chip.className).toContain('text-xs');
  expect(chip.className).toContain('font-medium');
  const dot = chip.querySelector('span');
  expect(dot?.className).toContain('size-1.5');
  expect(dot?.className).toContain('motion-safe:animate-pulse');
});

test('renders not found and failed chips with their words', () => {
  renderCell({ value: null, status: 'not_found' });
  const notFound = screen.getByText('Not found');
  expect(notFound.className).toContain('bg-warning-soft');
  expect(notFound.className).toContain('text-warning');
  expect(notFound.className).toContain('h-5');
  cleanup();
  renderCell({ value: null, status: 'failed' });
  const failed = screen.getByText('Failed');
  expect(failed.className).toContain('bg-destructive-soft');
  expect(failed.className).toContain('text-destructive');
  expect(failed.className).toContain('h-5');
});

test('the dot does not pulse under many-running', () => {
  renderCell({ value: null, status: 'processing' });
  const dot = screen.getByText('Running').querySelector('span');
  expect(dot?.className).toContain('motion-safe:animate-pulse');
  expect(dot?.className).toContain('[.many-running_&]:animate-none');
});

function renderUrlCell(value: string) {
  render(
    <AGCellRenderer
      data={{ id: 'row-1', 'col-url': { value, status: 'success' } } as unknown as TableRowData}
      colDef={{ headerName: 'Website' }}
      columnId="col-url"
      columnType="processor"
      dataSemanticType="url"
    />
  );
}

test('the open-link button opens an https URL', () => {
  const open = vi.spyOn(window, 'open').mockReturnValue(null);
  renderUrlCell('https://example.com/page');
  fireEvent.click(screen.getByRole('button', { name: 'Open link in new tab' }));
  expect(open).toHaveBeenCalledWith('https://example.com/page', '_blank', 'noopener,noreferrer');
  open.mockRestore();
});

test('the open-link button refuses a javascript: URL', () => {
  const open = vi.spyOn(window, 'open').mockReturnValue(null);
  renderUrlCell('javascript:alert(document.domain)');
  fireEvent.click(screen.getByRole('button', { name: 'Open link in new tab' }));
  expect(open).not.toHaveBeenCalled();
  open.mockRestore();
});

// QA-007: AG Grid applies an edit by calling the value setter on the row data, then re-renders the cell
// with the same row object. The renderer must show the new value, not a memo of the old one.
test('a cell cleared through the value setter re-renders empty', () => {
  const data = { id: 'row-1', 'col-name': { value: 'to be cleared', status: 'idle' } } as unknown as TableRowData;
  const props = { colDef: { headerName: 'Name' }, columnId: 'col-name', columnType: 'text' } as const;
  const { rerender } = render(<AGCellRenderer {...props} data={data} value="to be cleared" />);
  expect(screen.getByText('to be cleared')).toBeTruthy();

  createValueSetter('col-name')({ data, newValue: null });
  rerender(<AGCellRenderer {...props} data={data} value="" />);
  expect(screen.queryByText('to be cleared')).toBeNull();
});

test('processor results use a consistent label and link to their mapped table', () => {
  const onOpen = vi.fn();
  render(
    <AGCellRenderer
      data={{ id: 'row-1', c: { value: { result: { email: 'Patrick@Stripe.com' } }, status: 'completed' } } as unknown as TableRowData}
      colDef={{ headerName: 'Email' }}
      columnId="c"
      columnType="processor"
      onOpenJsonModal={onOpen}
      outputTableId="child"
    />
  );
  expect(screen.queryByText('View Response')).toBeNull();
  expect(screen.queryByText('patrick@stripe.com')).toBeNull();
  const link = screen.getByRole('link', { name: 'Go to table' });
  expect(link.getAttribute('href')).toBe('/workbooks/book/child');
  fireEvent.click(screen.getByText('See result'));
  expect(onOpen).toHaveBeenCalled();
});

test('an idle JSON cell (template preview sample) never shows [object Object]', () => {
  renderCell({ value: { lighthouseResult: { score: 0.42 } }, status: 'idle' });
  expect(screen.queryByText('[object Object]')).toBeNull();
  expect(screen.getByText('See result')).toBeTruthy();
  cleanup();
  renderCell({ value: [{ url: 'https://shop.example.com' }], status: 'idle' });
  expect(screen.getByText('https://shop.example.com')).toBeTruthy();
});

test('a boolean shows Yes, and an email column shows lowercase', () => {
  render(
    <AGCellRenderer
      data={{ id: 'r', b: true } as unknown as TableRowData}
      colDef={{ headerName: 'B' }}
      columnId="b"
      columnType="static"
    />
  );
  expect(screen.getByText('Yes')).toBeTruthy();
  expect(screen.queryByText('true')).toBeNull();
  cleanup();
  render(
    <AGCellRenderer
      data={{ id: 'r', e: 'Dharmesh@hubspot.com' } as unknown as TableRowData}
      colDef={{ headerName: 'E' }}
      columnId="e"
      columnType="static"
      dataSemanticType="email"
    />
  );
  expect(screen.getByText('dharmesh@hubspot.com')).toBeTruthy();
});

test('createValueSetter lowercases when asked', () => {
  const data = { id: 'r', c: 'x' } as unknown as TableRowData;
  createValueSetter('c', { email: true })({ data, newValue: 'A@B.com' });
  expect((data as Record<string, unknown>).c).toBe('a@b.com');
});

test('cell text uses weight 400', () => {
  render(
    <AGCellRenderer
      data={{ id: 'r', c: 'Stripe' } as unknown as TableRowData}
      colDef={{ headerName: 'Name' }}
      columnId="c"
      columnType="static"
    />
  );
  const text = screen.getByText('Stripe');
  expect(text.className).toContain('font-normal');
  expect(text.className).not.toContain('font-light');
});

function renderSemantic(semantic: 'company' | 'domain', value: string) {
  const { container } = render(
    <AGCellRenderer
      data={{ id: 'r', c: value } as unknown as TableRowData}
      colDef={{ headerName: semantic }}
      columnId="c"
      columnType="static"
      dataSemanticType={semantic}
    />
  );
  return container;
}

test('company and domain cells show an initial tile', () => {
  renderSemantic('company', 'stripe');
  const company = screen.getByText('S');
  expect(company.className).toContain('size-4');
  expect(company.className).toContain('bg-soft-grape/40');
  expect(company.textContent).toBe('S');
  cleanup();

  renderSemantic('domain', 'hubspot.com');
  const domain = screen.getByText('H');
  expect(domain.className).toContain('size-4');
  expect(domain.className).toContain('bg-soft-grape/40');
  expect(domain.textContent).toBe('H');
  cleanup();

  expect(renderSemantic('company', '').querySelector('.bg-soft-grape\\/40')).toBeNull();
  cleanup();
  expect(renderSemantic('domain', '').querySelector('.bg-soft-grape\\/40')).toBeNull();
});

function valueCell(value: string) {
  return (
    <AGCellRenderer
      data={{ id: 'row-1', c: value } as unknown as TableRowData}
      colDef={{ headerName: 'Name' }}
      columnId="c"
      columnType="static"
    />
  );
}

function appliedFade(text: string): string {
  const node = screen.getByText(text);
  const root = node.closest('.group\\/cell');
  if (!(root instanceof HTMLElement)) {
    throw new Error('cell root missing');
  }
  return [root, ...root.querySelectorAll<HTMLElement>('*')]
    .map((element) => element.getAttribute('style') ?? '')
    .join(' ');
}

function fadeFrames(animation: string): string {
  const name = animation.match(/([\w-]+)\s+200ms/)?.[1];
  if (!name) return '';
  const css = [...document.querySelectorAll('style')]
    .map((style) => style.textContent ?? '')
    .join('\n');
  const start = css.indexOf(`@keyframes ${name}`);
  if (start < 0) return '';
  return css.slice(start, css.indexOf('}', start) + 1);
}

test('a cell fades in when its value changes', () => {
  const view = render(valueCell('Ada'));
  expect(appliedFade('Ada')).not.toMatch(/animation/i);

  view.rerender(valueCell('Grace'));
  const animation = appliedFade('Grace');
  expect(animation).toContain('200ms');
  expect(animation).toContain('var(--ease-soft)');
  expect(animation).not.toMatch(/transform|translate|scale/);
  const frames = fadeFrames(animation);
  expect(frames).toMatch(/opacity/);
  expect(frames).not.toMatch(/transform|translate|scale/);
});

test('a cell does not animate when it is re-rendered with the same value', () => {
  const view = render(valueCell('Ada'));
  view.rerender(valueCell('Ada'));
  expect(screen.getByText('Ada')).toBeTruthy();
  expect(appliedFade('Ada')).not.toMatch(/animation/i);
});

test('no animation under prefers-reduced-motion', () => {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('prefers-reduced-motion'),
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }));
  const view = render(valueCell('Ada'));
  view.rerender(valueCell('Grace'));
  expect(screen.getByText('Grace')).toBeTruthy();
  expect(appliedFade('Grace')).not.toMatch(/animation/i);
});


test('renders manual override lock indicator when cellData.isManualOverride is true', () => {
  render(
    <AGCellRenderer
      data={
        {
          id: 'row-1',
          c: { value: 'Manual Value', status: 'completed', isManualOverride: true },
        } as unknown as TableRowData
      }
      colDef={{ headerName: 'Name' }}
      columnId="c"
      columnType="processor"
    />
  );

  expect(screen.getByTestId('cell-manual-override-lock')).toBeTruthy();
  expect(
    screen.getByLabelText('Manually overridden (locked)')
  ).toBeTruthy();
});

test('[QA09] completed scalar processor results open See result', () => {
  const onOpen = vi.fn();
  render(<AGCellRenderer
    data={{ id: 'r', c: { value: 'ready', status: 'completed' } } as unknown as TableRowData}
    columnId="c"
    columnType="processor"
    onOpenJsonModal={onOpen}
  />);
  fireEvent.click(screen.getByRole('button', { name: 'Open result: See result' }));
  expect(onOpen).toHaveBeenCalledWith({ value: 'ready' }, 'r', 'c');
});

test('[QA09] a saved partial result retains the result and destination controls', () => {
  render(<AGCellRenderer
    data={{ id: 'r', c: {
      value: { imported: 100 },
      status: 'completed',
      userErrorMessage: 'Partial import saved 100 rows. A later page could not be loaded.',
      errorMessage: 'upstream error with technical details',
    } } as unknown as TableRowData}
    columnId="c"
    columnType="processor"
    outputTableId="child"
  />);
  expect(screen.getByRole('button', { name: 'Open result: See result' })).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Go to table' }).getAttribute('href')).toBe('/workbooks/book/child');
  expect(screen.getByLabelText('Partial results')).toBeTruthy();
  expect(screen.queryByText(/upstream error/)).toBeNull();
});

test('[QA09] a missing saved destination leaves the result available', () => {
  render(<WorkbookTableIdsContext.Provider value={new Set(['parent'])}>
    <AGCellRenderer
      data={{ id: 'r', c: { value: { imported: 1 }, status: 'completed' } } as unknown as TableRowData}
      columnId="c"
      columnType="processor"
      outputTableId="removed"
    />
  </WorkbookTableIdsContext.Provider>);
  expect(screen.getByRole('button', { name: 'Open result: See result' })).toBeTruthy();
  expect(screen.getByText('Target table unavailable')).toBeTruthy();
  expect(screen.queryByRole('link', { name: 'Go to table' })).toBeNull();
});

test.each([
  { errorCode: 'RICHAPI_NOT_CONNECTED', userErrorMessage: 'Connect your RichAPI key in Integrations to run enrichments.' },
  { userErrorMessage: 'Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations.' },
])('hosted: an old own-key failure offers Run again, not Connect RichAPI', (partial) => {
  const onRunCell = renderCell({ value: null, status: 'failed', ...partial }, vi.fn(), hostedFixture);
  expect(screen.queryByRole('button', { name: 'Connect RichAPI' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Explain why Work email failed' }));
  expect(document.body.textContent).not.toMatch(/RichAPI/);
  expect(document.body.innerHTML).not.toMatch(/RichAPI/);
  const again = screen.getByRole('button', { name: 'Run again: Work email on this row' });
  expect(again.textContent).toBe('Run again');
  fireEvent.click(again);
  expect(onRunCell).toHaveBeenCalledWith('row-1', 'col-email');
  expect(openConnectRichApi).not.toHaveBeenCalled();
});

test('hosted: a failed TexAu AI call does not ask for credentials', () => {
  const cell = { value: null, status: 'failed', userErrorMessage: 'Authentication failed - Please verify your API credentials' };
  renderCell(cell, vi.fn(), hostedFixture, 'ai');
  expect(document.body.textContent).toContain('AI is not available right now.');
  expect(document.body.innerHTML).not.toMatch(/credentials/);
});
