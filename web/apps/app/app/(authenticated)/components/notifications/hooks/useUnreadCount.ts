"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useApiClient } from "@/hooks/useApiClient";

export function useUnreadCount() {
  const [count, setCount] = useState(0);
  const [isLoading, setIsLoading] = useState(true);
  const [isError, setIsError] = useState(false);
  const request = useRef(0);
  const { apiClient } = useApiClient();

  const refresh = useCallback(async () => {
    const id = ++request.current;
    try {
      const res = await apiClient.get<{ count: number }>("/notifications/unread-count");
      if (id !== request.current) return;
      setCount(res.data.count);
      setIsError(false);
    } catch {
      if (id === request.current) setIsError(true);
    } finally {
      if (id === request.current) setIsLoading(false);
    }
  }, [apiClient]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return { count, isLoading, isError, refresh };
}
