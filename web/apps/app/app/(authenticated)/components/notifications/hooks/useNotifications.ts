"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useApiClient } from "@/hooks/useApiClient";
import type { NotificationItem } from "../registry";
import { applyMarkRead } from "./notificationReducers";
import type { NotificationSSEEvent } from "./useNotificationSSE";

const PAGE_SIZE = 20;

export function useNotifications() {
  const [items, setItems] = useState<NotificationItem[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const loadedPages = useRef(0);
  const [isLoading, setIsLoading] = useState(true);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [isError, setIsError] = useState(false);
  const [isPageError, setIsPageError] = useState(false);
  const pending = useRef<NotificationItem[] | null>(null);
  const knownIds = useRef(new Set<string>());
  const { apiClient } = useApiClient();

  const fetchPage = useCallback(
    async (pageNum: number, lastPage = pageNum) => {
      const arrivals = pending.current?.slice() ?? [];
      pending.current = arrivals;
      const replace = pageNum === 1;
      setIsLoading(replace && loadedPages.current === 0);
      setIsLoadingMore(!replace);
      setIsPageError(false);
      if (replace) setIsError(false);
      try {
        const pages = await Promise.all(
          Array.from({ length: lastPage - pageNum + 1 }, (_, index) =>
            apiClient.get<{ notifications: NotificationItem[]; hasMore: boolean }>(
              `/notifications?page=${pageNum + index}&limit=${PAGE_SIZE}`,
            ),
          ),
        );
        if (pending.current !== arrivals) return;
        const notifications = pages.flatMap(({ data }) => data.notifications);
        notifications.forEach((item) => knownIds.current.add(item.id));
        setItems((prev) => {
          const loaded = new Set(notifications.map((item) => item.id));
          const retained = replace ? arrivals.filter((item) => !loaded.has(item.id)) : prev;
          const merged = new Map(retained.map((item) => [item.id, item]));
          notifications.forEach((item) => {
            if (!merged.has(item.id)) merged.set(item.id, item);
          });
          return [...merged.values()];
        });
        setHasMore(pages.at(-1)?.data.hasMore ?? false);
        loadedPages.current = lastPage;
      } catch {
        if (pending.current === arrivals) {
          if (replace) setIsError(true);
          else setIsPageError(true);
        }
      } finally {
        if (pending.current === arrivals) {
          pending.current = null;
          setIsLoading(false);
          setIsLoadingMore(false);
        }
      }
    },
    [apiClient],
  );

  const reload = useCallback(() => fetchPage(1, Math.max(1, loadedPages.current)), [fetchPage]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const loadMore = () => {
    if (hasMore && !pending.current) void fetchPage(loadedPages.current + 1);
  };

  const onNotification = (event: NotificationSSEEvent) => {
    if (knownIds.current.has(event.auditLogId)) return false;
    knownIds.current.add(event.auditLogId);
    const item: NotificationItem = {
      id: event.auditLogId,
      eventType: event.eventType,
      title: event.title,
      body: event.body,
      category: event.category,
      details: event.details,
      createdAt: event.createdAt,
      readAt: null,
    };
    pending.current?.unshift(item);
    setItems((prev) => [item, ...prev]);
    return true;
  };

  const markReadLocally = (id: string) => {
    setItems((prev) => applyMarkRead(prev, id));
  };

  return {
    items, hasMore, isLoading, isLoadingMore, isError, isPageError,
    loadMore, reload, onNotification, markReadLocally,
  };
}
