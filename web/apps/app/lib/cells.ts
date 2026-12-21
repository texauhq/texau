import type { CellData } from '@/services/types';
import { isRichApiPackage, RICHAPI_NOT_CONNECTED } from './richapi';
import { actionRunsOnTexauCredits } from './texauServices';

export type CellState =
  | 'empty'
  | 'queued'
  | 'running'
  | 'found'
  | 'no-match'
  | 'skipped'
  | 'failed';

export type CellView = {
  state: CellState;
  message?: string;
  fix?: 'key' | 'topup' | 'usage' | 'retry' | 'rerun' | 'richapi';
};

export type CellViewContext = {
  provider: string;
  key: string;
  model?: string;
  /** Column id to display name, for "Waiting on <column>". */
  columnName?: (columnId: string) => string | undefined;
  /** When false, an out-of-balance cell is not a TexAu credit error. */
  billing?: boolean;
  /** False on TexAu Cloud, where no run uses the workspace's own RichAPI, AI Ark or AI key. */
  richApiRequired?: boolean;
  /** The TexAu service that fills the cell (texauService). */
  service?: TexauService | null;
};

function text(value: string | null | undefined): string | undefined {
  if (typeof value !== 'string') {
    return undefined;
  }
  const trimmed = value.trim();
  return trimmed === '' ? undefined : trimmed;
}

type ActionLike = {
  displayName?: unknown;
  actionName?: unknown;
  name?: unknown;
  package?: { displayName?: unknown; isTexauProvided?: unknown; packageKey?: unknown } | null;
};

function named(value: unknown): string | undefined {
  return typeof value === 'string' ? text(value) : undefined;
}

const TEXAU_CREDITS = 'TexAu credits';

/**
 * Provider display name and the key a column bills.
 * A TexAu-provided package runs through the workspace RichAPI key (workbook.js keyOf).
 * On hosted (richApiRequired false) that package, every TexAu service and an action with no package run on TexAu credits.
 */
export function providerLabels(action: ActionLike | null | undefined, richApiRequired = true): {
  provider: string;
  key: string;
} {
  const provider =
    named(action?.package?.displayName) ??
    named(action?.displayName) ??
    named(action?.actionName) ??
    named(action?.name);
  if (
    !richApiRequired &&
    (!action?.package || actionRunsOnTexauCredits(action, richApiRequired))
  ) {
    return { provider: provider ?? 'TexAu', key: TEXAU_CREDITS };
  }
  if (action?.package?.isTexauProvided === true && isRichApiPackage(action.package)) {
    return { provider: provider ?? 'RichAPI', key: 'your RichAPI key' };
  }
  if (provider) {
    return { provider, key: `your ${provider} key` };
  }
  return richApiRequired
    ? { provider: 'RichAPI', key: 'your RichAPI key' }
    : { provider: 'TexAu', key: TEXAU_CREDITS };
}

/** A service that TexAu Cloud runs on its own account: an AI model or a data provider. */
export type TexauService = 'ai' | 'data';

type ServiceColumn = {
  id: string;
  columnType?: string;
  columnOrder?: number;
  promptId?: string | null;
  processorConfig?: Record<string, unknown> | null;
  action?: ActionLike | null;
  waterfallGroup?: { id?: string } | null;
};

/** The columns that fill a cell: the providers of a waterfall in order, or the column itself. */
export function providersOf<T extends ServiceColumn>(
  column: T,
  columns: T[]
): T[] {
  const groupId = column.waterfallGroup?.id;
  if (!groupId || column.columnType !== 'derived') {
    return [column];
  }
  return columns
    .filter(
      (item) =>
        item.waterfallGroup?.id === groupId && item.columnType !== 'derived'
    )
    .sort((a, b) => (a.columnOrder || 0) - (b.columnOrder || 0));
}

/**
 * The TexAu service behind a column on TexAu Cloud. Null on self-host and for a column that uses
 * something else, such as an HTTP endpoint, a formula, or a waterfall with a provider on its own key.
 */
