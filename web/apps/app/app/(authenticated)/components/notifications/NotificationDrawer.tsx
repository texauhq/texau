"use client";

// Trigger all type renderer registrations before first render.
import "./types/index";

import { useEffect, useState } from "react";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@repo/design-system/components/ui/sheet";
import { Button } from "@repo/design-system/components/ui/button";
import { Loader2 } from "lucide-react";
import { useNotificationFeed } from "./NotificationFeedProvider";
import { NotificationItem } from "./NotificationItem";

interface NotificationDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function NotificationDrawer({ open, onOpenChange }: NotificationDrawerProps) {
  const {
    count, items, hasMore, isLoading, isLoadingMore, isError, isPageError,
    isUpdating, mutationError, loadMore, reload, markAllRead,
  } = useNotificationFeed();

  // Tick every 30s while the drawer is open so relative timestamps stay current.
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!open) return;
    const id = setInterval(() => setTick((t) => t + 1), 30_000);
    return () => clearInterval(id);
  }, [open]);

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="right" aria-describedby={undefined} className="flex w-[400px] flex-col p-0 sm:max-w-[400px]">
        <SheetHeader className="border-b px-4 pb-3 pt-4">
          {/* pr-8 keeps content clear of the Sheet's absolute-positioned X button */}
          <div className="flex items-center justify-between pr-8">
            <SheetTitle className="text-base">Notifications</SheetTitle>
            {count > 0 && (
              <Button
                variant="ghost"
                size="sm"
                className="h-7 text-xs"
                onClick={() => void markAllRead()}
                disabled={isUpdating || isLoading || isError}
              >
                Mark all read
              </Button>
            )}
          </div>
        </SheetHeader>

        <div className="flex-1 overflow-y-auto">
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
                  onClose={() => onOpenChange(false)}
                />
              ))}
              {hasMore && (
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
              )}
            </div>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
