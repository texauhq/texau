/**
 * @fileoverview Sentry Client Configuration for TexAu V3
 *
 * This file configures the initialization of Sentry on the client (browser).
 * The config is used whenever users load a page in their browser.
 *
 * Features:
 * - Error tracking with rich context
 * - Performance monitoring with Core Web Vitals
 * - Session replay with privacy controls
 * - User interaction tracking (breadcrumbs)
 * - Rage click and dead click detection
 *
 * @see https://docs.sentry.io/platforms/javascript/guides/nextjs/
 */

import {
  init,
  replayIntegration,
  browserTracingIntegration,
  feedbackIntegration,
  setUser,
  setTag,
  setContext,
  addBreadcrumb,
  captureException,
  captureMessage,
  startSpan,
  type BrowserClient,
  type Scope,
} from '@sentry/nextjs';
import { keys, getSentrySamplingRates, isSentryEnabled } from './keys';

/**
 * Custom tag keys used throughout the application
 */
export const SENTRY_TAG_KEYS = {
  TABLE_ID: 'table_id',
  WORKFLOW_ID: 'workflow_id',
  PROVIDER_NAME: 'provider_name',
  USER_TIER: 'user_tier',
  ORGANIZATION_ID: 'organization_id',
  WORKSPACE_ID: 'workspace_id',
  FEATURE_FLAG: 'feature_flag',
  PAGE_TYPE: 'page_type',
  ACTION_TYPE: 'action_type',
  API_ENDPOINT: 'api_endpoint',
  ERROR_CATEGORY: 'error_category',
} as const;

export type SentryTagKey = (typeof SENTRY_TAG_KEYS)[keyof typeof SENTRY_TAG_KEYS];

/**
 * User context structure for Sentry
 */
export interface SentryUserContext {
  id: string;
  email?: string;
  username?: string;
  organizationId?: string;
  workspaceId?: string;
  userTier?: 'free' | 'pro' | 'enterprise';
  role?: string;
}

/**
 * Application context structure
 */
export interface SentryAppContext {
  route?: string;
  pageType?: string;
  tableId?: string;
  workflowId?: string;
  providerId?: string;
  featureFlags?: Record<string, boolean | string>;
}

/**
 * PII fields to scrub from error data
 */
const PII_FIELDS_TO_SCRUB = [
  'password',
  'token',
  'apiKey',
  'api_key',
  'accessToken',
  'access_token',
  'refreshToken',
  'refresh_token',
  'secret',
  'authorization',
  'credit_card',
  'creditCard',
  'ssn',
  'social_security',
];

/**
 * Scrub PII from data objects before sending to Sentry
 */
const scrubPII = (data: unknown): unknown => {
  if (data === null || data === undefined) {
    return data;
  }

  if (typeof data === 'string') {
    // Scrub email-like patterns with word boundaries to avoid matching substrings in URLs or other tokens
    return data.replace(/\b[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}\b/g, '[EMAIL_REDACTED]');
  }

  if (Array.isArray(data)) {
    return data.map(scrubPII);
  }

  if (typeof data === 'object') {
    const scrubbed: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(data as Record<string, unknown>)) {
      const lowerKey = key.toLowerCase();
      if (PII_FIELDS_TO_SCRUB.some((field) => lowerKey.includes(field.toLowerCase()))) {
        scrubbed[key] = '[REDACTED]';
      } else {
        scrubbed[key] = scrubPII(value);
      }
    }
    return scrubbed;
  }

  return data;
};

/**
 * Initialize Sentry for client-side error tracking and performance monitoring
 *
 * @returns Sentry client instance or undefined if disabled
 */
