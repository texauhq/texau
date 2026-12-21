import { isHosted } from './edition';

const HOSTED_ASSETS_URL =
  'https://texau-v3-public-assets.s3.us-east-1.amazonaws.com';
const HOSTED_LEGACY_ASSETS_URL = 'https://assets-of-v2.s3.amazonaws.com';

function setValue(value: string | undefined): string | undefined {
  if (!value) {
    return undefined;
  }
  return value;
}

function joinUrl(base: string, path: string): string {
  const root = base.replace(/\/$/, '');
  const key = path.replace(/^\//, '');
  return `${root}/${key}`;
}

// NEXT_PUBLIC_WEBHOOK_URL, else the API origin, else a same-origin path. Call sites strip a trailing slash.
export function webhookBaseUrl(): string {
  const explicit = setValue(process.env.NEXT_PUBLIC_WEBHOOK_URL);
  if (explicit) {
    return explicit;
  }
  const api = setValue(process.env.NEXT_PUBLIC_API_URL);
  if (api) {
    try {
      return `${new URL(api).origin}/webhooks`;
    } catch {
      // Fall through to the same-origin path.
    }
  }
  return '/webhooks';
}

// Host of NEXT_PUBLIC_APP_URL, no scheme, with a trailing slash.
// With no usable URL it falls back to the current page's host in a browser,
// and to '' on the server.
export function appHost(): string {
  const raw = setValue(process.env.NEXT_PUBLIC_APP_URL);
  if (raw) {
    try {
      return `${new URL(raw).host}/`;
    } catch {
      // Fall through to the page host.
    }
  }
  return typeof window === 'undefined' ? '' : `${window.location.host}/`;
}

const OSS_ASSET_PREFIX = '/assets';

function assetBase(explicit: string | undefined, hostedFallback: string): string {
  const set = setValue(explicit);
  if (set) {
    return set;
  }
  if (isHosted()) {
    return hostedFallback;
  }
  return OSS_ASSET_PREFIX;
}

export function assetUrl(path: string): string {
  return joinUrl(
    assetBase(process.env.NEXT_PUBLIC_ASSETS_URL, HOSTED_ASSETS_URL),
    path
  );
}

const TEXAU_ASSET_HOST = new URL(HOSTED_ASSETS_URL).hostname;

// Seed rows store absolute TexAu-bucket icon URLs. Oss maps those onto the
// same path under assetUrl. Hosted, and any other URL, is returned as given.
export function resolveAssetUrl(url: string): string {
  if (!url || isHosted()) {
    return url;
  }
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return url;
  }
  if (parsed.hostname !== TEXAU_ASSET_HOST) {
    return url;
  }
  const path = `${parsed.pathname.replace(/^\//, '')}${parsed.search}`;
  if (!path || path.startsWith('?')) {
    return url;
  }
  return assetUrl(path);
}

export function legacyAssetUrl(path: string): string {
  return joinUrl(
    assetBase(process.env.NEXT_PUBLIC_LEGACY_ASSETS_URL, HOSTED_LEGACY_ASSETS_URL),
    path
  );
}

// NEXT_PUBLIC_SUPPORT_EMAIL, else null so no contact-support prompt is
// rendered unless the operator set one.
export function supportEmail(): string | null {
  return setValue(process.env.NEXT_PUBLIC_SUPPORT_EMAIL) ?? null;
}

function validUrl(raw: string | undefined): string | null {
  const explicit = setValue(raw);
  if (!explicit) {
    return null;
  }
  try {
    return new URL(explicit).href;
  } catch {
    return null;
  }
}

export function docsUrl(): string | null {
  return validUrl(process.env.NEXT_PUBLIC_DOCS_URL);
}

// Help menu entries. Unset hides the item.
export function changelogUrl(): string | null {
  return validUrl(process.env.NEXT_PUBLIC_CHANGELOG_URL);
}

export function communityUrl(): string | null {
  return validUrl(process.env.NEXT_PUBLIC_COMMUNITY_URL);
}

// Origin to warm up for the browser's API calls. Nothing when the API URL is
// unset, malformed or relative, or when it shares the page's own origin.
export function apiPrefetchOrigin(
  apiUrl: string | undefined,
  appUrl: string | undefined
): string | null {
  if (!apiUrl) {
    return null;
  }
  let api: string;
  try {
    api = new URL(apiUrl).origin;
  } catch {
    return null;
  }
  try {
    if (appUrl && new URL(appUrl).origin === api) {
      return null;
    }
  } catch {
    // An unusable app URL cannot rule the API origin out.
  }
  return api;
}
