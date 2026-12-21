/**
 * @fileoverview API Error Tracking Utilities for TexAu V3
 *
 * Provides utilities for capturing API errors with full context including
 * request/response data, timing information, and correlation with user actions.
 */

import {
  captureException,
  addBreadcrumb,
  setContext,
  startSpan,
} from '@sentry/nextjs';
import { isSentryEnabled } from './keys';

/**
 * HTTP methods
 */
export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH' | 'OPTIONS' | 'HEAD';

/**
 * API request context for error tracking
 */
export interface ApiRequestContext {
  /** API endpoint (relative or absolute URL) */
  endpoint: string;
  /** HTTP method */
  method: HttpMethod;
  /** Request headers (will be sanitized) */
  headers?: Record<string, string>;
  /** Request body (will be sanitized) */
  body?: unknown;
  /** Query parameters */
  params?: Record<string, string | number | boolean>;
  /** Request start timestamp */
  startTime?: number;
}

/**
 * API response context for error tracking
 */
export interface ApiResponseContext {
  /** HTTP status code */
  statusCode?: number;
  /** Response headers */
  headers?: Record<string, string>;
  /** Response body (will be sanitized) */
  body?: unknown;
  /** Response time in milliseconds */
  durationMs?: number;
}

/**
 * Options for capturing API errors
 */
export interface CaptureApiErrorOptions {
  /** Request context */
  request: ApiRequestContext;
  /** Response context (if available) */
  response?: ApiResponseContext;
  /** Additional tags */
  tags?: Record<string, string>;
  /** Custom fingerprint for error grouping */
  fingerprint?: string[];
  /** User-friendly error message */
  userMessage?: string;
}

/**
 * Sensitive headers to redact
 */
const SENSITIVE_HEADERS = [
  'authorization',
  'x-api-key',
  'api-key',
  'x-auth-token',
  'cookie',
  'set-cookie',
];

/**
 * Sensitive body fields to redact
 */
const SENSITIVE_BODY_FIELDS = [
  'password',
  'token',
  'secret',
  'apiKey',
  'api_key',
  'accessToken',
  'access_token',
  'refreshToken',
  'refresh_token',
  'credit_card',
  'creditCard',
  'cvv',
  'ssn',
];

/**
 * Sanitize headers by redacting sensitive values
 */
const sanitizeHeaders = (headers?: Record<string, string>): Record<string, string> | undefined => {
  if (!headers) return undefined;

  const sanitized: Record<string, string> = {};
  for (const [key, value] of Object.entries(headers)) {
    if (SENSITIVE_HEADERS.includes(key.toLowerCase())) {
      sanitized[key] = '[REDACTED]';
    } else {
      sanitized[key] = value;
    }
  }
  return sanitized;
};

/**
 * Sanitize body by redacting sensitive fields
 */
const sanitizeBody = (body: unknown): unknown => {
  if (body === null || body === undefined) return body;

  if (typeof body === 'string') {
    // Try to parse JSON
    try {
      const parsed = JSON.parse(body);
      return sanitizeBody(parsed);
    } catch {
      // If it looks like a long token, redact it
      if (body.length > 100 && /^[a-z0-9+/=_-]+$/i.test(body)) {
        return '[REDACTED_TOKEN]';
      }
      return body;
    }
  }

  if (Array.isArray(body)) {
    if (body.length <= 10) {
      return body.map(sanitizeBody);
    }
    // Limit array size and indicate truncation
    const limited = body.slice(0, 10).map(sanitizeBody);
    const remaining = body.length - 10;
    limited.push(`[...truncated ${remaining} more items]`);
    return limited;
  }

  if (typeof body === 'object') {
    const sanitized: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(body as Record<string, unknown>)) {
      const lowerKey = key.toLowerCase();
      if (SENSITIVE_BODY_FIELDS.some((field) => lowerKey.includes(field.toLowerCase()))) {
        sanitized[key] = '[REDACTED]';
      } else if (typeof value === 'object' && value !== null) {
        sanitized[key] = sanitizeBody(value);
      } else {
        sanitized[key] = value;
      }
    }
    return sanitized;
  }

  return body;
};

/**
 * Extract error message from various error formats
 */
const extractErrorMessage = (error: unknown): string => {
  if (error instanceof Error) {
    return error.message;
  }

  if (typeof error === 'object' && error !== null) {
    const errorObj = error as Record<string, unknown>;
    if (typeof errorObj.message === 'string') {
      return errorObj.message;
    }
    if (typeof errorObj.error === 'string') {
      return errorObj.error;
    }
    if (typeof errorObj.msg === 'string') {
      return errorObj.msg;
    }
  }

  if (typeof error === 'string') {
    return error;
  }

  return 'Unknown API error';
};

/**
 * Classify error by status code
 */
const classifyError = (statusCode?: number): string => {
  if (!statusCode) return 'network_error';
  if (statusCode >= 500) return 'server_error';
  if (statusCode === 429) return 'rate_limit';
  if (statusCode === 401) return 'unauthorized';
  if (statusCode === 403) return 'forbidden';
  if (statusCode === 404) return 'not_found';
  if (statusCode >= 400) return 'client_error';
  return 'unknown';
};

