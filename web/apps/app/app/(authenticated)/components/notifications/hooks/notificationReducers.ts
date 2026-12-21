import type { NotificationItem } from '../registry';

// Pure state reducers for the notification list. Kept dependency-free so they
// can be unit-tested directly (see notificationReducers.test.ts).

// Mark a single notification read: set readAt on the matched unread item and
// keep it in the list (read items render greyed and are excluded from the badge
// via `!readAt` elsewhere). Already-read items are returned unchanged.
export function applyMarkRead(
  items: NotificationItem[],
  auditLogId: string
): NotificationItem[] {
  return items.map((item) =>
    item.id === auditLogId && !item.readAt
      ? { ...item, readAt: new Date().toISOString() }
      : item
  );
}

// Mark all notifications read: set readAt on every unread item, keeping them all
// in the list. Already-read items keep their original readAt.
export function applyMarkAllRead(
  items: NotificationItem[]
): NotificationItem[] {
  return items.map((item) =>
    item.readAt ? item : { ...item, readAt: new Date().toISOString() }
  );
}
