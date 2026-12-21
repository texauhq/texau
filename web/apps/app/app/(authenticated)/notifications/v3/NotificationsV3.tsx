'use client';

import { PageContainer } from '@/app/(authenticated)/components/v3/PageContainer';
import { Button } from '@repo/design-system/components/ui/button';
import { EmptyState } from '@repo/design-system/components/ui/empty-state';
import { ToggleGroup, ToggleGroupItem } from '@repo/design-system/components/ui/toggle-group';
import { Bell, BellOff } from 'lucide-react';
import { useState } from 'react';
import { useNotificationFeed } from '../../components/notifications/NotificationFeedProvider';
import { NotificationItem } from '../../components/notifications/NotificationItem';
import '../../components/notifications/types';

export function NotificationsV3() {
  const {
    count, items, hasMore, isLoading, isLoadingMore, isError, isPageError,
    isUpdating, mutationError, loadMore, reload, markAllRead,
  } = useNotificationFeed();
  const [filter, setFilter] = useState<'all' | 'unread'>('all');
  const visible = filter === 'unread' ? items.filter((item) => !item.readAt) : items;
  const lead = count === 0
    ? 'All read. Runs, exports, keys and team changes.'
    : `${count} unread. Runs, exports, keys and team changes.`;

  return (
    <PageContainer
      title="Notifications"
      subtitle={isLoading || isError ? undefined : lead}
      actions={
        <Button type="button" variant="outline" size="sm" onClick={() => void markAllRead()}
          disabled={count === 0 || isUpdating || isLoading || isError}
        >
          Mark all read
        </Button>
      }
    >
      {mutationError && <p className="text-sm text-destructive">{mutationError}</p>}
      {isError && (
        <div>
          <p>Notifications did not load</p>
          <Button type="button" variant="outline" size="sm" onClick={() => void reload()}>Try again</Button>
        </div>
      )}
      {isLoading ? (
        <p role="status">Loading notifications…</p>
      ) : (!isError || items.length > 0) ? (
        <>
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
            aria-label="Show"
            value={filter}
            onValueChange={(value) => {
              if (value === 'all' || value === 'unread') setFilter(value);
            }}
          >
            <ToggleGroupItem value="all">All</ToggleGroupItem>
            <ToggleGroupItem value="unread">Unread</ToggleGroupItem>
          </ToggleGroup>
          {visible.length > 0 ? (
            <ul className="divide-y divide-border">
              {visible.map((item) => (
                <li key={item.id}><NotificationItem notification={item} /></li>
              ))}
            </ul>
          ) : isError ? null : isLoadingMore ? (
            <p role="status">Loading more notifications…</p>
          ) : filter === 'unread' && count === 0 ? (
            <EmptyState variant="panel" icon={BellOff} title="No unread notifications"
              action={{ label: 'Show all', onClick: () => setFilter('all') }}
            />
          ) : count > 0 || hasMore ? (
            <p>{hasMore ? 'No unread notifications on this page.' : 'Unread notifications have changed.'}</p>
          ) : (
            <EmptyState variant="panel" icon={Bell} title="Nothing new"
              description="Finished runs, failures, exports and key problems show here."
            />
          )}
          {isPageError && <p className="text-sm text-destructive">More notifications did not load.</p>}
          {hasMore && (
            <Button type="button" variant="outline" size="sm" onClick={loadMore} disabled={isLoadingMore}>
              {isPageError ? 'Try again' : 'Load more'}
            </Button>
          )}
          {!hasMore && count > 0 && visible.length === 0 && (
            <Button type="button" variant="outline" size="sm" onClick={() => void reload()}>Refresh</Button>
          )}
          <p>Notifications older than 30 days are removed.</p>
        </>
      ) : null}
    </PageContainer>
  );
}