export function texauService<T extends ServiceColumn>(
  column: T,
  columns: T[],
  richApiRequired: boolean
): TexauService | null {
  if (richApiRequired) {
    return null;
  }
  const services = providersOf(column, columns).map((item) => {
    const config = item.processorConfig;
    if (
      item.promptId ||
      config?.prompt_id ||
      config?.promptId ||
      config?.prompt_config
    ) {
      return 'ai';
    }
    return actionRunsOnTexauCredits(item.action, richApiRequired)
      ? 'data'
      : null;
  });
  return services.includes(null) ? null : (services[0] ?? null);
}

type ProviderColumn = {
  id: string;
  actionId?: string | null;
  action?: ActionLike & { id?: unknown };
};

/**
 * Row detail meta for a found cell (columns.js meta0): "Found by the matching provider,
 * provider 2 of 3. 1 TexAu credit." Providers are the cell's columns in
 * waterfall order. Hosted charges 1 TexAu credit per match.
 */
export function foundByLine(
  cell: CellData | undefined,
  providers: ProviderColumn[],
  hosted: boolean,
  richApiRequired = true
): string | undefined {
  if (cell?.status !== 'completed' || providers.length === 0) {
    return undefined;
  }
  const won = cell.waterfallSuccessfulProviderId;
  const at =
    providers.length === 1 && !won
      ? 0
      : providers.findIndex(
          (p) => won && [p.id, p.actionId, p.action?.id].includes(won)
        );
  if (at < 0) {
    return undefined;
  }
  const { provider } = providerLabels(providers[at].action, richApiRequired);
  const place =
    providers.length > 1 ? `, provider ${at + 1} of ${providers.length}` : '';
  const credit = hosted ? '1 TexAu credit.' : undefined;
  if (provider === 'The provider') {
    return credit;
  }
  return `Found by ${provider}${place}.${credit ? ` ${credit}` : ''}`;
}

/** The one value a user cares about in an action response, or undefined. */
const PRIMARY_KEYS = ['email', 'work_email', 'personal_email', 'phone', 'linkedin_url', 'url', 'domain', 'name', 'value'];

function scalar(v: unknown): string | undefined {
  if (typeof v === 'string') return v.trim() || undefined;
  if (typeof v === 'number') return String(v);
  return undefined;
}

export function primaryValue(value: unknown): string | undefined {
  if (Array.isArray(value)) return primaryValue(value[0]);
  const direct = scalar(value);
  if (direct !== undefined || value === null || typeof value !== 'object') return direct;
  const o = value as Record<string, unknown>;
  for (const scope of [o, o.result, o.data]) {
    if (!scope || typeof scope !== 'object' || Array.isArray(scope)) continue;
    for (const k of PRIMARY_KEYS) {
      const v = scalar((scope as Record<string, unknown>)[k]);
      if (v !== undefined) return v;
    }
  }
  return undefined;
}

export function booleanOf(value: unknown): boolean | undefined {
  if (value === true || value === 'true') return true;
  if (value === false || value === 'false') return false;
  return undefined;
}

const EMAIL_RE = /^[^\s@]+@[^\s@.]+\.[^\s@]+$/;

export function isEmailType(semanticType?: string | null): boolean {
  return ['email', 'workemail', 'personalemail'].includes((semanticType ?? '').toLowerCase());
}

export function lowerEmail(value: string): string {
  const trimmed = value.trim();
  if (trimmed.length > 320) {
    return value;
  }
  return EMAIL_RE.test(trimmed) ? trimmed.toLowerCase() : value;
}

function reason(cell: CellData): string | undefined {
  return text(cell.userErrorMessage) ?? text(cell.validationError);
}

function noMatchMessage(cell: CellData): string {
  const raw = reason(cell);
  if (!raw) {
    return 'No match';
  }
  const match = /No match in (\d+) providers?/.exec(raw);
  if (!match) {
    return raw;
  }
  const count = match[1] ?? '';
  return `No match, ${count} provider${count === '1' ? '' : 's'}`;
}

