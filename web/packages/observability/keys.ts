import { createEnv } from '@t3-oss/env-nextjs';
import { z } from 'zod';

export const keys = () =>
  createEnv({
    server: {
      BETTERSTACK_API_KEY: z.string().optional(),
      BETTERSTACK_URL: z.string().url().optional(),

      // Added by Sentry Integration, Vercel Marketplace
      SENTRY_ORG: z.string().optional(),
      SENTRY_PROJECT: z.string().optional(),
      SENTRY_AUTH_TOKEN: z.string().optional(),
    },
    client: {
      // Added by Sentry Integration, Vercel Marketplace
      NEXT_PUBLIC_SENTRY_DSN: z.string().url().optional(),
      NEXT_PUBLIC_SENTRY_ENVIRONMENT: z.string().optional().default('development'),
      NEXT_PUBLIC_SENTRY_RELEASE: z.string().optional(),

      // Sampling rates (as strings for env vars, parsed to numbers)
      NEXT_PUBLIC_SENTRY_TRACES_SAMPLE_RATE: z.string().optional().default('0.1'),
      NEXT_PUBLIC_SENTRY_REPLAYS_SESSION_SAMPLE_RATE: z.string().optional().default('0.1'),
      NEXT_PUBLIC_SENTRY_REPLAYS_ON_ERROR_SAMPLE_RATE: z.string().optional().default('1.0'),

      // Feature toggles
      NEXT_PUBLIC_SENTRY_ENABLED: z.string().optional().default('true'),
      NEXT_PUBLIC_SENTRY_DEBUG: z.string().optional().default('false'),
    },
    runtimeEnv: {
      BETTERSTACK_API_KEY: process.env.BETTERSTACK_API_KEY,
      BETTERSTACK_URL: process.env.BETTERSTACK_URL,
      SENTRY_ORG: process.env.SENTRY_ORG,
      SENTRY_PROJECT: process.env.SENTRY_PROJECT,
      SENTRY_AUTH_TOKEN: process.env.SENTRY_AUTH_TOKEN,
      NEXT_PUBLIC_SENTRY_DSN: process.env.NEXT_PUBLIC_SENTRY_DSN,
      NEXT_PUBLIC_SENTRY_ENVIRONMENT: process.env.NEXT_PUBLIC_SENTRY_ENVIRONMENT,
      NEXT_PUBLIC_SENTRY_RELEASE: process.env.NEXT_PUBLIC_SENTRY_RELEASE,
      NEXT_PUBLIC_SENTRY_TRACES_SAMPLE_RATE: process.env.NEXT_PUBLIC_SENTRY_TRACES_SAMPLE_RATE,
      NEXT_PUBLIC_SENTRY_REPLAYS_SESSION_SAMPLE_RATE: process.env.NEXT_PUBLIC_SENTRY_REPLAYS_SESSION_SAMPLE_RATE,
      NEXT_PUBLIC_SENTRY_REPLAYS_ON_ERROR_SAMPLE_RATE: process.env.NEXT_PUBLIC_SENTRY_REPLAYS_ON_ERROR_SAMPLE_RATE,
      NEXT_PUBLIC_SENTRY_ENABLED: process.env.NEXT_PUBLIC_SENTRY_ENABLED,
      NEXT_PUBLIC_SENTRY_DEBUG: process.env.NEXT_PUBLIC_SENTRY_DEBUG,
    },
  });

/**
 * Helper to check if Sentry is enabled
 */
export const isSentryEnabled = (): boolean => {
  const envKeys = keys();
  return (
    envKeys.NEXT_PUBLIC_SENTRY_ENABLED === 'true' &&
    !!envKeys.NEXT_PUBLIC_SENTRY_DSN
  );
};

/**
 * Get parsed sampling rates with safe fallbacks
 */
export const getSentrySamplingRates = () => {
  const envKeys = keys();
  
  const parseRate = (value: string | undefined, defaultValue: number): number => {
    if (!value) return defaultValue;
    const parsed = Number.parseFloat(value);
    return Number.isNaN(parsed) ? defaultValue : Math.min(1, Math.max(0, parsed));
  };

  return {
    traces: parseRate(envKeys.NEXT_PUBLIC_SENTRY_TRACES_SAMPLE_RATE, 0.1),
    replaysSession: parseRate(envKeys.NEXT_PUBLIC_SENTRY_REPLAYS_SESSION_SAMPLE_RATE, 0.1),
    replaysOnError: parseRate(envKeys.NEXT_PUBLIC_SENTRY_REPLAYS_ON_ERROR_SAMPLE_RATE, 1.0),
  };
};
