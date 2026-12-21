"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useStableAuth } from "@repo/auth/client";
import { env } from "@/env";
import { authProvider } from "@/lib/edition";
import { reconnectDelayMs } from "@/lib/sseBackoff";
import { expireLocalSession } from "@/services/sessionExpiry";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { useSelector } from "react-redux";
import { selectActiveWorkspaceOrganizationId } from "@/store/selectors";
import * as Sentry from "@sentry/nextjs";
import type { RowUpdatedEvent, ExecutionStatusEvent, JobProgressEvent } from "@/services/types";

export type { RowUpdatedEvent, ExecutionStatusEvent, JobProgressEvent };

export interface UseSSEOptions {
  /** Callback when a message is received from the SSE stream (generic, backward-compat) */
  onMessage?: (event: MessageEvent) => void;
  /** Typed callback for row_added / row_updated / row_deleted events */
  onRowUpdated?: (event: RowUpdatedEvent) => void;
  /** Typed callback for execution_status events (job terminal state) */
  onExecutionStatus?: (event: ExecutionStatusEvent) => void;
  /** Typed callback for job_progress events (live counts and the terminal reason) */
  onJobProgress?: (event: JobProgressEvent) => void;
  /** Typed callback for the initial connected handshake */
  onConnected?: (data: { clientId: string; tableId: string }) => void;
  /** Callback for keep-alive heartbeats */
  onKeepAlive?: () => void;
  /** Callback when the connection is opened */
  onOpen?: () => void;
  /** Callback when the connection is closed */
  onClose?: () => void;
  /** Callback when an error occurs */
  onError?: (error: Event) => void;
  /** Whether to automatically connect when the hook is initialized */
  autoConnect?: boolean;
  /** Maximum number of reconnection attempts (default: Infinity) */
  maxReconnectAttempts?: number;
}

export interface UseSSEReturn {
  /** Connect to the SSE stream */
  connect: () => void;
  /** Disconnect from the SSE stream */
  disconnect: () => void;
  /** Whether the connection is currently active */
  isConnected: boolean;
  /** Current connection state */
  connectionState: "disconnected" | "connecting" | "connected" | "error";
}

/**
 * Custom hook for Server-Sent Events (SSE) with authentication and automatic reconnection.
 * Reconnects with exponential backoff and jitter (1 s up to 30 s, reset once a connection
 * opens). With local sign-in a 401 ends the session and stops retrying; otherwise it is
 * retried, since a fresh token may be issued by then.
 *
 * Uses fetch with ReadableStream to support custom headers (authentication).
 * Implements full SSE event-block parsing per the spec:
 *   - `event:` sets the event type
 *   - `data:` accumulates payload lines
 *   - blank line dispatches the buffered event
 *   - stream end dispatches any trailing incomplete block (no trailing blank line)
 *
 * Named event callbacks (onRowUpdated, onExecutionStatus, onConnected, onKeepAlive)
 * are dispatched based on the `event:` field. The generic `onMessage` callback is
 * also fired for any event carrying a data payload (backward-compatible).
 *
 * @param endpoint - SSE endpoint path (relative to base URL)
 * @param options - Configuration options
 * @returns Object with connect, disconnect functions and connection state
 *
 * @example
 * ```tsx
 * const { connect, disconnect, isConnected } = useSSE('/tables/123/subscribe', {
 *   onRowUpdated: (event) => {
 *     // merge event.rows into local state
 *   },
 *   onExecutionStatus: (event) => {
 *     // handle job completion
 *   },
 *   autoConnect: true,
 * });
 * ```
 */
