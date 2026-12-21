import type { FillRateItem } from '@/store/api/wave4Api';

const DAY_MS = 86_400_000;

/** "1m 05s" style. Empty string while the run has no end time. */
export function formatDuration(startedAt: string, completedAt?: string): string {
  if (!completedAt) return '';
  const ms = Date.parse(completedAt) - Date.parse(startedAt);
  if (!Number.isFinite(ms) || ms < 0) return '';
  const total = Math.round(ms / 1000);
  if (total < 60) return `${total}s`;
  const m = Math.floor(total / 60);
  const s = total % 60;
  if (m < 60) return `${m}m ${String(s).padStart(2, '0')}s`;
  return `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m`;
}

/** Whole days left, rounded up, never below 0. */
export function purgeDays(purgeAt: string, now: number = Date.now()): number {
  const left = Date.parse(purgeAt) - now;
  if (!Number.isFinite(left)) return 0;
  return Math.max(0, Math.ceil(left / DAY_MS));
}

export function purgeLabel(purgeAt: string, now: number = Date.now()): string {
  const days = purgeDays(purgeAt, now);
  if (days === 0) return 'Purges today';
  return `Purges in ${days} ${days === 1 ? 'day' : 'days'}`;
}

function usable(item: FillRateItem | undefined): item is FillRateItem {
  return !!item && item.attempts > 0 && item.found + item.notFound > 0;
}

/** Whole percent. The workspace figure wins; global fills in when the workspace has no attempts. Null hides the label. */
export function fillRatePercent(
  actionId: string,
  workspace: FillRateItem[] | undefined,
  global: FillRateItem[] | undefined
): number | null {
  const pick = (items?: FillRateItem[]) =>
    items?.find((item) => item.actionId === actionId);
  const hit = [pick(workspace), pick(global)].find(usable);
  return hit ? Math.round(hit.fillRate * 100) : null;
}

export function personName(user?: {
  email: string;
  firstName: string;
  lastName: string;
}): string {
  if (!user) return '—';
  const name = `${user.firstName} ${user.lastName}`.trim();
  return name || user.email;
}

/** Some deployments omit this endpoint. A 404 lets the UI show the unavailable state. */
export function isNotAvailable(error: unknown): boolean {
  return (error as { status?: number } | undefined)?.status === 404;
}

/** One class for native selects (run log filters, usage range). */
export const NATIVE_SELECT =
  'h-9 rounded-md border border-border bg-background px-2 text-sm';

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export const isUuid = (v: string) => UUID.test(v);
