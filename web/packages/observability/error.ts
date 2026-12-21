/**
 * @fileoverview Error handling utilities for TexAu V3
 *
 * Provides standardized error parsing, reporting, and categorization
 * for consistent error handling across the application.
 */

import { captureException, addBreadcrumb } from '@sentry/nextjs';
import { log } from './log';
import { isSentryEnabled } from './keys';

/**
 * Custom tag keys used throughout the application
 */
const ERROR_TAG_KEYS = {
  ERROR_CATEGORY: 'error_category',
} as const;

/**
 * Error categories for better error grouping and filtering
 */
export const ERROR_CATEGORIES = {
  API: 'api_error',
  AUTH: 'auth_error',
  VALIDATION: 'validation_error',
  NETWORK: 'network_error',
  STATE: 'state_error',
  COMPONENT: 'component_error',
  FILE_UPLOAD: 'file_upload_error',
  WEBSOCKET: 'websocket_error',
  WORKFLOW: 'workflow_error',
  TABLE: 'table_error',
  UNKNOWN: 'unknown_error',
} as const;

export type ErrorCategory = (typeof ERROR_CATEGORIES)[keyof typeof ERROR_CATEGORIES];

/**
 * Options for error capture
 */
export interface CaptureErrorOptions {
  /** Error category for grouping */
  category?: ErrorCategory;
  /** Additional tags for filtering */
  tags?: Record<string, string>;
  /** Extra context to attach to the error */
  context?: Record<string, unknown>;
  /** User-friendly message to display */
  userMessage?: string;
  /** Severity level */
  level?: 'fatal' | 'error' | 'warning' | 'info' | 'debug';
  /** Component or function name where error occurred */
  source?: string;
  /** Skip Sentry reporting (log only) */
  skipSentry?: boolean;
}

/**
 * Parse an unknown error into a user-friendly message
 *
 * @param error - The error to parse
 * @returns User-friendly error message
 */
export const parseError = (error: unknown): string => {
  let message = 'An error occurred';

  if (error instanceof Error) {
    message = error.message;
  } else if (error && typeof error === 'object' && 'message' in error) {
    message = error.message as string;
  } else if (typeof error === 'string') {
    message = error;
  } else {
    message = String(error);
  }

  return message;
};

/**
 * Capture and report an error with full context
 *
 * @param error - The error to capture
 * @param options - Capture options
 * @returns The parsed error message
 */
export const captureError = (
  error: unknown,
  options: CaptureErrorOptions = {}
): string => {
  const {
    category = ERROR_CATEGORIES.UNKNOWN,
    tags = {},
    context = {},
    userMessage,
    level = 'error',
    source,
    skipSentry = false,
  } = options;

  const message = parseError(error);

  // Log the error
  log.error(`[${category}]${source ? ` ${source}:` : ''} ${message}`);

  // Report to Sentry if enabled and not skipped
  if (isSentryEnabled() && !skipSentry) {
    try {
      // Add breadcrumb for context
      addBreadcrumb({
        category: 'error',
        message: `Error captured: ${message}`,
        level: level === 'fatal' ? 'error' : level,
        data: {
          category,
          source,
        },
      });

      // Capture the exception with context
      captureException(error, {
        level,
        tags: {
          [ERROR_TAG_KEYS.ERROR_CATEGORY]: category,
          ...tags,
        },
        contexts: {
          error_details: {
            category,
            source,
            user_message: userMessage || message,
            ...context,
          },
        },
      });
    } catch (captureErr) {
      // Fail silently - don't let error reporting cause more errors
      // biome-ignore lint/suspicious/noConsole: Emergency fallback
      console.error('Error reporting to Sentry:', captureErr);
    }
  }

  return userMessage || message;
};

/**
 * Create an error handler for specific categories
 * Useful for creating specialized error handlers
 *
 * @param category - The error category
 * @param defaultTags - Default tags to apply
 * @returns Error handler function
 */
export const createErrorHandler = (
  category: ErrorCategory,
  defaultTags: Record<string, string> = {}
) => {
  return (error: unknown, options: Omit<CaptureErrorOptions, 'category'> = {}) => {
    return captureError(error, {
      ...options,
      category,
      tags: { ...defaultTags, ...options.tags },
    });
  };
};

// Pre-built error handlers for common categories
export const captureApiError = createErrorHandler(ERROR_CATEGORIES.API);
export const captureAuthError = createErrorHandler(ERROR_CATEGORIES.AUTH);
export const captureValidationError = createErrorHandler(ERROR_CATEGORIES.VALIDATION);
export const captureNetworkError = createErrorHandler(ERROR_CATEGORIES.NETWORK);
export const captureStateError = createErrorHandler(ERROR_CATEGORIES.STATE);
export const captureComponentError = createErrorHandler(ERROR_CATEGORIES.COMPONENT);
export const captureWorkflowError = createErrorHandler(ERROR_CATEGORIES.WORKFLOW);
export const captureTableError = createErrorHandler(ERROR_CATEGORIES.TABLE);

/**
 * Higher-order function to wrap async functions with error handling
 *
 * @param fn - Async function to wrap
 * @param options - Error capture options
 * @returns Wrapped function that catches and reports errors
 */
export const withErrorHandling = <T extends (...args: unknown[]) => Promise<unknown>>(
  fn: T,
  options: CaptureErrorOptions = {}
) => {
  return async (...args: Parameters<T>): Promise<Awaited<ReturnType<T>>> => {
    try {
      return (await fn(...args)) as Awaited<ReturnType<T>>;
    } catch (error) {
      captureError(error, options);
      throw error;
    }
  };
};

/**
 * Assert condition and throw error if false
 *
 * @param condition - Condition to check
 * @param message - Error message if condition is false
 * @param options - Error capture options
 */
export const assertCondition = (
  condition: unknown,
  message: string,
  options: CaptureErrorOptions = {}
): asserts condition => {
  if (!condition) {
    const error = new Error(message);
    captureError(error, {
      ...options,
      category: options.category || ERROR_CATEGORIES.VALIDATION,
    });
    throw error;
  }
};
