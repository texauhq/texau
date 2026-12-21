import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { IncomingWebhookModal } from './WebhooksModal/IncomingWebhookModal';
import { OutgoingWebhookModal } from './WebhooksModal/OutgoingWebhookModal';
import { JSONResponseModal } from './JSONResponseModal';
import { MergeColumnsModal } from './MergeColumnsModal';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({
    createColumn: vi.fn(),
    updateColumn: vi.fn(),
    getWorkspaceTable: vi.fn().mockResolvedValue({ data: { columns: [] } }),
    isAuthReady: false,
  }),
}));
vi.mock('@/services/webhooksApi', () => ({
  useWebhooksApi: () => ({ getWebhookConfig: vi.fn(), isAuthReady: false }),
}));
vi.mock('@/store/hooks/useUser', () => ({ useUser: () => ({ user: null }) }));
vi.mock('@/hooks/useActiveWorkspace', () => ({ useActiveWorkspace: () => null }));
vi.mock('next/navigation', () => ({ useParams: () => ({ tableId: 't1' }) }));
vi.mock('../WebhooksModal/JSONTreeView', () => ({ JSONTreeView: () => <div>tree</div> }));
vi.mock('./WebhooksModal/WebhookConfigView', () => ({ WebhookConfigView: () => <div>config</div> }));
vi.mock('./WebhooksModal/OutgoingWebhookForm', () => ({ OutgoingWebhookForm: () => <div>form</div> }));

afterEach(cleanup);

const cases: [string, (onOpenChange: () => void) => React.ReactElement, string][] = [
  ['JSONResponseModal', (c) => <JSONResponseModal open onOpenChange={c} jsonData={{ a: 1 }} />, 'Response Data'],
  ['IncomingWebhookModal', (c) => <IncomingWebhookModal open onOpenChange={c} tableName="Leads" />, 'Incoming webhook — Leads'],
  ['OutgoingWebhookModal', (c) => <OutgoingWebhookModal open onOpenChange={c} tableId="t1" tableName="Leads" />, 'Outgoing Webhook — Leads'],
];

test.each(cases)('%s is a named dialog that closes on Escape', (_n, ui, name) => {
  const onOpenChange = vi.fn();
  render(ui(onOpenChange));
  const dialog = screen.getByRole('dialog', { name });
  fireEvent.keyDown(dialog, { key: 'Escape' });
  expect(onOpenChange).toHaveBeenCalledWith(false);
});

test('MergeColumnsModal dialog is named Merge Columns', () => {
  render(<MergeColumnsModal isOpen onClose={() => {}} />);
  expect(screen.getByRole('dialog', { name: 'Merge Columns' })).toBeTruthy();
});

test('JSONResponseModal renders no dialog when closed', () => {
  render(<JSONResponseModal open={false} onOpenChange={() => {}} jsonData={{ a: 1 }} />);
  expect(screen.queryByRole('dialog')).toBeNull();
});