function queuedView(cell: CellData, ctx: CellViewContext): CellView {
  const waiting = text(cell.waitingOnColumnId);
  if (waiting) {
    const name = text(ctx.columnName?.(waiting)) ?? 'another column';
    return { state: 'queued', message: `Waiting on ${name}` };
  }
  return { state: 'queued', message: 'Queued' };
}

function skippedView(cell: CellData): CellView {
  const message = reason(cell);
  return message ? { state: 'skipped', message } : { state: 'skipped' };
}

function validationView(cell: CellData): CellView {
  const message = reason(cell);
  return message ? { state: 'failed', message } : { state: 'failed' };
}

function richApiMissing(cell: CellData): boolean {
  if (cell.errorCode === RICHAPI_NOT_CONNECTED) {
    return true;
  }
  // The workflow prefixes errorMessage when it never sets errorCode.
  return (
    typeof cell.errorMessage === 'string' &&
    cell.errorMessage.startsWith(RICHAPI_NOT_CONNECTED)
  );
}

const RERUN_MESSAGE =
  'This run needed a provider key. Not charged. Run it again on TexAu credits.';

const UNAVAILABLE: Record<TexauService, string> = {
  ai: 'AI is not available right now. Try again later or contact TexAu support.',
  data: 'This service is not available right now. Try again later or contact TexAu support.',
};

// The texts below come from services/workflow/data/error_converter.go.
/** The worker's prefixes and user texts for a RichAPI key that is missing, refused or out of credits. */
const OWN_KEY_ERROR =
  /^(richapi_insufficient_credits|richapi_invalid_key:|richapi_action_forbidden:)/;
const OWN_KEY_TEXT =
  /^(Connect your RichAPI key|Your RichAPI key has no credits|RichAPI rejected your key|RichAPI denied this action for your connected key)/;
/** On hosted this means that TexAu's own AI key is missing. */
const AI_KEY_TEXT = /^Add your .+ key in Integrations to use AI columns\./;
/** Refused credentials or an empty provider balance. For a TexAu service they are TexAu's, not the user's. */
const CREDENTIALS_TEXT =
  /^(Authentication (failed|error|required|expired) - |Invalid token response - |Missing credentials - |Access denied - |API request failed with status 402 )/;

/** Hosted only: what a failed cell shows in place of advice about a key that the workspace does not need. */
function hostedFailure(
  cell: CellData,
  key: string,
  richApiRequired: boolean,
  service?: TexauService | null
): { message: string; fix: 'rerun' | 'retry' } | null {
  if (richApiRequired || cell.status !== 'failed') {
    return null;
  }
  const shown = reason(cell) ?? '';
  if (AI_KEY_TEXT.test(shown)) {
    return { message: UNAVAILABLE.ai, fix: 'retry' };
  }
  if (service && CREDENTIALS_TEXT.test(shown)) {
    return { message: UNAVAILABLE[service], fix: 'retry' };
  }
  if (
    // A cell that cellForHosted already rewrote.
    shown === RERUN_MESSAGE ||
    richApiMissing(cell) ||
    OWN_KEY_ERROR.test(cell.errorMessage ?? '') ||
    OWN_KEY_TEXT.test(shown) ||
    (service &&
      key === TEXAU_CREDITS &&
      (cell.errorCode === 'key_missing' || cell.errorCode === 'key_revoked'))
  ) {
    return { message: RERUN_MESSAGE, fix: 'rerun' };
  }
  return null;
}

/** Puts the hosted text in the cell, for the places that show the stored message. Any other cell comes back as is. */
export function cellForHosted(
  cell: CellData,
  key: string,
  richApiRequired: boolean,
  service?: TexauService | null
): CellData {
  const failure = hostedFailure(cell, key, richApiRequired, service);
  return failure
    ? { ...cell, userErrorMessage: failure.message, validationError: null }
    : cell;
}

/** Where a text that hostedFailure knows starts inside a longer run error. */
const KNOWN_KEY_TEXT =
  /RICHAPI_NOT_CONNECTED|richapi_(?:insufficient_credits|invalid_key:|action_forbidden:)|(?:Connect your|Your) RichAPI key|RichAPI (?:rejected your key|denied this action)|Add your .+ key in Integrations/;