export function useSSE(endpoint: string, options: UseSSEOptions = {}): UseSSEReturn {
  const {
    onMessage,
    onRowUpdated,
    onExecutionStatus,
    onJobProgress,
    onConnected,
    onKeepAlive,
    onOpen,
    onClose,
    onError,
    autoConnect = false,
    maxReconnectAttempts = Infinity,
  } = options;

  const { getToken, isAuthReady, isSignedIn } = useStableAuth();
  const organisationId = useSelector(selectActiveWorkspaceOrganizationId);
  const baseUrl = env.NEXT_PUBLIC_API_URL;

  const [connectionState, setConnectionState] = useState<
    "disconnected" | "connecting" | "connected" | "error"
  >("disconnected");
  const abortControllerRef = useRef<AbortController | null>(null);
  const reconnectTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  const reconnectAttemptsRef = useRef<number>(0);
  const shouldReconnectRef = useRef<boolean>(false);
  const connectionStateRef = useRef<"disconnected" | "connecting" | "connected" | "error">(
    "disconnected",
  );

  // Keep all callbacks in refs to avoid stale closures in the stream-reading loop
  const onMessageRef = useRef(onMessage);
  const onRowUpdatedRef = useRef(onRowUpdated);
  const onExecutionStatusRef = useRef(onExecutionStatus);
  const onJobProgressRef = useRef(onJobProgress);
  const onConnectedRef = useRef(onConnected);
  const onKeepAliveRef = useRef(onKeepAlive);
  const onOpenRef = useRef(onOpen);
  const onCloseRef = useRef(onClose);
  const onErrorRef = useRef(onError);

  // Keep connectionStateRef in sync with connectionState
  useEffect(() => {
    connectionStateRef.current = connectionState;
  }, [connectionState]);

  // Keep callback refs up to date
  useEffect(() => {
    onMessageRef.current = onMessage;
    onRowUpdatedRef.current = onRowUpdated;
    onExecutionStatusRef.current = onExecutionStatus;
    onJobProgressRef.current = onJobProgress;
    onConnectedRef.current = onConnected;
    onKeepAliveRef.current = onKeepAlive;
    onOpenRef.current = onOpen;
    onCloseRef.current = onClose;
    onErrorRef.current = onError;
  }, [
    onMessage,
    onRowUpdated,
    onExecutionStatus,
    onJobProgress,
    onConnected,
    onKeepAlive,
    onOpen,
    onClose,
    onError,
  ]);

  /**
   * Dispatch a fully-parsed SSE event block to the appropriate typed callback.
   * Also fires the generic onMessage for backward compatibility.
   */
  const dispatchEvent = useCallback((eventType: string, data: string) => {
    if (!data) {
      // Keep-alive events have no data payload
      if (eventType === "keep-alive") {
        onKeepAliveRef.current?.();
      }
      return;
    }

    try {
      const parsed = JSON.parse(data);

      // Generic backward-compat callback
      const genericEvent = new MessageEvent("message", { data: data.trim() });
      onMessageRef.current?.(genericEvent);

      // Dispatch to the appropriate typed callback
      switch (eventType) {
        case "message":
          // row_added / row_updated / row_deleted events arrive as event type "message"
          onRowUpdatedRef.current?.(parsed as RowUpdatedEvent);
          break;
        case "execution_status":
          onExecutionStatusRef.current?.(parsed as ExecutionStatusEvent);
          break;
        case "job_progress":
          onJobProgressRef.current?.(parsed as JobProgressEvent);
          break;
        case "connected":
          onConnectedRef.current?.(parsed as { clientId: string; tableId: string });
          break;
        case "keep-alive":
          onKeepAliveRef.current?.();
          break;
        default:
          // Unknown event type — the generic onMessage above already handled it
          break;
      }
    } catch (error) {
      Sentry.captureException(error);
    }
  }, []);

  const disconnect = useCallback(() => {
    shouldReconnectRef.current = false;

    if (reconnectTimeoutRef.current) {
      clearTimeout(reconnectTimeoutRef.current);
      reconnectTimeoutRef.current = null;
    }

    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
      abortControllerRef.current = null;
    }

    connectionStateRef.current = "disconnected";
    setConnectionState("disconnected");
    reconnectAttemptsRef.current = 0;
  }, []);

  const connectRef = useRef<() => Promise<void>>(async () => {});

  /** Schedules the next attempt; false when the attempt limit is reached. */
  const scheduleReconnect = useCallback((): boolean => {
    if (!shouldReconnectRef.current || reconnectAttemptsRef.current >= maxReconnectAttempts) {
      return false;
    }
    const delay = reconnectDelayMs(reconnectAttemptsRef.current);
    reconnectAttemptsRef.current++;
    if (reconnectTimeoutRef.current) {
      clearTimeout(reconnectTimeoutRef.current);
    }
    reconnectTimeoutRef.current = setTimeout(() => {
      reconnectTimeoutRef.current = null;
      if (shouldReconnectRef.current) {
        void connectRef.current();
      }
    }, delay);
    return true;
  }, [maxReconnectAttempts]);

  const connect = useCallback(async () => {
    // Don't connect if already connected or connecting
    if (connectionStateRef.current === "connected" || connectionStateRef.current === "connecting") {
      return;
    }

    // Don't connect if auth is not ready
    if (!isAuthReady || !isSignedIn) {
      return;
    }

    if (!baseUrl) {
      return;
    }

    if (reconnectTimeoutRef.current) {
      clearTimeout(reconnectTimeoutRef.current);
      reconnectTimeoutRef.current = null;
    }

    shouldReconnectRef.current = true;
    connectionStateRef.current = "connecting";
    setConnectionState("connecting");

    const abortController = new AbortController();
    abortControllerRef.current = abortController;

    try {
      const token = await getToken();
      if (abortController.signal.aborted) return;
      if (!token) {
        throw new Error("Unable to get authentication token");
      }

      const workspaceId = getWorkspaceFromStorage();
      const url = `${baseUrl}${endpoint}`;

      const headers: Record<string, string> = {
        Accept: "text/event-stream",
        Authorization: `Bearer ${token}`,
      };

      if (workspaceId) {
        headers["X-Workspace-Id"] = workspaceId;
      }

      if (organisationId) {
        headers["X-Organisation-Id"] = organisationId;
      }

      const response = await fetch(url, {
        method: "GET",
        headers,
        signal: abortController.signal,
      });

      if (abortController.signal.aborted) return;
      if (response.status === 401 && authProvider() === "local") {
        // The local session is gone. Retrying cannot help, so end it the way the API client does.
        shouldReconnectRef.current = false;
        connectionStateRef.current = "error";
        setConnectionState("error");
        void expireLocalSession();
        return;
      }

      if (!response.ok) {
        throw new Error(`SSE connection failed: ${response.status} ${response.statusText}`);
      }

      if (!response.body) {
        throw new Error("Response body is null");
      }

      const reader = response.body.getReader();
      const decoder = new TextDecoder();

      // Per-line buffer and current event-block accumulators
      let lineBuffer = "";
      let currentEventType = "message"; // default per SSE spec
      let currentData = "";

      const processLine = (rawLine: string) => {
        const line = rawLine.endsWith("\r") ? rawLine.slice(0, -1) : rawLine;

        if (line === "") {
          // Empty line = end of event block → dispatch if we have data
          if (currentData || currentEventType === "keep-alive") {
            dispatchEvent(currentEventType, currentData);
          }
          currentEventType = "message";
          currentData = "";
        } else if (line.startsWith(":")) {
          // SSE comment — ignore
        } else if (line.startsWith("event:")) {
          currentEventType = line.slice(6).trim();
        } else if (line.startsWith("data:")) {
          const chunk = line.slice(5).trimStart();
          currentData = currentData ? `${currentData}\n${chunk}` : chunk;
        }
        // id: and retry: fields are intentionally not handled here
      };

      /** Dispatch a partially closed event block (no trailing blank line before EOF / close). */
      const flushPendingEventBlock = () => {
        if (currentData || currentEventType === "keep-alive") {
          dispatchEvent(currentEventType, currentData);
        }
        currentEventType = "message";
        currentData = "";
      };

      connectionStateRef.current = "connected";
      setConnectionState("connected");
      reconnectAttemptsRef.current = 0;
      onOpenRef.current?.();

      // Read the stream
      while (shouldReconnectRef.current && !abortController.signal.aborted) {
        const { done, value } = await reader.read();
        if (abortController.signal.aborted) return;

        if (value?.byteLength) {
          lineBuffer += decoder.decode(value, { stream: !done });
        }

        if (done) {
          lineBuffer += decoder.decode();
          const segments = lineBuffer.split("\n");
          lineBuffer = "";
          for (const rawLine of segments) {
            processLine(rawLine);
          }
          flushPendingEventBlock();
          break;
        }

        const segments = lineBuffer.split("\n");
        lineBuffer = segments.pop() ?? "";
        for (const rawLine of segments) {
          processLine(rawLine);
        }
      }

      // Connection closed (e.g. server/proxy idle timeout). Keep connectionStateRef
      // in sync *before* scheduling reconnect so connect()'s guard does not no-op
      // (ref was only updated from React state in useEffect, after microtasks).
      if (shouldReconnectRef.current) {
        connectionStateRef.current = "disconnected";
        setConnectionState("disconnected");
        onCloseRef.current?.();

        if (!scheduleReconnect()) {
          connectionStateRef.current = "error";
          setConnectionState("error");
          shouldReconnectRef.current = false;
        }
      }
    } catch (error) {
      if (abortController.signal.aborted) {
        // Connection was intentionally closed
        return;
      }
      Sentry.captureException(error);
      connectionStateRef.current = "error";
      setConnectionState("error");
      onErrorRef.current?.(error as Event);

      if (!scheduleReconnect()) {
        shouldReconnectRef.current = false;
      }
    }
  }, [
    endpoint,
    baseUrl,
    isAuthReady,
    isSignedIn,
    getToken,
    organisationId,
    scheduleReconnect,
    dispatchEvent,
  ]);

  useEffect(() => {
    connectRef.current = connect;
  }, [connect]);

  // Auto-connect if requested
  useEffect(() => {
    if (autoConnect && isAuthReady && isSignedIn) {
      connect();
    }

    return () => {
      disconnect();
    };
  }, [autoConnect, isAuthReady, isSignedIn, connect, disconnect]);

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      disconnect();
    };
  }, [disconnect]);

  return {
    connect,
    disconnect,
    isConnected: connectionState === "connected",
    connectionState,
  };
}
