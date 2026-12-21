import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { NotificationsV3 } from '../../notifications/v3/NotificationsV3';
import type { NotificationSubscriber } from '../NotificationSSEContext';
import { NotificationBell } from './NotificationBell';
import { NotificationFeedProvider } from './NotificationFeedProvider';
import type { NotificationItem } from './registry';

const apiClient = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
const toast = vi.hoisted(() => Object.assign(vi.fn(), { error: vi.fn() }));
let subscriber: NotificationSubscriber;
const subscribe = (value: NotificationSubscriber) => {
  subscriber = value;
  return () => undefined;
};

vi.mock('../NotificationSSEContext', () => ({ useNotificationSSEContext: () => ({ subscribe }) }));
vi.mock('@/hooks/useActiveWorkspace', () => ({ useActiveWorkspace: () => ({ role: 'MEMBER' }) }));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
vi.mock('@/hooks/useApiClient', () => ({ useApiClient: () => ({ apiClient }) }));
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@repo/design-system/components/ui/popover', () => ({
  Popover: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  PopoverTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  PopoverContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
}));

function note(id: string, unread: boolean): NotificationItem {
  return {
    id,
    eventType: 'unknown',
    title: `Note ${id}`,
    body: '',
    category: 'x',
    createdAt: new Date().toISOString(),
    readAt: unread ? null : new Date().toISOString(),
  };
}

let records: NotificationItem[];
function get(url: string) {
  if (url === '/notifications/unread-count') {
    return Promise.resolve({ data: { count: records.filter((row) => !row.readAt).length } });
  }
  const page = Number(new URL(url, 'http://example.test').searchParams.get('page'));
  return Promise.resolve({
    data: { notifications: records.slice((page - 1) * 20, page * 20), hasMore: page * 20 < records.length },
  });
}

function renderFeed(withPage = false) {
  return render(
    <NotificationFeedProvider>
      <NotificationBell />
      {withPage && <NotificationsV3 />}
    </NotificationFeedProvider>
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  records = [note('1', true), note('2', true)];
  apiClient.get.mockImplementation(get);
});

afterEach(cleanup);

test('mark all read is disabled at zero unread and empty shows its link', async () => {
  records = [];
  renderFeed();
  expect(await screen.findByText('Nothing new.')).toBeTruthy();
  const action = screen.getByRole<HTMLButtonElement>('button', { name: 'Mark all read' });
  expect(action.disabled).toBe(true);
  fireEvent.click(action);
  expect(apiClient.post).not.toHaveBeenCalled();
  expect(screen.getByRole('link', { name: 'See all notifications' }).getAttribute('href')).toBe('/notifications');
});

test('both views agree on 21 unread across two pages, a Mark all and Undo', async () => {
  records = Array.from({ length: 21 }, (_, i) => note(String(i + 1), true));
  const unread = records;
  apiClient.post.mockImplementation(async (url: string) => {
    if (url === '/notifications/mark-all-read') {
      records = unread.map((row) => ({ ...row, readAt: new Date().toISOString() }));
      return { data: { undoToken: 'u1' } };
    }
    records = unread;
    return { data: {} };
  });
  renderFeed(true);

  expect(await screen.findByText('21 unread')).toBeTruthy();
  expect(screen.getByText(/^21 unread\./)).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Notifications, 21 unread' })).toBeTruthy();
  fireEvent.click(screen.getAllByRole('button', { name: 'Mark all read' })[0]!);
  expect(screen.getAllByRole<HTMLButtonElement>('button', { name: 'Mark all read' }).every((button) => button.disabled)).toBe(true);
  await waitFor(() => expect(toast).toHaveBeenCalled());
  expect(screen.getByRole('button', { name: 'Notifications, 0 unread' })).toBeTruthy();
  expect(screen.getByText(/^All read\./)).toBeTruthy();
  const [message, options] = toast.mock.calls.at(-1)!;
  expect(message).toBe('Marked all as read.');
  act(() => options.action.onClick(new MouseEvent('click')));
  await screen.findByText(/^21 unread\./);
  expect(screen.getByRole('button', { name: 'Notifications, 21 unread' })).toBeTruthy();
  expect(apiClient.post).toHaveBeenCalledWith('/notifications/undo-read', { undoToken: 'u1' });
});

test('the popover shows the latest five and the prototype date format', async () => {
  records = Array.from({ length: 6 }, (_, i) => note(String(i + 1), true));
  renderFeed();
  expect(await screen.findByText('Note 5')).toBeTruthy();
  expect(screen.queryByText('Note 6')).toBeNull();
  expect(screen.getAllByText(/^Today \d{2}:\d{2}$/)).toHaveLength(5);
});

