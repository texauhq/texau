import { log as logtail } from '@logtail/next';

// Hosted keeps today's expression. Oss uses logtail only when a token is set.
export const log =
  process.env.NEXT_PUBLIC_TEXAU_EDITION === 'oss'
    ? process.env.NODE_ENV === 'production' &&
      (process.env.NEXT_PUBLIC_BETTER_STACK_SOURCE_TOKEN ||
        process.env.BETTERSTACK_API_KEY)
      ? logtail
      : console
    : process.env.NODE_ENV === 'production'
      ? logtail
      : console;
