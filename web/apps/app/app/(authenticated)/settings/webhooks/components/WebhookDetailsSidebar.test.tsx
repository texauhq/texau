import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { WebhookDetailsSidebar } from './WebhookDetailsSidebar';

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: { id: 'ws-1' } }),
}));

const fixture = vi.hoisted(() => ({ ready: false, copySuccess: vi.fn() }));

vi.mock('@repo/design-system/lib/utils', async (importOriginal) => ({
  ...await importOriginal<typeof import('@repo/design-system/lib/utils')>(),
  toast: { success: fixture.copySuccess },
}));

vi.mock('@/lib/publicUrls', () => ({ webhookBaseUrl: () => 'https://webhooks.example.test' }));

vi.mock('@/services/webhooksApi', () => ({
  useWebhooksApi: () => ({
    getWebhookConfig: async () => ({ data: { slug: 'fixture-slug', tableName: 'Leads', type: 'INCOMING' } }),
    getWebhookEvents: async () => ({ data: [] }),
    replayWebhookEvent: vi.fn(),
    isAuthReady: fixture.ready,
  }),
}));

vi.mock('@/store/hooks/useUser', () => ({
  useUser: () => ({ user: { id: 'user-1' } }),
}));

afterEach(() => {
  cleanup();
  fixture.ready = false;
  fixture.copySuccess.mockClear();
  vi.unstubAllGlobals();
});

test('renders a right-side dialog and Escape calls onClose', () => {
  const onClose = vi.fn();
  render(<WebhookDetailsSidebar webhookId={null} isOpen onClose={onClose} />);

  const dialog = screen.getByRole('dialog');
  expect(dialog.className).toContain('right-0');

  fireEvent.keyDown(document, { key: 'Escape' });
  expect(onClose).toHaveBeenCalled();
});

test('copy is named and asks the user to retry when the clipboard is unavailable', async () => {
  fixture.ready = true;
  const writeText = vi.fn().mockRejectedValueOnce(new Error('Permission denied')).mockResolvedValueOnce(undefined);
  vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
  render(<WebhookDetailsSidebar webhookId="wh-1" isOpen onClose={vi.fn()} />);
  const copy = await screen.findByRole('button', { name: 'Copy webhook URL' });
  fireEvent.click(copy);

  expect((await screen.findByRole('alert')).textContent).toContain('Could not copy the Webhook URL');
  expect(fixture.copySuccess).not.toHaveBeenCalled();
  fireEvent.click(copy);
  await waitFor(() => expect(fixture.copySuccess).toHaveBeenCalledWith('Webhook URL copied to clipboard'));
  expect(screen.queryByRole('alert')).toBeNull();
});
