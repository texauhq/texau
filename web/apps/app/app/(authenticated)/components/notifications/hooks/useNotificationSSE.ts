"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useStableAuth } from "@repo/auth/client";
import { env } from "@/env";
import { authProvider } from "@/lib/edition";
import { reconnectDelayMs } from "@/lib/sseBackoff";
import { expireLocalSession } from "@/services/sessionExpiry";

export interface NotificationSSEEvent {
  auditLogId: string;
  eventType: string;
  title: string;
  body: string;
  category: string;
  details?: Record<string, unknown>;
  createdAt: string;
}

export interface UnreadCountSSEEvent {
  count: number;
}

interface UseNotificationSSEOptions {
  onNotification?: (event: NotificationSSEEvent) => void;
  onUnreadCount?: (event: UnreadCountSSEEvent) => void;
  onConnected?: () => void;
  autoConnect?: boolean;
}

// Standalone SSE hook for the per-user notification stream. It handles the
// "notification" and "unread_count" named events specifically. It reconnects with
// exponential backoff and jitter, waits for a token that has not arrived yet, and
// stops on a 401 under local sign-in after ending the session.
// Keeps the same fetch-based ReadableStream approach as the existing useSSE hook.
export function useNotificationSSE(options: UseNotificationSSEOptions = {}) {
  const {
    onNotification,
    onUnreadCount,
    onConnected,
    autoConnect = true,
  } = options;

  const { getToken, isAuthReady, isSignedIn } = useStableAuth();
  const [isConnected, setIsConnected] = useState(false);

  const abortRef = useRef<AbortController | null>(null);
  const shouldReconnectRef = useRef(false);
  const reconnectTimerRef = useRef<NodeJS.Timeout | null>(null);
  const connectedRef = useRef(false);
  const connectingRef = useRef(false);
  // Bumped by disconnect, so an attempt that was in flight knows it is stale.
  const generationRef = useRef(0);
  const attemptsRef = useRef(0);
  const connectRef = useRef<() => Promise<void>>(async () => {});

  const onNotificationRef = useRef(onNotification);
  const onUnreadCountRef = useRef(onUnreadCount);
  const onConnectedRef = useRef(onConnected);

  useEffect(() => {
    onNotificationRef.current = onNotification;
    onUnreadCountRef.current = onUnreadCount;
    onConnectedRef.current = onConnected;
  }, [onNotification, onUnreadCount, onConnected]);

  const disconnect = useCallback(() => {
    shouldReconnectRef.current = false;
    if (reconnectTimerRef.current) {
      clearTimeout(reconnectTimerRef.current);
      reconnectTimerRef.current = null;
    }
    abortRef.current?.abort();
    abortRef.current = null;
    generationRef.current++;
    connectedRef.current = false;
    connectingRef.current = false;
    attemptsRef.current = 0;
    setIsConnected(false);
  }, []);

  const scheduleReconnect = useCallback(() => {
    if (!shouldReconnectRef.current) return;
    const delay = reconnectDelayMs(attemptsRef.current);
    attemptsRef.current++;
    reconnectTimerRef.current = setTimeout(() => {
      reconnectTimerRef.current = null;
      if (shouldReconnectRef.current) void connectRef.current();
    }, delay);
  }, []);

  const connect = useCallback(async () => {
    if (connectedRef.current || connectingRef.current) return;
    if (!isAuthReady || !isSignedIn) return;
    if (!env.NEXT_PUBLIC_API_URL) return;

    shouldReconnectRef.current = true;
    connectingRef.current = true;
    const generation = generationRef.current;

    const token = await getToken();
    if (generation !== generationRef.current) return;
    if (!token) {
      // The token can arrive after the first attempt, so try again later.
      connectingRef.current = false;
      scheduleReconnect();
      return;
    }

    const url = `${env.NEXT_PUBLIC_API_URL}/notifications/subscribe`;
    const abortController = new AbortController();
    abortRef.current = abortController;

    try {
      const response = await fetch(url, {
        headers: {
          // No Cache-Control here: it is not in the backend's CORS allow-list,
          // so the preflight fails cross-origin. The server sends no-cache itself.
          Accept: "text/event-stream",
          Authorization: `Bearer ${token}`,
        },
        signal: abortController.signal,
      });

      if (response.status === 401 && authProvider() === "local") {
        shouldReconnectRef.current = false;
        void expireLocalSession();
        return;
      }

      if (!response.ok || !response.body) throw new Error("SSE connect failed");

      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      connectedRef.current = true;
      attemptsRef.current = 0;
      setIsConnected(true);

      let lineBuf = "";
      let eventType = "message";
      let dataBuf = "";

      const dispatch = (type: string, data: string) => {
        if (!data) return;
        try {
          const parsed = JSON.parse(data);
          if (type === "notification") {
            onNotificationRef.current?.(parsed as NotificationSSEEvent);
          } else if (type === "unread_count") {
            onUnreadCountRef.current?.(parsed as UnreadCountSSEEvent);
          } else if (type === "connected") {
            onConnectedRef.current?.();
          }
        } catch {
          // ignore malformed JSON
        }
      };

      const processLine = (line: string) => {
        if (line === "") {
          if (dataBuf || eventType === "keep-alive") {
            dispatch(eventType, dataBuf);
          }
          eventType = "message";
          dataBuf = "";
        } else if (line.startsWith("event:")) {
          eventType = line.slice(6).trim();
        } else if (line.startsWith("data:")) {
          const chunk = line.slice(5).trimStart();
          dataBuf = dataBuf ? `${dataBuf}\n${chunk}` : chunk;
        }
      };

      while (shouldReconnectRef.current && !abortController.signal.aborted) {
        const { done, value } = await reader.read();
        if (value?.byteLength) {
          lineBuf += decoder.decode(value, { stream: !done });
        }
        const lines = lineBuf.split("\n");
        const trailingLine = done ? (lines.pop() ?? "") : "";
        lineBuf = done ? "" : (lines.pop() ?? "");
        for (const rawLine of lines) {
          processLine(rawLine.replace(/\r$/, ""));
        }
        if (done) {
          if (trailingLine) processLine(trailingLine.replace(/\r$/, ""));
          processLine("");
          break;
        }
      }
    } catch {
      // swallow abort errors
    } finally {
      if (generation === generationRef.current) {
        connectedRef.current = false;
        connectingRef.current = false;
        setIsConnected(false);
        scheduleReconnect();
      }
    }
  }, [isAuthReady, isSignedIn, getToken, scheduleReconnect]);

  useEffect(() => {
    connectRef.current = connect;
  }, [connect]);

  useEffect(() => {
    if (autoConnect && isAuthReady && isSignedIn) {
      connect();
    }
    return () => disconnect();
  }, [autoConnect, isAuthReady, isSignedIn, connect, disconnect]);

  return { isConnected, connect, disconnect };
}
