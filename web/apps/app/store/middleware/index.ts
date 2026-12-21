import { Middleware } from "@reduxjs/toolkit";
import { RootState } from "../types";

// Retry middleware
export const retryMiddleware: Middleware<{}, RootState> = (store) => (next) => (action) => {
  // Handle retry logic for failed API calls
  if (
    action &&
    typeof action === "object" &&
    "type" in action &&
    typeof action.type === "string" &&
    action.type.endsWith("/rejected")
  ) {
    const state = store.getState();
    const endpoint = (action as any).meta?.arg?.endpoint || action.type;

    if (state.api[endpoint]?.retryCount < 3) {
      // Retry the action after a delay
      setTimeout(() => {
        store.dispatch({
          ...(action as any),
          meta: {
            ...(action as any).meta,
            retryCount: ((action as any).meta?.retryCount || 0) + 1,
          },
        });
      }, 1000 * Math.pow(2, state.api[endpoint]?.retryCount || 0)); // Exponential backoff
    }
  }

  return next(action);
};

// Combine all middleware
export const rootMiddleware = [retryMiddleware];
