import type { Edition } from './edition';

// Moved from next.config.ts. Hosted adds the API, billing, rich API and Clerk
// origins taken from the environment. Oss starts from the same list, drops the
// hosted-only vendors, then adds the caller's origins.
const baseDirectives = [
  "default-src 'self'",
  // Clerk loads its JS bundle from the FAPI URL (encoded in the publishable key).
  // *.clerk.com covers shared infrastructure; *.clerk.accounts.com / *.clerk.accounts.dev
  // cover Clerk's multi-tenant FAPI domains used in production and development respectively.
  "script-src 'self' 'unsafe-inline' 'unsafe-eval' *.clerk.com *.clerk.accounts.com *.clerk.accounts.dev app.chatwoot.com www.googletagmanager.com challenges.cloudflare.com vercel.live *.vercel-scripts.com",
  "style-src 'self' 'unsafe-inline'",
  // lh3.googleusercontent.com: Google OAuth profile pictures
  // avatars.githubusercontent.com: GitHub profile pictures
  // pbs.twimg.com / abs.twimg.com: Twitter/X profile pictures
  // platform-lookaside.fbsbx.com: Facebook profile pictures
  // media.licdn.com: LinkedIn profile pictures
  "img-src 'self' data: blob: img.clerk.com cdn.brandfetch.io *.amazonaws.com logos-api.apistemic.com lh3.googleusercontent.com avatars.githubusercontent.com pbs.twimg.com abs.twimg.com platform-lookaside.fbsbx.com media.licdn.com",
  "font-src 'self' data:",
  // *.clerk.accounts.com / *.clerk.accounts.dev for Clerk FAPI XHR calls
  // cdn.growthbook.io: GrowthBook feature flags SDK
  // *.google-analytics.com / www.googletagmanager.com: GTM data collection
  "connect-src 'self' *.clerk.com *.clerk.accounts.com *.clerk.accounts.dev *.posthog.com *.sentry.io *.ingest.sentry.io cdn.growthbook.io app.chatwoot.com wss://app.chatwoot.com challenges.cloudflare.com *.google-analytics.com www.googletagmanager.com localhost:*",
  "worker-src 'self' blob:",
  // challenges.cloudflare.com: Clerk uses Cloudflare Turnstile (bot protection) in an iframe
  // app.chatwoot.com: Chatwoot widget renders its chat UI in an iframe
  "frame-src 'self' *.clerk.com *.clerk.accounts.com *.clerk.accounts.dev challenges.cloudflare.com app.chatwoot.com vercel.live www.youtube.com www.youtube-nocookie.com www.loom.com",
  "frame-ancestors 'none'",
  "object-src 'none'",
  "base-uri 'self'",
  // Clerk's <SignIn /> submits auth forms to the FAPI domain, not just 'self'
  "form-action 'self' *.clerk.com *.clerk.accounts.com *.clerk.accounts.dev",
];

// Clerk, Chatwoot, Cloudflare, Google Analytics, Vercel.
const hostedOnly =
  /clerk|chatwoot|googletagmanager|vercel|cloudflare|google-analytics/i;

// Oss drops these even when the hosted list keeps them. Optional service
// hosts are added back only when that service is configured.
const ossDrop =
  /amazonaws|localhost:\*|posthog|sentry\.io|growthbook/i;

