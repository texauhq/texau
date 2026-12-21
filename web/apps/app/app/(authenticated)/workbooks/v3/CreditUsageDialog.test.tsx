import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { CreditUsageDialog } from './CreditUsageDialog';

const getUsageByWorkbook = vi.hoisted(() => vi.fn());

vi.mock('@/billing/useBillingApi', () => ({ useBillingApi: () => ({ getUsageByWorkbook, isAuthReady: true }) }));
vi.mock('next/link', () => ({
  default: ({ href, children }: { href: string; children?: ReactNode }) => <a href={href}>{children}</a>,
}));
vi.mock('@repo/design-system/components/ui/dialog', () => ({
  Dialog: ({ open, children }: { open?: boolean; children?: ReactNode }) => (open ? <>{children}</> : null),
  DialogContent: ({ children }: { children?: ReactNode }) => <div role="dialog">{children}</div>,
  DialogHeader: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
  DialogDescription: ({ children }: { children?: ReactNode }) => <p>{children}</p>,
}));

const workbook = { id: 'wb1', name: 'Leads' };
const item = (over: object) => ({
  workbookId: 'wb1',
  workbookName: 'Leads',
  totalCredits: 120,
  eventCount: 7,
  lastActivity: new Date(Date.now() - 2 * 86_400_000).toISOString(),
  ...over,
});
const show = () => render(<CreditUsageDialog workspaceId="w1" workbook={workbook} onClose={() => {}} />);

beforeEach(() => {
  getUsageByWorkbook.mockReset();
});
afterEach(cleanup);

test('shows the matching item and queries the last 30 days by name', async () => {
  getUsageByWorkbook.mockResolvedValue({
    items: [item({ workbookId: 'other', workbookName: 'Leads 2', totalCredits: 999 }), item({})],
  });
  show();
  expect(await screen.findByText('120 credits in the last 30 days')).toBeTruthy();
  expect(screen.getByText('7 runs')).toBeTruthy();
  expect(screen.getByText('Last activity 2 days ago')).toBeTruthy();
  expect(screen.getByText('View all usage').closest('a')?.getAttribute('href')).toBe('/settings/usage');
  const [workspaceId, options] = getUsageByWorkbook.mock.calls[0];
  expect(workspaceId).toBe('w1');
  expect(options.workbookName).toBe('Leads');
  const span = new Date(options.endTime).getTime() - new Date(options.startTime).getTime();
  expect(Math.round(span / 86_400_000)).toBe(30);
});

test('a non-matching item only means no credits used', async () => {
  getUsageByWorkbook.mockResolvedValue({ items: [item({ workbookId: 'other' })] });
  show();
  expect(await screen.findByText('No credits used in the last 30 days.')).toBeTruthy();
});

test('an error shows the load message', async () => {
  getUsageByWorkbook.mockRejectedValue(new Error('boom'));
  show();
  expect(await screen.findByText('Could not load usage.')).toBeTruthy();
});

test('singular counts and thousands separators', async () => {
  getUsageByWorkbook.mockResolvedValue({ items: [item({ totalCredits: 1, eventCount: 1 })] });
  const first = show();
  expect(await screen.findByText('1 credit in the last 30 days')).toBeTruthy();
  expect(screen.getByText('1 run')).toBeTruthy();
  first.unmount();
  getUsageByWorkbook.mockResolvedValue({ items: [item({ totalCredits: 1234, eventCount: 2 })] });
  show();
  expect(await screen.findByText('1,234 credits in the last 30 days')).toBeTruthy();
});
