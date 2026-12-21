"use client";

import React, { createContext, useContext, useEffect, useMemo, useRef } from "react";
import { useCredits, type UseCreditsReturn } from "@/hooks/useCredits";

const CreditsContext = createContext<UseCreditsReturn | null>(null);

export function CreditsProvider({ children }: { children: React.ReactNode }) {
  const creditsState = useCredits();

  const refetchRef = useRef(creditsState.refetch);
  useEffect(() => {
    refetchRef.current = creditsState.refetch;
  }, [creditsState.refetch]);

  // Refresh policy: refetch when the tab becomes visible again, debounced so
  // rapid tab-switching doesn't spam the API. Users can also click the credits
  // widget to force a fresh fetch on demand.
  useEffect(() => {
    const MIN_REFETCH_INTERVAL_MS = 10_000;
    let lastRefetchAt = 0;

    const onVisibilityChange = () => {
      if (document.visibilityState !== "visible") return;
      const now = Date.now();
      if (now - lastRefetchAt < MIN_REFETCH_INTERVAL_MS) return;
      lastRefetchAt = now;
      void refetchRef.current();
    };

    document.addEventListener("visibilitychange", onVisibilityChange);

    return () => {
      document.removeEventListener("visibilitychange", onVisibilityChange);
    };
  }, []);

  const value = useMemo(() => creditsState, [creditsState]);

  return <CreditsContext.Provider value={value}>{children}</CreditsContext.Provider>;
}

export function useCreditsContext(): UseCreditsReturn {
  const ctx = useContext(CreditsContext);
  if (!ctx) {
    throw new Error("useCreditsContext must be used within a CreditsProvider");
  }
  return ctx;
}

