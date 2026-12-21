"use client";

import type { ReactNode } from "react";

export interface NotificationRendererConfig {
  icon?: ReactNode;
  render: (notification: NotificationItem) => ReactNode;
  getHref?: (notification: NotificationItem) => string | undefined;
  // Optional handler invoked when the notification is clicked. When provided,
  // it runs in addition to (and before) any href navigation. Returning `true`
  // signals the click was fully handled and navigation should be skipped.
  onClick?: (notification: NotificationItem) => boolean | void;
}

// Matches the backend NotificationResponse DTO
export interface NotificationItem {
  id: string;
  eventType: string;
  title: string;
  body: string;
  category: string;
  details?: Record<string, unknown>;
  createdAt: string;
  readAt?: string | null;
}

// Map from eventType → renderer config
const renderers = new Map<string, NotificationRendererConfig>();

export function registerNotificationRenderer(
  eventType: string,
  config: NotificationRendererConfig,
): void {
  renderers.set(eventType, config);
}

// Returns the renderer for an event type, or a safe default for unknown types.
// The fallback ensures forward-compatibility: if the backend registers a new type
// before the frontend does, users still see a readable notification.
export function getRenderer(eventType: string): NotificationRendererConfig {
  return (
    renderers.get(eventType) ?? {
      render: (n) => (
        <div>
          <p className="font-medium text-sm">{n.title}</p>
          {n.body && <p className="text-muted-foreground text-xs">{n.body}</p>}
        </div>
      ),
    }
  );
}
