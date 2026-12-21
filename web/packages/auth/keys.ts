import { createEnv } from '@t3-oss/env-nextjs';
import { z } from 'zod';

export const keys = () => {
  const oss = process.env.NEXT_PUBLIC_TEXAU_EDITION === 'oss';
  const hosted = <T extends z.ZodTypeAny>(schema: T) =>
    oss ? schema.optional() : schema;
  return createEnv({
    server: {
      CLERK_SECRET_KEY: hosted(z.string().startsWith('sk_')),
      CLERK_WEBHOOK_SECRET: z.string().startsWith('whsec_').optional(),
    },
    client: {
      NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY: hosted(z.string().startsWith('pk_')),
      NEXT_PUBLIC_CLERK_SIGN_IN_URL: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_CLERK_SIGN_UP_URL: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_CLERK_AFTER_SIGN_IN_URL: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_CLERK_AFTER_SIGN_UP_URL: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_PRIVACY_PATH: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_TERMS_PATH: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_HELP_PATH: hosted(z.string().startsWith('/')),
      NEXT_PUBLIC_DEFAULT_TEMPLATE_PREVIEW_IMAGE: hosted(z.string().url()),
      NEXT_PUBLIC_DEFAULT_TEMPLATE_VIDEO_URL: hosted(z.string().url()),
    },
    runtimeEnv: {
      CLERK_SECRET_KEY: process.env.CLERK_SECRET_KEY,
      CLERK_WEBHOOK_SECRET: process.env.CLERK_WEBHOOK_SECRET,
      NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY:
        process.env.NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY,
      NEXT_PUBLIC_CLERK_SIGN_IN_URL: process.env.NEXT_PUBLIC_CLERK_SIGN_IN_URL,
      NEXT_PUBLIC_CLERK_SIGN_UP_URL: process.env.NEXT_PUBLIC_CLERK_SIGN_UP_URL,
      NEXT_PUBLIC_CLERK_AFTER_SIGN_IN_URL:
        process.env.NEXT_PUBLIC_CLERK_AFTER_SIGN_IN_URL,
      NEXT_PUBLIC_CLERK_AFTER_SIGN_UP_URL:
        process.env.NEXT_PUBLIC_CLERK_AFTER_SIGN_UP_URL,
      NEXT_PUBLIC_PRIVACY_PATH: process.env.NEXT_PUBLIC_PRIVACY_PATH,
      NEXT_PUBLIC_TERMS_PATH: process.env.NEXT_PUBLIC_TERMS_PATH,
      NEXT_PUBLIC_HELP_PATH: process.env.NEXT_PUBLIC_HELP_PATH,
      NEXT_PUBLIC_DEFAULT_TEMPLATE_PREVIEW_IMAGE: process.env.NEXT_PUBLIC_DEFAULT_TEMPLATE_PREVIEW_IMAGE,
      NEXT_PUBLIC_DEFAULT_TEMPLATE_VIDEO_URL: process.env.NEXT_PUBLIC_DEFAULT_TEMPLATE_VIDEO_URL,
    },
  });
};