export function buildCsp(opts: {
  edition: Edition;
  apiUrl?: string;
  assetsUrl?: string;
  legacyAssetsUrl?: string;
  storageUrl?: string;
  billingApiUrl?: string;
  richApiUrl?: string;
  clerkPublishableKey?: string;
  posthog?: boolean;
  sentry?: boolean;
  growthbook?: boolean;
}): string {
  if (opts.edition !== 'oss') {
    const apiOrigins = [
      originOf(opts.apiUrl),
      originOf(opts.billingApiUrl),
      originOf(opts.richApiUrl),
    ].filter((origin): origin is string => origin !== undefined);
    const clerkHost = clerkHostOf(opts.clerkPublishableKey);
    const formOrigin = originOf(opts.apiUrl);
    return baseDirectives
      .map((directive) =>
        hostedDirective(directive, apiOrigins, clerkHost, formOrigin)
      )
      .join('; ');
  }

  const apiOrigin = originOf(opts.apiUrl);
  const extraOrigins = [
    originOf(opts.assetsUrl),
    originOf(opts.legacyAssetsUrl),
    originOf(opts.storageUrl),
  ].filter((origin): origin is string => origin !== undefined);

  return baseDirectives
    .map((directive) =>
      ossDirective(directive, apiOrigin, extraOrigins, {
        posthog: opts.posthog === true,
        sentry: opts.sentry === true,
        growthbook: opts.growthbook === true,
      })
    )
    .join('; ');
}

// A Clerk publishable key is `pk_<env>_` plus the base64 of the FAPI host and
// a trailing `$`. A custom FAPI domain is not covered by the *.clerk.* entries.
function clerkHostOf(key: string | undefined): string | undefined {
  const encoded = key?.match(/^pk_(?:test|live)_(.+)$/)?.[1];
  if (!encoded) {
    return undefined;
  }
  const host = Buffer.from(encoded, 'base64').toString('utf8').replace(/\$$/, '');
  return /^[a-z0-9.-]+$/i.test(host) ? host : undefined;
}

const clerkDirectives = new Set([
  'script-src',
  'connect-src',
  'frame-src',
  'form-action',
]);

const localhostSource = /^(?:(?:https?|wss?):\/\/)?localhost:\*$/i;

function hostedDirective(
  directive: string,
  apiOrigins: string[],
  clerkHost: string | undefined,
  formOrigin: string | undefined
): string {
  const [name, ...rawSources] = directive.split(' ');
  const sources =
    name === 'connect-src' && process.env.NODE_ENV === 'production'
      ? rawSources.filter((source) => !localhostSource.test(source))
      : rawSources;
  const added: string[] = [];
  if (name === 'connect-src') {
    added.push(...apiOrigins);
  }
  // OAuth connect posts a form to the API's /integrations/oauth/start.
  if (name === 'form-action' && formOrigin) {
    added.push(formOrigin);
  }
  if (clerkHost && clerkDirectives.has(name)) {
    added.push(clerkHost);
  }
  const extra = added.filter(
    (source, at) => !sources.includes(source) && added.indexOf(source) === at
  );
  return [name, ...sources, ...extra].join(' ');
}

function originOf(value: string | undefined): string | undefined {
  if (!value) {
    return undefined;
  }
  try {
    return new URL(value).origin;
  } catch {
    return undefined;
  }
}

function ossDirective(
  directive: string,
  apiOrigin: string | undefined,
  extraOrigins: string[],
  services: { posthog: boolean; sentry: boolean; growthbook: boolean }
): string {
  const [name, ...sources] = directive.split(' ');
  let kept = sources.filter(
    (source) => !hostedOnly.test(source) && !ossDrop.test(source)
  );

  if (name === 'connect-src') {
    if (services.posthog) {
      kept.push('*.posthog.com');
    }
    if (services.sentry) {
      kept.push('*.sentry.io', '*.ingest.sentry.io');
    }
    if (services.growthbook) {
      kept.push('cdn.growthbook.io');
    }
  }

  // OAuth connect posts a form to the API's /integrations/oauth/start.
  if (name === 'form-action' && apiOrigin && !kept.includes(apiOrigin)) {
    kept.push(apiOrigin);
  }

  if (name === 'connect-src' && apiOrigin && !kept.includes(apiOrigin)) {
    const selfAt = kept.indexOf("'self'");
    const at = selfAt === -1 ? 0 : selfAt + 1;
    kept = [...kept.slice(0, at), apiOrigin, ...kept.slice(at)];
  }

  if (name === 'img-src' || name === 'connect-src') {
    for (const origin of extraOrigins) {
      if (!kept.includes(origin)) {
        kept.push(origin);
      }
    }
  }

  return [name, ...kept].join(' ');
}
