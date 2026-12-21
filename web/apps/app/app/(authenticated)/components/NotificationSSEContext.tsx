'use client';

import React, { createContext, useCallback, useContext, useRef } from 'react';
import { useNotificationSSE } from './notifications/hooks/useNotificationSSE';
import type {
  NotificationSSEEvent,
  UnreadCountSSEEvent,
} from './notifications/hooks/useNotificationSSE';

export interface NotificationSubscriber {
  onNotification?: (event: NotificationSSEEvent) => void;
  onUnreadCount?: (event: UnreadCountSSEEvent) => void;
}

interface NotificationSSEContextValue {
  subscribe: (subscriber: NotificationSubscriber) => () => void;
}

const NotificationSSEContext = createContext<NotificationSSEContextValue | null>(null);

// NotificationSSEProvider owns the single SSE connection for the authenticated
// layout and fans events out to any registered subscriber objects. Consumers
// register a stable ref object so callbacks can be updated without re-subscribing.
export function NotificationSSEProvider({ children }: { children: React.ReactNode }) {
  const subscribers = useRef(new Set<NotificationSubscriber>());

  const handleNotification = useCallback((event: NotificationSSEEvent) => {
    subscribers.current.forEach((s) => s.onNotification?.(event));
  }, []);

  const handleUnreadCount = useCallback((event: UnreadCountSSEEvent) => {
    subscribers.current.forEach((s) => s.onUnreadCount?.(event));
  }, []);

  useNotificationSSE({ onNotification: handleNotification, onUnreadCount: handleUnreadCount });

  const subscribe = useCallback((subscriber: NotificationSubscriber) => {
    subscribers.current.add(subscriber);
    return () => {
      subscribers.current.delete(subscriber);
    };
  }, []);

  return (
    <NotificationSSEContext.Provider value={{ subscribe }}>
      {children}
    </NotificationSSEContext.Provider>
  );
}

export function useNotificationSSEContext() {
  const ctx = useContext(NotificationSSEContext);
  if (!ctx) throw new Error('useNotificationSSEContext must be used within NotificationSSEProvider');
  return ctx;
}
