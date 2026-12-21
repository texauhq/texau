/**
 * @fileoverview Sentry Redux Middleware
 *
 * Redux middleware that:
 * - Creates breadcrumbs for dispatched actions
 * - Captures state snapshots on errors
 * - Filters sensitive data from state
 */

import type { Middleware, AnyAction, Dispatch } from '@reduxjs/toolkit';
import { addBreadcrumb, setContext } from '@sentry/nextjs';
import { isSentryEnabled } from '../keys';

/**
 * Configuration options for Sentry Redux middleware
 */
export interface SentryMiddlewareOptions {
  /** 
   * Filter which actions should create breadcrumbs
   * @default () => true
   */
  actionFilter?: (action: AnyAction) => boolean;

  /**
   * Transform action before adding to breadcrumb (e.g., remove sensitive data)
   * @default Returns action type and payload keys
   */
  actionTransformer?: (action: AnyAction) => Record<string, unknown>;

  /**
   * Transform state before attaching to error context
   * @default Sanitizes common sensitive fields
   */
  stateTransformer?: (state: unknown) => unknown;

  /**
   * Maximum breadcrumbs to keep
   * @default 50
   */
  maxBreadcrumbs?: number;

  /**
   * Whether to capture state on error
   * @default true
   */
  captureStateOnError?: boolean;

  /**
   * State paths to exclude from capture (e.g., ['user.token', 'auth.credentials'])
   * @default Common sensitive paths
   */
  excludeStatePaths?: string[];

  /**
   * Whether to capture action payloads
   * @default true (with sanitization)
   */
  capturePayloads?: boolean;
}

/**
 * Default sensitive paths to exclude from state capture
 */
const DEFAULT_SENSITIVE_PATHS = [
  'auth.token',
  'auth.refreshToken',
  'auth.credentials',
  'user.token',
  'user.password',
  'user.apiKey',
  'session.token',
  'api.token',
];

/**
 * Default sensitive keys to redact from payloads
 */
const SENSITIVE_KEYS = [
  'password',
  'token',
  'secret',
  'apiKey',
  'api_key',
  'accessToken',
  'access_token',
  'refreshToken',
  'refresh_token',
  'authorization',
  'credentials',
  'credit_card',
  'creditCard',
  'ssn',
  'socialSecurity',
];

/**
 * Sanitize an object by redacting sensitive keys
 */
const sanitizeObject = (obj: unknown, depth = 0): unknown => {
  if (depth > 5) {
    return '[MAX_DEPTH_EXCEEDED]';
  }

  if (obj === null || obj === undefined) {
    return obj;
  }

  if (typeof obj === 'string') {
    // Redact strings that look like tokens/secrets (long base64-like strings)
    if (obj.length > 100 && /^[a-z0-9+/=_-]+$/i.test(obj)) {
      return '[REDACTED_TOKEN]';
    }
    return obj;
  }

  if (typeof obj !== 'object') {
    return obj;
  }

  if (Array.isArray(obj)) {
    if (obj.length > 10) {
      return `[Array(${obj.length})]`;
    }
    return obj.map((item) => sanitizeObject(item, depth + 1));
  }

  const sanitized: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(obj as Record<string, unknown>)) {
    const lowerKey = key.toLowerCase();
    if (SENSITIVE_KEYS.some((sk) => lowerKey.includes(sk.toLowerCase()))) {
      sanitized[key] = '[REDACTED]';
    } else if (typeof value === 'object' && value !== null) {
      sanitized[key] = sanitizeObject(value, depth + 1);
    } else {
      sanitized[key] = value;
    }
  }

  return sanitized;
};

/**
 * Safe deep clone that handles non-serializable values
 */
const safeClone = (obj: unknown): unknown => {
  // Use structuredClone if available (modern browsers/Node 17+)
  if (typeof structuredClone === 'function') {
    try {
      return structuredClone(obj);
    } catch {
      // Fall back to JSON clone if structuredClone fails
    }
  }

  // Fallback to JSON clone with error handling
  try {
    return JSON.parse(JSON.stringify(obj));
  } catch {
    // If JSON serialization fails, return a shallow summary
    // Note: This fallback loses nested object details. This is intentional
    // to handle non-serializable values (functions, symbols, circular refs)
    // gracefully. Check console warnings in development for debugging.
    if (process.env.NODE_ENV === 'development') {
      // biome-ignore lint/suspicious/noConsole: Intentional dev logging
      console.warn('[Sentry Redux] State contains non-serializable values, using shallow summary');
    }
    
    if (typeof obj !== 'object' || obj === null) {
      return obj;
    }
    
    const summary: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(obj as Record<string, unknown>)) {
      if (typeof value === 'function') {
        summary[key] = '[Function]';
      } else if (typeof value === 'symbol') {
        summary[key] = '[Symbol]';
      } else if (typeof value === 'object' && value !== null) {
        summary[key] = `[Object: ${value.constructor?.name || 'Object'}]`;
      } else {
        summary[key] = value;
      }
    }
    return summary;
  }
};

