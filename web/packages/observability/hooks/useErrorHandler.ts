/**
 * @fileoverview useErrorHandler Hook
 *
 * A React hook for manual error reporting with context.
 * Provides a simple API for capturing errors from components.
 */

'use client';

import { useCallback, useMemo } from 'react';
import {
  captureError,
  ERROR_CATEGORIES,
  type CaptureErrorOptions,
  type ErrorCategory,
} from '../error';
import { addCustomBreadcrumb } from '../client';

/**
 * Options for the useErrorHandler hook
 */
export interface UseErrorHandlerOptions {
  /** Default error category for all errors */
  defaultCategory?: ErrorCategory;
  /** Default tags to apply to all errors */
  defaultTags?: Record<string, string>;
  /** Component name for error source */
  componentName?: string;
  /** Whether to rethrow errors after capturing */
  rethrow?: boolean;
}

/**
 * Return type for useErrorHandler hook
 */
export interface UseErrorHandlerReturn {
  /** Capture an error with optional overrides */
  captureError: (error: unknown, options?: CaptureErrorOptions) => string;
  /** Capture an API error */
  captureApiError: (error: unknown, endpoint?: string, method?: string) => string;
  /** Capture a validation error */
  captureValidationError: (error: unknown, field?: string) => string;
  /** Wrap an async function with error handling */
  wrapAsync: <T>(fn: () => Promise<T>, options?: CaptureErrorOptions) => Promise<T>;
  /** Create an error boundary recovery function */
  handleRecovery: (error: unknown) => void;
}

/**
 * Hook for manual error reporting with context
 *
 * @param options - Configuration options
 * @returns Error handling utilities
 *
 * @example
 * ```tsx
 * const { captureError, wrapAsync } = useErrorHandler({
 *   componentName: 'UserProfile',
 *   defaultCategory: 'component_error',
 * });
 *
 * // Manual error capture
 * try {
 *   await fetchUser();
 * } catch (error) {
 *   captureError(error, { context: { userId } });
 * }
 *
 * // Wrap async function
 * const data = await wrapAsync(() => fetchData());
 * ```
 */
export const useErrorHandler = (
  options: UseErrorHandlerOptions = {}
): UseErrorHandlerReturn => {
  const {
    defaultCategory = ERROR_CATEGORIES.COMPONENT,
    defaultTags = {},
    componentName,
    rethrow = false,
  } = options;

  const handleCaptureError = useCallback(
    (error: unknown, overrideOptions: CaptureErrorOptions = {}): string => {
      const message = captureError(error, {
        category: defaultCategory,
        tags: { ...defaultTags, ...overrideOptions.tags },
        source: componentName,
        ...overrideOptions,
      });

      if (rethrow && error instanceof Error) {
        throw error;
      }

      return message;
    },
    [defaultCategory, defaultTags, componentName, rethrow]
  );

  const handleCaptureApiError = useCallback(
    (error: unknown, endpoint?: string, method?: string): string => {
      return handleCaptureError(error, {
        category: ERROR_CATEGORIES.API,
        context: { endpoint, method },
        tags: endpoint ? { api_endpoint: endpoint } : undefined,
      });
    },
    [handleCaptureError]
  );

  const handleCaptureValidationError = useCallback(
    (error: unknown, field?: string): string => {
      return handleCaptureError(error, {
        category: ERROR_CATEGORIES.VALIDATION,
        context: { field },
        tags: field ? { validation_field: field } : undefined,
      });
    },
    [handleCaptureError]
  );

  /**
   * Wrap an async function with error handling.
   * Note: This function always rethrows errors after capturing them,
   * regardless of the hook's `rethrow` option. This ensures errors
   * propagate up the call stack for proper handling.
   */
  const wrapAsync = useCallback(
    async <T>(
      fn: () => Promise<T>,
      overrideOptions: CaptureErrorOptions = {}
    ): Promise<T> => {
      try {
        return await fn();
      } catch (error) {
        // Note: We always rethrow here since wrapAsync is meant to be used
        // in async contexts where the caller expects errors to propagate.
        // The rethrow option only applies to handleCaptureError.
        captureError(error, {
          category: defaultCategory,
          tags: { ...defaultTags, ...overrideOptions.tags },
          source: componentName,
          ...overrideOptions,
        });
        throw error;
      }
    },
    [defaultCategory, defaultTags, componentName]
  );

  const handleRecovery = useCallback(
    (error: unknown): void => {
      // Add recovery breadcrumb
      addCustomBreadcrumb(
        'Error recovery attempted',
        'error_recovery',
        {
          error_message: error instanceof Error ? error.message : String(error),
          component: componentName,
        },
        'info'
      );
    },
    [componentName]
  );

  return useMemo(
    () => ({
      captureError: handleCaptureError,
      captureApiError: handleCaptureApiError,
      captureValidationError: handleCaptureValidationError,
      wrapAsync,
      handleRecovery,
    }),
    [
      handleCaptureError,
      handleCaptureApiError,
      handleCaptureValidationError,
      wrapAsync,
      handleRecovery,
    ]
  );
};
