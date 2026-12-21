'use client';

import { useV3 } from '@/providers/V3Provider';
import { NotificationsV3 } from './v3/NotificationsV3';
import { Button } from '@repo/design-system/components/ui/button';
import { Loader2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { NotificationItem } from '../components/notifications/NotificationItem';
import { useNotificationFeed } from '../components/notifications/NotificationFeedProvider';
// Registers the item renderers before the list paints.
import '../components/notifications/types';

function NotificationsPage() {
  const {
    count, items, hasMore, isLoading, isLoadingMore, isError, isPageError,
    isUpdating, mutationError, loadMore, reload, markAllRead,
  } = useNotificationFeed();
  const [, setTick] = useState(0);

  useEffect(() => {
    const id = setInterval(() => setTick((tick) => tick + 1), 30_000);
    return () => clearInterval(id);
  }, []);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {count > 0 ? (
        <div className="flex shrink-0 items-center justify-end px-4 py-3">
          <Button
            variant="ghost"
            size="sm"
            className="h-7 text-xs"
            onClick={() => void markAllRead()}
            disabled={isUpdating || isLoading || isError}
          >
            Mark all read
          </Button>
        </div>
      ) : null}
      <div className="min-h-0 flex-1 overflow-y-auto">
        {mutationError && <p className="px-4 text-sm text-destructive">{mutationError}</p>}
        {isLoading ? (
          <div className="flex items-center justify-center py-16">
            <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
          </div>
        ) : isError ? (
          <div className="p-4">
            <p>Notifications did not load</p>
            <Button variant="outline" size="sm" onClick={() => void reload()}>Try again</Button>
          </div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-16 text-muted-foreground">
            <p className="text-sm">{count === 0 ? "You're all caught up!" : 'Unread notifications have changed.'}</p>
          </div>
        ) : (
          <div className="divide-y">
            {items.map((notification) => (
              <NotificationItem
                key={notification.id}
                notification={notification}
              />
            ))}
            {hasMore ? (
              <div className="flex justify-center py-3">
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-xs"
                  onClick={loadMore}
                  disabled={isLoadingMore}
                >
                  {isLoadingMore ? (
                    <Loader2 className="mr-1.5 h-3 w-3 animate-spin" />
                  ) : null}
                  {isPageError ? 'Try loading more again' : 'Load more'}
                </Button>
              </div>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}

export default function NotificationsRoute() {
  const v3 = useV3();
  if (v3) {
    return <NotificationsV3 />;
  }
  return <NotificationsPage />;
}
