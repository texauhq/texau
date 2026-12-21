"use client";

import { canAccessBilling } from "@/constants/roles";
import { useActiveWorkspace } from "@/hooks/useActiveWorkspace";
import { when } from "@/lib/when";
import { useV3 } from "@/providers/V3Provider";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { cn } from "@repo/design-system/lib/utils";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useNotificationFeed } from "./NotificationFeedProvider";
import { getRenderer } from "./registry";
import type { NotificationItem as NotificationItemType } from "./registry";

function relativeTime(isoString: string): string {
  const diff = Date.now() - new Date(isoString).getTime();
  const mins = Math.floor(diff / 60_000);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  return `${days}d ago`;
}

interface NotificationItemProps {
  notification: NotificationItemType;
  onClose?: () => void;
}

export function NotificationItem({ notification, onClose }: NotificationItemProps) {
  const router = useRouter();
  const billingEnabled = useBillingEnabled();
  const workspace = useActiveWorkspace();
  const billing = billingEnabled && canAccessBilling(workspace?.role ?? "");
  const v3 = useV3();
  const { isUpdating, markRead } = useNotificationFeed();
  const renderer = getRenderer(notification.eventType);
  const unread = !notification.readAt;
  const rawHref = renderer.getHref?.(notification);
  const href = rawHref && (billing || !rawHref.startsWith('/settings/billing')) ? rawHref : undefined;
  const blocked = unread && isUpdating;

  function open() {
    if (unread) void markRead(notification.id);
    const handled = renderer.onClick?.(notification);
    if (handled || href) onClose?.();
    return handled;
  }

  const body = (
    <>
      {renderer.icon && <div className="mt-0.5 shrink-0" aria-hidden="true">{renderer.icon}</div>}
      <div className="min-w-0 flex-1">
        {renderer.render(notification)}
        <time dateTime={notification.createdAt} className="mt-1 block text-muted-foreground text-xs">
          {v3 ? when(notification.createdAt) : relativeTime(notification.createdAt)}
        </time>
        {unread && <span className="sr-only">Unread</span>}
      </div>
      {unread && <span className="mt-2 size-2 shrink-0 rounded-full bg-primary" aria-hidden="true" />}
    </>
  );

  const className = cn("flex w-full gap-3 px-4 py-3 text-left", unread && "bg-accent/60 dark:bg-primary/20");
  if (!v3) {
    return (
      <button
        type="button"
        disabled={blocked}
        className={cn(className, "transition-colors hover:bg-muted/50")}
        onClick={() => {
          if (!open() && href) router.push(href);
        }}
      >
        {body}
      </button>
    );
  }

  return (
    <div className={cn(className, "flex-col gap-1")}>
      <div className="flex gap-3">{body}</div>
      {(href || renderer.onClick || unread) && (
        <div className="flex items-center gap-3 text-sm text-primary">
          {href ? (
            <Link href={href} aria-disabled={blocked || undefined} className="hover:underline" onClick={(event) => {
              if (blocked || open()) event.preventDefault();
            }}>
              Open
            </Link>
          ) : renderer.onClick ? (
            <button type="button" disabled={blocked} className="enabled:hover:underline disabled:opacity-50" onClick={open}>
              Open
            </button>
          ) : null}
          {unread && (
            <button
              type="button"
              aria-disabled={blocked || undefined}
              className="hover:underline aria-disabled:opacity-50"
              onClick={() => { if (!blocked) void markRead(notification.id); }}
            >
              Mark read
            </button>
          )}
        </div>
      )}
    </div>
  );
}
