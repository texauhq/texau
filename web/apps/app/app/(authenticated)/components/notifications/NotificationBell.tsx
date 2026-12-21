'use client';

import { useV3 } from '@/providers/V3Provider';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@repo/design-system/components/ui/popover';
import { cn } from '@repo/design-system/lib/utils';
import { Bell } from 'lucide-react';
import Link from 'next/link';
import { useState } from 'react';
import { useNotificationFeed } from './NotificationFeedProvider';
import { NotificationDrawer } from './NotificationDrawer';
import { NotificationItem } from './NotificationItem';

// NotificationBell renders the bell icon with an unread badge in the header.
// The feed and the SSE subscription live on NotificationFeedProvider, so the
// page and every bell share one list.
export function NotificationBell() {
  return useV3() ? <NotificationPopover /> : <NotificationSheetBell />;
}

// Prototype core.js:318-324: a 360px popover with the latest five items.
function NotificationPopover() {
  const [open, setOpen] = useState(false);
  const {
    count, items, isLoading, isError, isUpdating, mutationError, reload, markAllRead,
  } = useNotificationFeed();
  const latest = items.slice(0, 5);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="relative size-8"
          aria-haspopup="dialog"
          aria-label={`Notifications, ${count} unread`}
        >
          <Bell className="h-5 w-5" aria-hidden="true" />
          {count > 0 && (
            <span className="absolute -right-0.5 -top-0.5 flex h-4 min-w-[1rem] items-center justify-center rounded-full bg-destructive px-0.5 text-xs font-semibold leading-none text-white">
              {count > 99 ? '99+' : count}
            </span>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        aria-label="Notifications"
        role="dialog"
        className="flex w-[360px] flex-col overflow-hidden p-2"
      >
        <div className="flex shrink-0 items-center gap-2 px-1 pb-2">
          <strong className="flex-1 text-sm">Notifications</strong>
          {count > 0 && <span className="text-xs text-muted-foreground">{count} unread</span>}
          <button
            type="button"
            className="text-sm text-primary enabled:hover:underline disabled:opacity-50"
            disabled={count === 0 || isUpdating || isLoading || isError}
            onClick={() => void markAllRead()}
          >
            Mark all read
          </button>
        </div>
        {mutationError && <p className="px-1 text-sm text-destructive">{mutationError}</p>}
        {isError && (
          <div className="px-1 text-sm">
            <p>Notifications did not load</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void reload()}>Try again</Button>
          </div>
        )}
        {isLoading ? (
          <p role="status" className="px-1 text-sm text-muted-foreground">Loading notifications…</p>
        ) : isError && latest.length === 0 ? null : latest.length === 0 ? (
          <p className="px-1 text-sm text-muted-foreground">{count === 0 ? 'Nothing new.' : 'See all to check your unread notifications.'}</p>
        ) : (
          <div className="min-h-0 overflow-y-auto overscroll-contain divide-y divide-border border-t border-border">
            {latest.map((notification) => (
              <NotificationItem
                key={notification.id}
                notification={notification}
                onClose={() => setOpen(false)}
              />
            ))}
          </div>
        )}
        <Link
          href="/notifications"
          className="shrink-0 px-1 pt-2 text-sm text-primary hover:underline"
          onClick={() => setOpen(false)}
        >
          See all notifications
        </Link>
      </PopoverContent>
    </Popover>
  );
}

function NotificationSheetBell() {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const { count } = useNotificationFeed();

  return (
    <>
      <Button
        variant="ghost"
        size="icon"
        className="relative size-8"
        onClick={() => setDrawerOpen(true)}
        aria-label={
          count > 0 ? `${count} unread notifications` : 'Notifications'
        }
      >
        <Bell className="h-5 w-5" />
        {count > 0 && (
          <span
            className={cn(
              'absolute -right-0.5 -top-0.5 flex h-4 min-w-[1rem] items-center justify-center rounded-full bg-destructive px-0.5 text-xs font-semibold leading-none text-white'
            )}
          >
            {count > 99 ? '99+' : count}
          </span>
        )}
      </Button>

      <NotificationDrawer
        open={drawerOpen}
        onOpenChange={setDrawerOpen}
      />
    </>
  );
}