/**
 * Remove paths from an object
 */
const removeStatePaths = (
  state: unknown,
  paths: string[]
): unknown => {
  if (typeof state !== 'object' || state === null) {
    return state;
  }

  const cloned = safeClone(state);

  if (typeof cloned !== 'object' || cloned === null) {
    return cloned;
  }

  for (const path of paths) {
    // Skip empty paths
    if (!path || path.trim() === '') {
      continue;
    }
    
    const parts = path.split('.');
    let current: unknown = cloned;

    for (let i = 0; i < parts.length - 1; i++) {
      const part = parts[i];
      if (part && current && typeof current === 'object' && part in current) {
        current = (current as Record<string, unknown>)[part];
      } else {
        current = null;
        break;
      }
    }

    const lastPart = parts[parts.length - 1];
    if (current && typeof current === 'object' && lastPart && lastPart in current) {
      (current as Record<string, unknown>)[lastPart] = '[EXCLUDED]';
    }
  }

  return cloned;
};

/**
 * Default action transformer - extracts safe action info
 */
const defaultActionTransformer = (action: AnyAction): Record<string, unknown> => {
  const result: Record<string, unknown> = {
    type: action.type,
  };

  // Include payload keys but not values for tracking
  if (action.payload !== undefined) {
    if (typeof action.payload === 'object' && action.payload !== null) {
      result.payloadKeys = Object.keys(action.payload);
    } else {
      result.hasPayload = true;
    }
  }

  // Include meta if present
  if (action.meta !== undefined) {
    result.hasMeta = true;
  }

  // Include error if present
  if (action.error !== undefined) {
    result.isError = action.error;
  }

  return result;
};

/**
 * Create Sentry middleware for Redux
 *
 * @param options - Configuration options
 * @returns Redux middleware
 *
 * @example
 * ```ts
 * import { configureStore } from '@reduxjs/toolkit';
 * import { createSentryMiddleware } from '@repo/observability/middleware';
 *
 * const sentryMiddleware = createSentryMiddleware({
 *   excludeStatePaths: ['user.sensitiveData'],
 *   actionFilter: (action) => !action.type.startsWith('persist/'),
 * });
 *
 * const store = configureStore({
 *   reducer: rootReducer,
 *   middleware: (getDefaultMiddleware) =>
 *     getDefaultMiddleware().concat(sentryMiddleware),
 * });
 * ```
 */
export const createSentryMiddleware = <S = unknown>(
  options: SentryMiddlewareOptions = {}
): Middleware<object, S, Dispatch<AnyAction>> => {
  const {
    actionFilter = () => true,
    actionTransformer = defaultActionTransformer,
    stateTransformer = sanitizeObject,
    captureStateOnError = true,
    excludeStatePaths = DEFAULT_SENSITIVE_PATHS,
    capturePayloads = true,
  } = options;

  // Track recent actions for context
  const recentActions: Array<{ type: string; timestamp: number }> = [];
  const MAX_RECENT_ACTIONS = 10;

  const middleware: Middleware<object, S, Dispatch<AnyAction>> = (store) => (next) => (action) => {
    if (!isSentryEnabled()) {
      return next(action);
    }

    // Type guard for action
    const typedAction = action as AnyAction;
    const actionType = typedAction?.type || 'UNKNOWN_ACTION';

    // Track action for recent history
    recentActions.push({
      type: actionType,
      timestamp: Date.now(),
    });

    // Keep only recent actions
    while (recentActions.length > MAX_RECENT_ACTIONS) {
      recentActions.shift();
    }

    // Only process if action passes filter
    if (typedAction && actionFilter(typedAction)) {
      // Create breadcrumb for the action
      const breadcrumbData = actionTransformer(typedAction);

      // Optionally include sanitized payload
      if (capturePayloads && typedAction.payload !== undefined) {
        breadcrumbData.payload = sanitizeObject(typedAction.payload);
      }

      addBreadcrumb({
        category: 'redux.action',
        message: actionType,
        level: typedAction.error ? 'error' : 'info',
        data: breadcrumbData,
      });

      // If this is an error action, capture state context
      if (typedAction.error && captureStateOnError) {
        const state = store.getState();
        const sanitizedState = stateTransformer(
          removeStatePaths(state, excludeStatePaths)
        );

        setContext('redux', {
          recentActions: recentActions.map((a) => a.type),
          lastAction: actionType,
          stateSnapshot: sanitizedState,
        });
      }
    }

    // Execute the action
    try {
      return next(action);
    } catch (error) {
      // Capture state on error if enabled
      if (captureStateOnError) {
        const state = store.getState();
        const sanitizedState = stateTransformer(
          removeStatePaths(state, excludeStatePaths)
        );

        setContext('redux_error', {
          failedAction: actionType,
          recentActions: recentActions.map((a) => a.type),
          stateSnapshot: sanitizedState,
        });
      }

      throw error;
    }
  };

  return middleware;
};
