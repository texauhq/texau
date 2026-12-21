/**
 * @fileoverview Sentry Server & Edge Configuration for TexAu V3
 *
 * This file configures Sentry for server-side and edge runtime environments.
 * It is called from Next.js instrumentation hook.
 *
 * @see https://docs.sentry.io/platforms/javascript/guides/nextjs/manual-setup/
 */

import { init, setTag } from '@sentry/nextjs';
import { keys, isSentryEnabled, getSentrySamplingRates } from './keys';

/**
 * Type alias for Sentry event to improve readability
 */
type SentryEvent = Parameters<NonNullable<Parameters<typeof init>[0]['beforeSend']>>[0];

/**
 * Common Sentry options for server environments
 */
const getServerSentryOptions = () => {
  const envKeys = keys();
  const samplingRates = getSentrySamplingRates();

  return {
    dsn: envKeys.NEXT_PUBLIC_SENTRY_DSN,
    environment: envKeys.NEXT_PUBLIC_SENTRY_ENVIRONMENT || 'development',
    release: envKeys.NEXT_PUBLIC_SENTRY_RELEASE,

    // Performance monitoring
    tracesSampleRate: samplingRates.traces,

    // Debug mode (only enable in development)
    debug: envKeys.NEXT_PUBLIC_SENTRY_DEBUG === 'true',

    // Disable Sentry in development unless explicitly enabled
    enabled: isSentryEnabled(),

    // Before sending - add server context
    beforeSend(event: SentryEvent) {
      // Add runtime tag
      if (process.env.NEXT_RUNTIME) {
        event.tags = {
          ...event.tags,
          runtime: process.env.NEXT_RUNTIME,
        };
      }
      return event;
    },

    // Ignore common server errors that are not actionable
    ignoreErrors: [
      // Next.js navigation/redirect errors
      'NEXT_REDIRECT',
      'NEXT_NOT_FOUND',
      // Abort errors
      'AbortError',
      'The operation was aborted',
      // Network errors
      'ECONNREFUSED',
      'ETIMEDOUT',
      'ENOTFOUND',
    ],
  };
};

/**
 * Initialize Sentry for server-side environments (Node.js and Edge)
 *
 * This function is called from the Next.js instrumentation hook
 * and handles both Node.js and Edge runtime initialization.
 */
export const initializeSentry = () => {
  if (!isSentryEnabled()) {
    return;
  }

  const options = getServerSentryOptions();

  if (process.env.NEXT_RUNTIME === 'nodejs') {
    init({
      ...options,
      // Node.js specific options
      integrations: (integrations) => {
        // Filter out default integrations if needed
        return integrations;
      },
    });

    // Set runtime tag for filtering
    setTag('runtime', 'nodejs');
  }

  if (process.env.NEXT_RUNTIME === 'edge') {
    init({
      ...options,
      // Edge specific options (lighter weight)
      integrations: (integrations) => {
        // Edge runtime has limited integrations
        return integrations;
      },
    });

    // Set runtime tag for filtering
    setTag('runtime', 'edge');
  }
};
