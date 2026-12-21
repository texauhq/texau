import { useCallback, useEffect, useRef, useState } from 'react';

export interface UsePollingOptions {
  /** Interval in milliseconds between polls (default: 2000ms) */
  interval?: number;
  /** Whether polling should start immediately (default: false) */
  immediate?: boolean;
  /** Maximum number of polling attempts (default: Infinity) */
  maxAttempts?: number;
  /** Callback to determine if polling should continue (default: always true) */
  shouldContinue?: (attempt: number) => boolean;
}

export interface UsePollingReturn {
  /** Start polling */
  start: () => void;
  /** Stop polling */
  stop: () => void;
  /** Whether polling is currently active */
  isPolling: boolean;
}

/**
 * Custom hook for polling with automatic cleanup and flexible control.
 * 
 * @param callback - Async function to execute on each poll. Should return a boolean or object with `shouldPoll` property.
 * @param options - Configuration options for polling behavior
 * @returns Object with start, stop functions and isPolling state
 * 
 * @example
 * ```tsx
 * const { start, stop, isPolling } = usePolling(async () => {
 *   const result = await fetchData();
 *   return result.shouldPoll; // Continue polling if true
 * }, { interval: 2000, maxAttempts: 10 });
 * ```
 */
export function usePolling(
  callback: (attempt: number) => Promise<boolean | { shouldPoll: boolean }>,
  options: UsePollingOptions = {}
): UsePollingReturn {
  const {
    interval = 2000,
    immediate = false,
    maxAttempts = Infinity,
    shouldContinue = () => true,
  } = options;

  const timeoutRef = useRef<NodeJS.Timeout | null>(null);
  const isPollingRef = useRef<boolean>(false);
  const [isPolling, setIsPolling] = useState<boolean>(false);
  const attemptRef = useRef<number>(0);
  const callbackRef = useRef(callback);

  // Keep callback ref up to date
  useEffect(() => {
    callbackRef.current = callback;
  }, [callback]);

  const stop = useCallback(() => {
    isPollingRef.current = false;
    setIsPolling(false);
    if (timeoutRef.current) {
      clearTimeout(timeoutRef.current);
      timeoutRef.current = null;
    }
  }, []);

  const start = useCallback(() => {
    if (isPollingRef.current) {
      return; // Already polling
    }

    isPollingRef.current = true;
    setIsPolling(true);
    attemptRef.current = 0;

    const poll = async () => {
      if (!isPollingRef.current) {
        return;
      }

      // Check if we should continue based on max attempts and custom condition
      if (attemptRef.current >= maxAttempts || !shouldContinue(attemptRef.current)) {
        stop();
        return;
      }

      attemptRef.current++;

      try {
        const result = await callbackRef.current(attemptRef.current);
        
        // Extract shouldPoll from result (can be boolean or object with shouldPoll property)
        const shouldPoll = typeof result === 'boolean' ? result : result.shouldPoll;

        if (shouldPoll && isPollingRef.current) {
          timeoutRef.current = setTimeout(poll, interval);
        } else {
          stop();
        }
      } catch (error) {
        console.error('Polling error:', error);
        // Continue polling on error if still active
        if (isPollingRef.current) {
          timeoutRef.current = setTimeout(poll, interval);
        }
      }
    };

    // Start polling immediately or on next tick
    if (immediate) {
      poll();
    } else {
      timeoutRef.current = setTimeout(poll, interval);
    }
  }, [interval, maxAttempts, shouldContinue, stop, immediate]);

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      stop();
    };
  }, [stop]);

  // Start immediately if requested
  useEffect(() => {
    if (immediate) {
      start();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []); // Only run once on mount

  return {
    start,
    stop,
    isPolling,
  };
}

