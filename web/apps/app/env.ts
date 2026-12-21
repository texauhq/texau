import { keys as analytics } from '@repo/analytics/keys';
import { keys as auth } from '@repo/auth/keys';
import { keys as flags } from '@repo/feature-flags/keys';
import { keys as core } from '@repo/next-config/keys';
import { keys as notifications } from '@repo/notifications/keys';
import { keys as observability } from '@repo/observability/keys';
import { keys as security } from '@repo/security/keys';
import { createEnv } from '@t3-oss/env-nextjs';
import { z } from 'zod';

export const env = createEnv({
  extends: [
    auth(),
    analytics(),
    core(),
    flags(),
    notifications(),
    observability(),
    security(),
  ],
  server: {
    CHATWOOT_HMAC_SECRET: z.string().min(1).optional(),
    GOOGLE_SHEETS_WEBHOOK_URL: z.string().url().optional(),
    TEXAU_API_INTERNAL_URL: z.string().url().optional(),
  },
  client: {
    NEXT_PUBLIC_RICHAPI_URL: z.string().url().optional(),
    NEXT_PUBLIC_BILLING_API_URL: z.string().url().optional(),
    NEXT_PUBLIC_TEXAU_EDITION: z.enum(['hosted', 'oss']).optional(),
    // NEXT_PUBLIC_APP_URL is already required via @repo/next-config/keys.
    NEXT_PUBLIC_WEBHOOK_URL: z.string().url().optional(),
    NEXT_PUBLIC_ASSETS_URL: z.string().url().optional(),
    NEXT_PUBLIC_LEGACY_ASSETS_URL: z.string().url().optional(),
    NEXT_PUBLIC_SUPPORT_EMAIL: z.string().email().optional(),
    NEXT_PUBLIC_STORAGE_URL: z.string().url().optional(),
    NEXT_PUBLIC_TERMS_URL: z.string().url().optional(),
    NEXT_PUBLIC_PRIVACY_URL: z.string().url().optional(),
  },
  runtimeEnv: {
    CHATWOOT_HMAC_SECRET: process.env.CHATWOOT_HMAC_SECRET,
    GOOGLE_SHEETS_WEBHOOK_URL: process.env.GOOGLE_SHEETS_WEBHOOK_URL,
    TEXAU_API_INTERNAL_URL: process.env.TEXAU_API_INTERNAL_URL,
    NEXT_PUBLIC_RICHAPI_URL: process.env.NEXT_PUBLIC_RICHAPI_URL,
    NEXT_PUBLIC_BILLING_API_URL: process.env.NEXT_PUBLIC_BILLING_API_URL,
    NEXT_PUBLIC_TEXAU_EDITION: process.env.NEXT_PUBLIC_TEXAU_EDITION,
    NEXT_PUBLIC_WEBHOOK_URL: process.env.NEXT_PUBLIC_WEBHOOK_URL,
    NEXT_PUBLIC_ASSETS_URL: process.env.NEXT_PUBLIC_ASSETS_URL,
    NEXT_PUBLIC_LEGACY_ASSETS_URL: process.env.NEXT_PUBLIC_LEGACY_ASSETS_URL,
    NEXT_PUBLIC_SUPPORT_EMAIL: process.env.NEXT_PUBLIC_SUPPORT_EMAIL,
    NEXT_PUBLIC_STORAGE_URL: process.env.NEXT_PUBLIC_STORAGE_URL,
    NEXT_PUBLIC_TERMS_URL: process.env.NEXT_PUBLIC_TERMS_URL,
    NEXT_PUBLIC_PRIVACY_URL: process.env.NEXT_PUBLIC_PRIVACY_URL,
  },
});