/**
 * Capture an API error with full context
 *
 * @param error - The error object
 * @param options - API error context options
 *
 * @example
 * ```ts
 * try {
 *   const response = await fetch('/api/users');
 *   if (!response.ok) {
 *     throw new Error(`HTTP ${response.status}`);
 *   }
 * } catch (error) {
 *   captureApiErrorWithContext(error, {
 *     request: {
 *       endpoint: '/api/users',
 *       method: 'GET',
 *       startTime: performance.now(),
 *     },
 *     response: {
 *       statusCode: response.status,
 *       durationMs: performance.now() - startTime,
 *     },
 *   });
 * }
 * ```
 */
export const captureApiErrorWithContext = (
  error: unknown,
  options: CaptureApiErrorOptions
): void => {
  if (!isSentryEnabled()) {
    return;
  }

  const { request, response, tags = {}, fingerprint, userMessage } = options;
  const errorMessage = extractErrorMessage(error);
  const errorClassification = classifyError(response?.statusCode);

  // Add breadcrumb for the failed API call
  addBreadcrumb({
    category: 'api.error',
    message: `API Error: ${request.method} ${request.endpoint}`,
    level: 'error',
    data: {
      endpoint: request.endpoint,
      method: request.method,
      statusCode: response?.statusCode,
      durationMs: response?.durationMs,
      errorType: errorClassification,
    },
  });

  // Set API context
  setContext('api_request', {
    endpoint: request.endpoint,
    method: request.method,
    headers: sanitizeHeaders(request.headers),
    body: sanitizeBody(request.body),
    params: request.params,
  });

  if (response) {
    setContext('api_response', {
      statusCode: response.statusCode,
      headers: sanitizeHeaders(response.headers),
      body: sanitizeBody(response.body),
      durationMs: response.durationMs,
    });
  }

  // Capture the exception, preserving original error as cause for non-Error objects
  captureException(
    error instanceof Error ? error : new Error(errorMessage, { cause: error as unknown }),
    {
    tags: {
      error_category: 'api_error',
      error_type: errorClassification,
      api_endpoint: request.endpoint,
      api_method: request.method,
      http_status: response?.statusCode?.toString() || 'unknown',
      ...tags,
    },
    fingerprint: fingerprint || [
      '{{ default }}',
      request.method,
      request.endpoint,
      errorClassification,
    ],
    extra: {
      userMessage,
    },
  });
};

/**
 * Create a fetch wrapper with Sentry instrumentation
 *
 * @param baseFetch - The base fetch function to wrap
 * @returns Instrumented fetch function
 *
 * @example
 * ```ts
 * const instrumentedFetch = createInstrumentedFetch(fetch);
 *
 * // Use like regular fetch, but with automatic error tracking
 * const response = await instrumentedFetch('/api/users', {
 *   method: 'POST',
 *   body: JSON.stringify({ name: 'John' }),
 * });
 * ```
 */
export const createInstrumentedFetch = (
  baseFetch: typeof fetch = fetch
): typeof fetch => {
  return async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    if (!isSentryEnabled()) {
      return baseFetch(input, init);
    }

    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
    const method = (init?.method || 'GET').toUpperCase() as HttpMethod;
    const startTime = performance.now();

    return startSpan(
      {
        name: `${method} ${url}`,
        op: 'http.client',
        attributes: {
          'http.method': method,
          'http.url': url,
        },
      },
      async () => {
        try {
          const response = await baseFetch(input, init);
          const duration = performance.now() - startTime;

          // Add breadcrumb for successful requests
          addBreadcrumb({
            category: 'api.request',
            message: `${method} ${url}`,
            level: response.ok ? 'info' : 'warning',
            data: {
              method,
              url,
              statusCode: response.status,
              durationMs: Math.round(duration),
            },
          });

          // Capture error for non-2xx responses
          if (!response.ok) {
            // Clone response to read body without consuming it
            const clonedResponse = response.clone();
            let responseBody: unknown;
            try {
              responseBody = await clonedResponse.json();
            } catch {
              try {
                responseBody = await clonedResponse.text();
              } catch {
                responseBody = null;
              }
            }

            captureApiErrorWithContext(new Error(`HTTP ${response.status}: ${response.statusText}`), {
              request: {
                endpoint: url,
                method,
                body: init?.body,
                startTime,
              },
              response: {
                statusCode: response.status,
                body: responseBody,
                durationMs: duration,
              },
            });
          }

          return response;
        } catch (error) {
          const duration = performance.now() - startTime;

          // Capture network/fetch errors
          captureApiErrorWithContext(error, {
            request: {
              endpoint: url,
              method,
              body: init?.body,
              startTime,
            },
            response: {
              durationMs: duration,
            },
          });

          throw error;
        }
      }
    );
  };
};

/**
 * Track API performance metrics
 *
 * @param endpoint - API endpoint
 * @param method - HTTP method
 * @param durationMs - Request duration in milliseconds
 * @param statusCode - HTTP status code
 */
export const trackApiPerformance = (
  endpoint: string,
  method: HttpMethod,
  durationMs: number,
  statusCode: number
): void => {
  if (!isSentryEnabled()) {
    return;
  }

  // Add performance breadcrumb
  addBreadcrumb({
    category: 'api.performance',
    message: `${method} ${endpoint}: ${durationMs}ms`,
    level: durationMs > 3000 ? 'warning' : 'info',
    data: {
      endpoint,
      method,
      durationMs,
      statusCode,
      slow: durationMs > 3000,
    },
  });

  // Set performance context for slow requests
  if (durationMs > 3000) {
    setContext('slow_api_request', {
      endpoint,
      method,
      durationMs,
      statusCode,
    });
  }
};