export const initializeSentry = (): ReturnType<typeof init> => {
  const envKeys = keys();

  // Skip initialization if Sentry is disabled or no DSN
  if (!isSentryEnabled()) {
    return undefined;
  }

  const samplingRates = getSentrySamplingRates();
  const isDebugMode = envKeys.NEXT_PUBLIC_SENTRY_DEBUG === 'true';
  const environment = envKeys.NEXT_PUBLIC_SENTRY_ENVIRONMENT || 'development';
  const isProduction = environment === 'production';

  return init({
    dsn: envKeys.NEXT_PUBLIC_SENTRY_DSN,
    environment,
    release: envKeys.NEXT_PUBLIC_SENTRY_RELEASE,

    // Performance monitoring sample rate
    // Use dynamic sampling in production for cost optimization
    tracesSampleRate: samplingRates.traces,

    // Enable debug mode for development
    debug: isDebugMode,

    // Session replay configuration
    replaysOnErrorSampleRate: samplingRates.replaysOnError,
    replaysSessionSampleRate: samplingRates.replaysSession,

    // Integrations
    integrations: [
      // Browser tracing for performance monitoring
      browserTracingIntegration({
        // Capture interactions like clicks, form submissions
        enableInp: true,
      }),

      // Session replay with privacy controls
      replayIntegration({
        // Privacy: mask all text in production
        maskAllText: isProduction,
        // Privacy: block sensitive inputs
        maskAllInputs: true,
        // Block media (images, videos) to reduce bandwidth
        blockAllMedia: isProduction,
        // Network request/response bodies (be careful with PII)
        networkDetailAllowUrls: [
          // Allow your API domains for debugging - properly anchored to hostname
          /^https:\/\/api\.texau\.com\//,
          /^https:\/\/[a-z0-9-]+\.texau\.com\/api\//,
        ],
        // The create response carries a personal access token in plain text.
        // Never record bodies or headers of the token routes.
        networkDetailDenyUrls: [/\/api\/v1\/agent-tokens(?:[/?#]|$)/],
        // Capture console logs in replay
        networkCaptureBodies: !isProduction,
        // Mask specific CSS selectors (additional privacy)
        mask: [
          '[data-sentry-mask]',
          '[data-sensitive]',
          '.credit-card-input',
          '.password-input',
          '.api-key-display',
        ],
        // Block specific elements from being recorded
        block: [
          '[data-sentry-block]',
          '.modal-sensitive-content',
        ],
      }),

      // User feedback widget (optional, enable for production debugging)
      ...(isProduction
        ? [
            feedbackIntegration({
              colorScheme: 'system',
              showBranding: false,
              triggerLabel: 'Report an Issue',
              formTitle: 'Report an Issue',
              submitButtonLabel: 'Submit',
              messagePlaceholder: 'Describe what happened...',
              successMessageText: 'Thank you for your feedback!',
            }),
          ]
        : []),
    ],

    // Before sending hook - scrub PII and add context
    beforeSend(event, hint) {
      // Skip events in development unless debug is enabled
      if (!isProduction && !isDebugMode) {
        // Log to console in development instead
        // biome-ignore lint/suspicious/noConsole: Intentional logging for dev
        console.warn('[Sentry Dev]', hint?.originalException || event);
        return null;
      }

      // Scrub PII from event data
      if (event.extra) {
        event.extra = scrubPII(event.extra) as Record<string, unknown>;
      }

      // Scrub PII from breadcrumbs
      if (event.breadcrumbs) {
        event.breadcrumbs = event.breadcrumbs.map((breadcrumb) => ({
          ...breadcrumb,
          data: scrubPII(breadcrumb.data) as Record<string, unknown>,
        }));
      }

      // Add browser/device context
      if (typeof window !== 'undefined') {
        event.contexts = {
          ...event.contexts,
          browser_info: {
            viewport_width: window.innerWidth,
            viewport_height: window.innerHeight,
            screen_width: window.screen.width,
            screen_height: window.screen.height,
            device_pixel_ratio: window.devicePixelRatio,
            online: navigator.onLine,
            language: navigator.language,
            user_agent: navigator.userAgent,
          },
        };

        // Add connection info if available
        // Note: navigator.connection is a non-standard API (Network Information API)
        // primarily supported in Chromium browsers. Other browsers will skip this.
        const connection = (navigator as Navigator & { connection?: { effectiveType?: string; downlink?: number } }).connection;
        if (connection) {
          event.contexts.connection = {
            effective_type: connection.effectiveType,
            downlink: connection.downlink,
          };
        }
      }

      return event;
    },

    // Before sending breadcrumbs - filter and enhance
    beforeBreadcrumb(breadcrumb, hint) {
      // Filter out noisy breadcrumbs
      if (breadcrumb.category === 'console' && breadcrumb.level === 'debug') {
        return null;
      }

      // Enhance click breadcrumbs with more context
      if (breadcrumb.category === 'ui.click' && hint?.event) {
        const target = hint.event.target as HTMLElement;
        if (target) {
          breadcrumb.data = {
            ...breadcrumb.data,
            element_id: target.id,
            element_class: target.className,
            element_text: target.textContent?.slice(0, 100),
            element_tag: target.tagName,
            aria_label: target.getAttribute('aria-label'),
            data_testid: target.getAttribute('data-testid'),
          };
        }
      }

      // Scrub PII from breadcrumb data
      if (breadcrumb.data) {
        breadcrumb.data = scrubPII(breadcrumb.data) as Record<string, unknown>;
      }

      return breadcrumb;
    },

    // Ignore certain errors
    ignoreErrors: [
      // Browser extensions
      'top.GLOBALS',
      'originalCreateNotification',
      'canvas.contentDocument',
      'MyApp_RemoveAllHighlights',
      'http://tt.teletrax.net',
      'jigsaw is not defined',
      'ComboSearch is not defined',
      // Facebook borance
      'fb_xd_fragment',
      // ISP "optimizations"
      'bmi_SafeAddOnload',
      'EBCallBackMessageReceived',
      // ResizeObserver (usually harmless)
      'ResizeObserver loop limit exceeded',
      'ResizeObserver loop completed with undelivered notifications',
      // Network errors (usually transient)
      'Network request failed',
      'Failed to fetch',
      'Load failed',
      // Cancelled requests
      'AbortError',
      'The operation was aborted',
      // Safari specific
      "Can't find variable: _satellite",
      // Chrome extensions
      /^chrome-extension:\/\//,
      /^moz-extension:\/\//,
    ],

    // Don't track URLs from certain sources
    denyUrls: [
      // Chrome extensions
      /^chrome(-extension)?:\/\//,
      // Firefox extensions
      /^moz-extension:\/\//,
      // Safari extensions
      /^safari(-web)?-extension:\/\//,
      // Third-party scripts that might error
      /graph\.facebook\.com/i,
      /connect\.facebook\.net/i,
      /analytics\.google\.com/i,
      /googletagmanager\.com/i,
    ],

    // Capture errors from these domains
    allowUrls: [
      // Your domains - properly anchored to prevent hostname matching outside domain
      /^https?:\/\/([a-z0-9-]+\.)?texau\.com(\/|$)/,
      /^https?:\/\/localhost(:\d+)?(\/|$)/,
      /^https?:\/\/[a-z0-9-]+\.vercel\.app(\/|$)/,
    ],

    // Custom transport options
    transportOptions: {
      // Track when events are dropped by Sentry to aid debugging
      recordDroppedEvent: (reason: string, category: string, _event?: unknown) => {
        if (process.env.NODE_ENV === 'development') {
          // biome-ignore lint/suspicious/noConsole: Intentional dev logging for debugging dropped events
          console.warn('[Sentry] Dropped event', { reason, category });
        }
      },
    },
  });
};

// Re-export Sentry utilities for convenience
export {
  setUser,
  setTag,
  setContext,
  addBreadcrumb,
  captureException,
  captureMessage,
  startSpan,
};

/**
 * Set user context for Sentry (typically called after authentication)
 *
 * @param user - User context object
 */
export const setSentryUser = (user: SentryUserContext | null): void => {
  if (!isSentryEnabled()) {
    return;
  }

  if (user) {
    setUser({
      id: user.id,
      email: user.email,
      username: user.username,
    });

    // Set user-related tags
    if (user.organizationId) {
      setTag(SENTRY_TAG_KEYS.ORGANIZATION_ID, user.organizationId);
    }
    if (user.workspaceId) {
      setTag(SENTRY_TAG_KEYS.WORKSPACE_ID, user.workspaceId);
    }
    if (user.userTier) {
      setTag(SENTRY_TAG_KEYS.USER_TIER, user.userTier);
    }
  } else {
    // Clear user context on logout
    setUser(null);
  }
};

/**
 * Set application context for better error grouping
 *
 * @param context - Application context
 */
export const setSentryAppContext = (context: SentryAppContext): void => {
  if (!isSentryEnabled()) {
    return;
  }

  setContext('app', context as Record<string, unknown>);

  // Set tags for filtering
  if (context.tableId) {
    setTag(SENTRY_TAG_KEYS.TABLE_ID, context.tableId);
  }
  if (context.workflowId) {
    setTag(SENTRY_TAG_KEYS.WORKFLOW_ID, context.workflowId);
  }
  if (context.pageType) {
    setTag(SENTRY_TAG_KEYS.PAGE_TYPE, context.pageType);
  }
};

/**
 * Add a custom breadcrumb for user actions
 *
 * @param message - Breadcrumb message
 * @param category - Category for grouping
 * @param data - Additional data
 * @param level - Severity level
 */
export const addCustomBreadcrumb = (
  message: string,
  category: string,
  data?: Record<string, unknown>,
  level: 'debug' | 'info' | 'warning' | 'error' = 'info'
): void => {
  if (!isSentryEnabled()) {
    return;
  }

  addBreadcrumb({
    message,
    category,
    data: data ? (scrubPII(data) as Record<string, unknown>) : undefined,
    level,
    timestamp: Date.now() / 1000,
  });
};

/**
 * Capture an API error with full context
 *
 * @param error - The error object
 * @param endpoint - API endpoint that failed
 * @param method - HTTP method
 * @param statusCode - HTTP status code
 * @param requestData - Request body (will be scrubbed)
 * @param responseData - Response body (will be scrubbed)
 */
export const captureApiError = (
  error: Error,
  endpoint: string,
  method: string,
  statusCode?: number,
  requestData?: unknown,
  responseData?: unknown
): void => {
  if (!isSentryEnabled()) {
    return;
  }

  captureException(error, {
    tags: {
      [SENTRY_TAG_KEYS.API_ENDPOINT]: endpoint,
      [SENTRY_TAG_KEYS.ERROR_CATEGORY]: 'api_error',
    },
    contexts: {
      api_request: {
        endpoint,
        method,
        status_code: statusCode,
        request_data: scrubPII(requestData),
        response_data: scrubPII(responseData),
      },
    },
  });
};

/**
 * Start a performance span for custom operations
 *
 * @param name - Span name
 * @param op - Operation type
 * @param callback - Function to execute within the span
 * @returns Result of the callback
 */
export const measurePerformance = async <T>(
  name: string,
  op: string,
  callback: () => Promise<T>
): Promise<T> => {
  if (!isSentryEnabled()) {
    return callback();
  }

  return startSpan(
    {
      name,
      op,
    },
    callback
  );
};
