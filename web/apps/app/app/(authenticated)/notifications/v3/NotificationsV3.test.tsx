import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { INVITATION_OPEN_EVENT } from '../../components/notifications/events';
import type { NotificationItem } from '../../components/notifications/registry';
import { NotificationsV3 } from './NotificationsV3';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let role = 'MEMBER';
vi.mock('@/hooks/useActiveWorkspace', () => ({ useActiveWorkspace: () => ({ role }) }));
vi.mock('@/providers/V3Provider', () => ({ useV3: () => true }));
vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => true }));

const ran: NotificationItem = {
  id: 'n1',
  eventType: 'table_ran',
  title: 'Lookup finished on Email.',
  body: '',
  category: 'runs',
  details: { tableID: 'tbl_1' },
  createdAt: '2026-11-16T00:00:00.000Z',
  readAt: null,
};

const exported: NotificationItem = {
  id: 'n2',
  eventType: 'something_new',
  title: 'Export file is ready.',
  body: '',
  category: 'exports',
  createdAt: '2026-11-15T00:00:00.000Z',
  readAt: '2026-11-15T01:00:00.000Z',
};

function makeFeed() {
  return {
    count: 1,
    items: [ran, exported],
    hasMore: false,
    isLoading: false,
    isLoadingMore: false,
    isError: false,
    loadMore: vi.fn(),
    reload: vi.fn(),
    markRead: vi.fn(),
    markAllRead: vi.fn(),
  };
}

let feed = makeFeed();

vi.mock('../../components/notifications/NotificationFeedProvider', () => ({
  useNotificationFeed: () => feed,
}));

beforeEach(() => {
  feed = makeFeed();
  role = 'MEMBER';
});

afterEach(() => {
  cleanup();
});

test('lists the real feed with links from the renderers', () => {
  render(<NotificationsV3 />);

  expect(screen.getByRole('heading', { name: 'Notifications' })).toBeTruthy();
  expect(
    screen.getByText('1 unread. Runs, exports, keys and team changes.')
  ).toBeTruthy();
  expect(screen.getByText('Lookup finished on Email.')).toBeTruthy();
  expect(screen.getByText('Export file is ready.')).toBeTruthy();
  const links = screen.getAllByRole('link', { name: 'Open' });
  expect(links).toHaveLength(1);
  expect(links[0]?.getAttribute('href')).toBe('/workbooks/open/tbl_1');
  expect(screen.getAllByRole('button', { name: 'Mark read' })).toHaveLength(1);
});

test('calls the shared read action from both Open and Mark read', () => {
  render(<NotificationsV3 />);
  fireEvent.click(screen.getByRole('button', { name: 'Mark read' }));
  expect(feed.markRead).toHaveBeenCalledWith('n1');

  const open = screen.getByRole('link', { name: 'Open' });
  open.addEventListener('click', (event) => event.preventDefault());
  fireEvent.click(open);
  expect(feed.markRead).toHaveBeenCalledTimes(2);
});

test('gates billing links and keeps invitation actions available', () => {
  feed.items = [
    { ...ran, eventType: 'credits_threshold' },
    { ...exported, eventType: 'workspace_member_invited' },
  ];
  render(<NotificationsV3 />);
  expect(screen.queryByRole('link', { name: 'Open' })).toBeNull();
  const invitation = vi.fn();
  window.addEventListener(INVITATION_OPEN_EVENT, invitation);
  fireEvent.click(screen.getByRole('button', { name: 'Open' }));
  window.removeEventListener(INVITATION_OPEN_EVENT, invitation);
  expect(invitation).toHaveBeenCalledOnce();
});

test('offers the billing destination to a hosted workspace owner', () => {
  role = 'OWNER';
  feed.items = [{ ...ran, eventType: 'credits_threshold' }];
  render(<NotificationsV3 />);
  expect(screen.getByRole('link', { name: 'Open' }).getAttribute('href')).toBe('/settings/billing');
});

test('unread hides read notices and an empty unread list offers show all', () => {
  feed.count = 0;
  feed.items = [exported];
  render(<NotificationsV3 />);

  fireEvent.click(screen.getByRole('radio', { name: 'Unread' }));
  expect(
    screen.getByRole('heading', { name: 'No unread notifications' })
  ).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Show all' }));
  expect(screen.getByText('Export file is ready.')).toBeTruthy();
});

test('loading and a failed load keep this screen', () => {
  feed.isLoading = true;
  const { rerender } = render(<NotificationsV3 />);
  expect(screen.getByText('Loading notifications…')).toBeTruthy();

  feed.isLoading = false;
  feed.isError = true;
  rerender(<NotificationsV3 />);
  expect(screen.getByText('Notifications did not load')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
  expect(feed.reload).toHaveBeenCalled();
});

test('an empty list says nothing new', () => {
  feed.count = 0;
  feed.items = [];
  render(<NotificationsV3 />);

  expect(screen.getByRole('heading', { name: 'Nothing new' })).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Mark all read' })).toHaveProperty(
    'disabled',
    true
  );
});

test('offers another page when the unread count includes items outside the loaded page', () => {
  feed.count = 1;
  feed.items = [exported];
  feed.hasMore = true;
  const { rerender } = render(<NotificationsV3 />);

  fireEvent.click(screen.getByRole('radio', { name: 'Unread' }));
  expect(screen.queryByRole('heading', { name: 'No unread notifications' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Load more' }));
  expect(feed.loadMore).toHaveBeenCalledOnce();
  feed.items = [exported, ran];
  feed.hasMore = false;
  rerender(<NotificationsV3 />);
  expect(screen.getByText(ran.title)).toBeTruthy();
});
