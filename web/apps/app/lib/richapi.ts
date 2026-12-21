export const RICHAPI_NOT_CONNECTED = 'RICHAPI_NOT_CONNECTED';

export const CONNECT_RICHAPI_HREF = '/settings/integrations?add=1';

export const RICHAPI_MESSAGE =
  'Connect a RichAPI key to run enrichments. Nothing ran.';

function statusOf(error: unknown): number | null {
  if (typeof error !== 'object' || error === null || !('status' in error)) {
    return null;
  }
  const status = (error as { status?: unknown }).status;
  return typeof status === 'number' ? status : null;
}

function stringCode(value: unknown): string | undefined {
  if (typeof value !== 'object' || value === null) {
    return undefined;
  }
  const code = (value as { code?: unknown }).code;
  return typeof code === 'string' ? code : undefined;
}

/**
 * True when a run was refused because the workspace has no RichAPI key.
 * RTK ApiError carries `code`. useApiClient errors carry `code` and `data`.
 */
export function isRichApiNotConnected(error: unknown): boolean {
  if (statusOf(error) !== 409 || typeof error !== 'object' || error === null) {
    return false;
  }
  const data = (error as { data?: unknown }).data;
  const body = typeof data === 'object' && data !== null ? data : undefined;
  const nested =
    body && 'error' in body ? (body as { error?: unknown }).error : undefined;
  return (
    stringCode(error) === RICHAPI_NOT_CONNECTED ||
    stringCode(body) === RICHAPI_NOT_CONNECTED ||
    stringCode(nested) === RICHAPI_NOT_CONNECTED
  );
}


export const RICHAPI_BASE_URL = 'https://richapi.ai';
export const RICHAPI_UTM_SOURCE = 'texau-v3';

export function richApiReferralUrl(path = '/'): string {
  const normalized = path.startsWith('/') ? path : `/${path}`;
  const url = new URL(normalized, RICHAPI_BASE_URL);
  url.searchParams.set('utm_source', RICHAPI_UTM_SOURCE);
  return url.toString();
}

export const RICHAPI_REFERRAL_URL = richApiReferralUrl();

export const RICHAPI_PACKAGE_KEY = 'texau-v3-package';

/** True when a TexAu-provided package is the RichAPI one (or its key is unknown). Other TexAu-provided packages (AI Ark) use the user's own key on self-hosted. */
export function isRichApiPackage(pkg: { packageKey?: unknown } | null | undefined): boolean {
  return !pkg?.packageKey || pkg.packageKey === RICHAPI_PACKAGE_KEY;
}

/** Waterfall-internal action (migration 0058): a provider column, never pickable on its own. */
export const WORK_EMAIL_PROVIDER_ACTION_KEY = 'texau-work-email-linkedin';

const LEGACY_SLACK_MEMBERS_ACTION_ID = '019d423f-e783-7e2e-973e-b20bd1aa6600';

/** Filters action picker results while saved columns can still load actions by ID. */
export function withoutHiddenActions<T extends { id?: string; actionKey?: string }>(actions: T[] | null | undefined): T[] {
  return (actions ?? []).filter(
    (action) => action.actionKey !== WORK_EMAIL_PROVIDER_ACTION_KEY && action.id !== LEGACY_SLACK_MEMBERS_ACTION_ID
  );
}

export const LINKEDIN_EMAIL_ACTION_KEY = 'texau-email-finder-linkedin';
export const WORK_EMAIL_TEMPLATE_ID = '019e0056-0000-7000-8000-000000000001';