/** What the worker stores on a run when TexAu's own AI key is missing or refused. */
const RAW_AI_KEY_ERROR =
  /API key for provider \S+ (?:not found|is empty)|AI API call failed: .*\b40[123]\b/s;

/** The stored error of a whole run. On hosted it never asks for a key that the workspace does not need. */
export function runErrorText(message: string, richApiRequired: boolean): string {
  if (richApiRequired) {
    return message;
  }
  if (RAW_AI_KEY_ERROR.test(message)) {
    return UNAVAILABLE.ai;
  }
  const known = message.slice(Math.max(0, message.search(KNOWN_KEY_TEXT)));
  const cell: CellData = {
    value: null,
    status: 'failed',
    errorMessage: known,
    userErrorMessage: known,
    validationError: null,
    waterfallSuccessfulProviderId: null,
  };
  return hostedFailure(cell, '', richApiRequired)?.message ?? message;
}

function failedView(cell: CellData, ctx: CellViewContext): CellView {
  const hosted = hostedFailure(
    cell,
    ctx.key,
    ctx.richApiRequired ?? true,
    ctx.service
  );
  if (hosted) {
    return { state: 'failed', ...hosted };
  }
  if (richApiMissing(cell)) {
    return {
      state: 'failed',
      message:
        'No RichAPI key. Not charged. Connect one in Settings > Integrations.',
      fix: 'richapi',
    };
  }
  const limit = ctx.model?.trim() || ctx.provider;
  switch (cell.errorCode) {
    case 'rate_limited':
      return {
        state: 'failed',
        message: `${ctx.provider} rate limit hit${ctx.key === TEXAU_CREDITS ? '' : ` on ${ctx.key}`}. Not charged. Retry in a minute.`,
        fix: 'retry',
      };
    case 'provider_down':
      return {
        state: 'failed',
        message: `${ctx.provider} is down. Not charged. Retry later.`,
      };
    case 'key_revoked':
      return {
        state: 'failed',
        message: `${ctx.provider} rejected ${ctx.key === TEXAU_CREDITS ? 'the key' : ctx.key}. Not charged. Fix the key in Settings > Integrations.`,
        fix: 'key',
      };
    case 'key_missing':
      return {
        state: 'failed',
        message: `No ${ctx.provider} key. Not charged. Add one in Settings > Integrations.`,
        fix: 'key',
      };
    case 'token_limit':
      return {
        state: 'failed',
        message: `Prompt is over the ${limit} token limit. Not charged. Shorten the prompt.`,
      };
    case 'out_of_balance':
      if (ctx.billing === false) {
        return {
          state: 'failed',
          message: 'Run stopped. Not charged.',
        };
      }
      // Runs spend credits (prototype workbook.js:28).
      return {
        state: 'failed',
        message: 'Out of TexAu credits. Not charged.',
        fix: 'topup',
      };
    case 'interrupted':
      return {
        state: 'failed',
        message: 'Run interrupted. Not charged.',
        fix: 'retry',
      };
    default: {
      const message = reason(cell);
      return message
        ? { state: 'failed', message, fix: 'retry' }
        : { state: 'failed', fix: 'retry' };
    }
  }
}

export function cellView(
  cell: CellData | undefined,
  ctx: CellViewContext
): CellView {
  if (!cell) {
    return { state: 'empty' };
  }
  switch (cell.status) {
    case 'idle':
      return { state: 'empty' };
    case 'queued':
      return queuedView(cell, ctx);
    case 'processing':
      return { state: 'running' };
    case 'completed':
      return { state: 'found' };
    case 'not_found':
      return { state: 'no-match', message: noMatchMessage(cell) };
    case 'skipped':
    case 'condition_not_met':
      return skippedView(cell);
    case 'validation_failed':
      return validationView(cell);
    case 'failed':
      return failedView(cell, ctx);
    default:
      return { state: 'empty' };
  }
}
