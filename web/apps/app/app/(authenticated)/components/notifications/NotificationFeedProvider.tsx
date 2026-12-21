'use client';

import { useApiClient } from '@/hooks/useApiClient';
import { toast } from '@repo/design-system/components/ui/sonner';
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { useNotificationSSEContext, type NotificationSubscriber } from '../NotificationSSEContext';
import { useNotifications } from './hooks/useNotifications';
import { useUnreadCount } from './hooks/useUnreadCount';

type NotificationFeed = {
  count: number;
  items: ReturnType<typeof useNotifications>['items'];
  hasMore: boolean;
  isLoading: boolean;
  isLoadingMore: boolean;
  isError: boolean;
  isPageError: boolean;
  isUpdating: boolean;
  mutationError: string | null;
  loadMore: () => void;
  reload: () => Promise<unknown>;
  markRead: (id: string) => Promise<void>;
  markAllRead: () => Promise<void>;
};

const NotificationFeedContext = createContext<NotificationFeed | null>(null);

export function NotificationFeedProvider({ children }: { children: ReactNode }) {
  const { apiClient } = useApiClient();
  const unread = useUnreadCount();
  const feed = useNotifications();
  const { subscribe } = useNotificationSSEContext();
  const subRef = useRef<NotificationSubscriber>({});
  const updating = useRef(false);
  const [isUpdating, setIsUpdating] = useState(false);
  const [mutationError, setMutationError] = useState<string | null>(null);
  subRef.current.onNotification = (event) => {
    if (feed.onNotification(event)) void unread.refresh();
  };
  // Count events are unversioned and can arrive after a read write has completed.
  subRef.current.onUnreadCount = () => { void unread.refresh(); };
  useEffect(() => subscribe(subRef.current), [subscribe]);

  const reload = () => Promise.all([feed.reload(), unread.refresh()]);

  async function updateReadState(write: () => Promise<void>, errorMessage: string, singleId?: string) {
    if (updating.current) return false;
    updating.current = true;
    setIsUpdating(true);
    setMutationError(null);
    try {
      await write();
      if (singleId) {
        feed.markReadLocally(singleId);
        await unread.refresh();
      } else {
        await reload();
      }
      return true;
    } catch {
      setMutationError(errorMessage);
      toast.error(errorMessage);
      await reload();
      return false;
    } finally {
      updating.current = false;
      setIsUpdating(false);
    }
  }

  async function markRead(id: string) {
    if (!feed.items.some((item) => item.id === id && !item.readAt)) return;
    await updateReadState(async () => {
      await apiClient.post('/notifications/mark-read', { auditLogIds: [id] });
    }, 'Could not mark the notification as read. Try again.', id);
  }

  async function markAllRead() {
    if (unread.count === 0 || updating.current) return;
    let undoToken: string | null = null;
    const marked = await updateReadState(async () => {
      const response = await apiClient.post<{ undoToken?: string | null }>('/notifications/mark-all-read');
      undoToken = response.data.undoToken ?? null;
    }, 'Could not mark all read. Try again.');
    if (!marked) return;
    if (undoToken) {
      const token = undoToken;
      toast('Marked all as read.', {
        action: {
          label: 'Undo',
          onClick: (event) => {
            if (updating.current) {
              event.preventDefault();
              return;
            }
            void updateReadState(async () => {
              await apiClient.post('/notifications/undo-read', { undoToken: token });
            }, 'Could not undo. The action may have expired.');
          },
        },
      });
    } else {
      toast('Marked all as read.');
    }
  }

  const value: NotificationFeed = {
    count: unread.count,
    items: feed.items,
    hasMore: feed.hasMore,
    isLoading: feed.isLoading || unread.isLoading,
    isLoadingMore: feed.isLoadingMore,
    isError: feed.isError || unread.isError,
    isPageError: feed.isPageError,
    isUpdating,
    mutationError,
    loadMore: feed.loadMore,
    reload,
    markRead,
    markAllRead,
  };

  return (
    <NotificationFeedContext.Provider value={value}>
      {children}
    </NotificationFeedContext.Provider>
  );
}

export function useNotificationFeed(): NotificationFeed {
  const feed = useContext(NotificationFeedContext);
  if (!feed) {
    throw new Error('useNotificationFeed must be used within NotificationFeedProvider');
  }
  return feed;
}
