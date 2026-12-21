import type { WebhookAuth, WebhookPreset } from '@/services/types';

/** Shortest shared secret the backend accepts for secret-based webhook auth. */
export const MIN_WEBHOOK_SECRET_LENGTH = 16;

/** Default header an incoming webhook sender puts the secret or signature in. */
export const WEBHOOK_SECRET_HEADER = 'X-Webhook-Signature';

export type WebhookAuthType =
  | 'none'
  | 'bearer'
  | 'hmac'
  | 'hmac_sha1'
  | 'hmac_sha256_base64'
  | 'hmac_calendly';

export const WEBHOOK_AUTH_OPTIONS: ReadonlyArray<{ value: WebhookAuthType; label: string }> = [
  { value: 'none', label: 'None' },
  { value: 'bearer', label: 'Bearer token' },
  { value: 'hmac', label: 'HMAC-SHA256 (Hex)' },
  { value: 'hmac_sha1', label: 'HMAC-SHA1 (Hex)' },
  { value: 'hmac_sha256_base64', label: 'HMAC-SHA256 (Base64)' },
  { value: 'hmac_calendly', label: 'Calendly Signature' },
];

/** Built-in fallback presets used while presets load or if the endpoint is unavailable. */
export const DEFAULT_WEBHOOK_PRESETS: ReadonlyArray<WebhookPreset> = [
  {
    id: 'rb2b',
    name: 'RB2B',
    description: 'Receive identified website visitor events from RB2B.',
    authType: 'bearer',
    signatureHeader: 'X-Webhook-Signature',
    instructions:
      'In RB2B Integrations -> Webhook, paste the TexAu webhook URL and add your shared secret in the X-Webhook-Signature header.',
  },
  {
    id: 'typeform',
    name: 'Typeform',
    description: 'Receive form submission events signed with Typeform HMAC-SHA256 (Base64).',
    authType: 'hmac_sha256_base64',
    signatureHeader: 'Typeform-Signature',
    instructions:
      'In Typeform Connect -> Webhooks, paste the webhook URL and enter the same Secret used here. Typeform sends the signature in Typeform-Signature.',
  },
  {
    id: 'intercom',
    name: 'Intercom',
    description: 'Receive Intercom webhook topics signed with HMAC-SHA1.',
    authType: 'hmac_sha1',
    signatureHeader: 'X-Hub-Signature',
    instructions:
      'In Intercom Developer Hub -> Webhooks, paste the webhook URL and use your Intercom client secret. Intercom signs requests with X-Hub-Signature.',
  },
  {
    id: 'beehiiv',
    name: 'beehiiv',
    description: 'Receive newsletter subscriber and post events from beehiiv.',
    authType: 'bearer',
    signatureHeader: 'X-Webhook-Signature',
    instructions:
      'In beehiiv Settings -> Integrations -> Webhooks, add the TexAu webhook URL and configure the shared secret header.',
  },
  {
    id: 'calendly',
    name: 'Calendly',
    description: 'Receive invitee.created and invitee.canceled events with Calendly signing.',
    authType: 'hmac_calendly',
    signatureHeader: 'Calendly-Webhook-Signature',
    instructions:
      'Create a Calendly webhook subscription with a signing_key and paste that signing key here. Calendly sends signatures in Calendly-Webhook-Signature.',
  },
  {
    id: 'browse_ai',
    name: 'Browse AI',
    description: 'Receive robot capture completion payloads from Browse AI.',
    authType: 'hmac',
    signatureHeader: 'X-Webhook-Signature',
    instructions:
      'In Browse AI -> Integrate -> Webhooks, paste the TexAu webhook URL and configure your HMAC-SHA256 secret.',
  },
];

const KNOWN_AUTH_TYPES = new Set<WebhookAuthType>([
  'none',
  'bearer',
  'hmac',
  'hmac_sha1',
  'hmac_sha256_base64',
  'hmac_calendly',
]);

/** The backend stores the legacy `api-key` type as `bearer`. */
export function normalizeWebhookAuthType(type: string | undefined): WebhookAuthType {
  if (!type) return 'none';
  if (type === 'api-key') return 'bearer';
  if (KNOWN_AUTH_TYPES.has(type as WebhookAuthType)) {
    return type as WebhookAuthType;
  }
  return 'none';
}

export function requiresWebhookSecret(type: WebhookAuthType): boolean {
  return type !== 'none';
}

export function defaultHeaderForAuthType(type: WebhookAuthType): string {
  switch (type) {
    case 'hmac_sha1':
      return 'X-Hub-Signature';
    case 'hmac_sha256_base64':
      return 'Typeform-Signature';
    case 'hmac_calendly':
      return 'Calendly-Webhook-Signature';
    default:
      return WEBHOOK_SECRET_HEADER;
  }
}

/** Returns an error message for a typed secret, or null when it is acceptable. */
export function webhookSecretError(secret: string): string | null {
  if (secret.length < MIN_WEBHOOK_SECRET_LENGTH) {
    return `The secret must be at least ${MIN_WEBHOOK_SECRET_LENGTH} characters.`;
  }
  return null;
}

/**
 * Comparable form of an auth setting. The server never returns the secret, only
 * `secretSet`, so a stored secret and an untouched form compare equal.
 */
export function webhookAuthKey(auth: WebhookAuth | null | undefined): string {
  const type = normalizeWebhookAuthType(auth?.type);
  const header = (auth?.header ?? '').trim();
  return `${type}|${header}|${requiresWebhookSecret(type) && auth?.secret ? 'new-secret' : ''}`;
}