test('loading and a failed service have distinct states and Retry recovers', async () => {
  apiClient.get.mockRejectedValueOnce(new Error('down'));
  renderFeed();
  expect(screen.getByText('Loading notifications…')).toBeTruthy();
  expect(screen.queryByText('Nothing new.')).toBeNull();
  expect(await screen.findByText('Notifications did not load')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Note 1')).toBeTruthy();
});

test('a failed single read on page two reloads both views and keeps the failed item focused', async () => {
  records = Array.from({ length: 21 }, (_, i) => note(String(i + 1), i === 20));
  apiClient.post.mockRejectedValueOnce(new Error('down'));
  renderFeed(true);
  await screen.findByText(/^1 unread\./);
  fireEvent.click(screen.getByRole('radio', { name: 'Unread' }));
  expect(screen.queryByRole('heading', { name: 'No unread notifications' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
  const markRead = await screen.findByRole('button', { name: 'Mark read' });
  markRead.focus();
  fireEvent.click(markRead);

  await waitFor(() => expect(screen.getAllByText('Could not mark the notification as read. Try again.')).toHaveLength(2));
  expect(await screen.findByText(/^1 unread\./)).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Notifications, 1 unread' })).toBeTruthy();
  expect(screen.getByText('Note 21')).toBeTruthy();
  expect(document.activeElement).toBe(markRead);
  expect(apiClient.get).toHaveBeenCalledTimes(6);
  expect(apiClient.post).toHaveBeenCalledOnce();
});

test('keeps an event that arrives during the first page read and deduplicates replay', async () => {
  let finishPage!: (response: unknown) => void;
  apiClient.get.mockImplementation((url: string) => url.startsWith('/notifications?page=')
    ? new Promise((resolve) => { finishPage = resolve; })
    : get(url));
  renderFeed(true);
  const old = records;
  const event = note('3', true);
  records = [event, ...records];
  act(() => {
    subscriber.onNotification?.({ ...event, auditLogId: event.id });
    subscriber.onNotification?.({ ...event, auditLogId: event.id });
    finishPage({ data: { notifications: old, hasMore: false } });
  });

  expect(await screen.findByText(/^3 unread\./)).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Notifications, 3 unread' })).toBeTruthy();
  expect(screen.getAllByText('Note 3')).toHaveLength(2);
  expect(apiClient.get).toHaveBeenCalledTimes(3);
});

test('a failed Undo leaves the confirmed read state and explains that Undo may have expired', async () => {
  apiClient.post.mockImplementationOnce(async () => {
    records = records.map((row) => ({ ...row, readAt: new Date().toISOString() }));
    return { data: { undoToken: 'expired' } };
  }).mockRejectedValueOnce(new Error('expired'));
  renderFeed();
  await screen.findByText('2 unread');
  fireEvent.click(screen.getByRole('button', { name: 'Mark all read' }));
  await waitFor(() => expect(toast).toHaveBeenCalled());
  act(() => toast.mock.calls.at(-1)![1].action.onClick(new MouseEvent('click')));
  expect(await screen.findByText('Could not undo. The action may have expired.')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Notifications, 0 unread' })).toBeTruthy();
});

test('a count event refreshes a known item and supersedes an older request', async () => {
  let finishCount!: (response: unknown) => void;
  records = [note('1', true)];
  apiClient.get.mockImplementationOnce(() => new Promise((resolve) => { finishCount = resolve; }));
  renderFeed();
  await waitFor(() => expect(apiClient.get).toHaveBeenCalledTimes(2));
  await act(async () => {});
  const known = records[0]!;

  act(() => {
    subscriber.onNotification?.({ ...known, auditLogId: known.id });
    subscriber.onUnreadCount?.({ count: 1 });
    finishCount({ data: { count: 0 } });
  });

  expect(await screen.findByText('1 unread')).toBeTruthy();
  expect(screen.getAllByText('Note 1')).toHaveLength(1);
  expect(apiClient.get).toHaveBeenCalledTimes(3);
});

test('a delayed count event cannot undo the count confirmed after Mark all read', async () => {
  apiClient.post.mockImplementationOnce(async () => {
    records = records.map((row) => ({ ...row, readAt: new Date().toISOString() }));
    return { data: {} };
  });
  renderFeed();
  await screen.findByText('2 unread');
  fireEvent.click(screen.getByRole('button', { name: 'Mark all read' }));
  await waitFor(() => expect(toast).toHaveBeenCalled());

  act(() => subscriber.onUnreadCount?.({ count: 2 }));
  expect(screen.getByRole('button', { name: 'Notifications, 0 unread' })).toBeTruthy();
  await waitFor(() => expect(apiClient.get).toHaveBeenCalledTimes(5));
});
