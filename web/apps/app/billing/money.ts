export type Charges = {
  credits: number;
  lookups: { provider: string; credits: number }[];
  aiUsd: number;
};

export function chargeLines({ credits, lookups, aiUsd }: Charges, ..._args: unknown[]) {
  const keys = new Set(lookups.map(({ provider }) => `your ${provider} key`));
  const lines: string[] = [];
  if (keys.size || credits > 0) {
    const via = [...keys].join(' and ') || 'the provider key';
    lines.push(`Runs on ${via}. Provider charges go to that key.`);
  }
  if (aiUsd > 0) {
    lines.push(`About $${aiUsd.toFixed(2)} on your AI key.`);
  }
  return lines;
}

export const moneyLine = (..._args: unknown[]) => 'Each provider bills its own key.';
export type SpendAction = { label: string; href: string } | null;
export type SpendCheck = { ok: true } | { ok: false; message: string; action: SpendAction };
export const spendCheck = (..._args: unknown[]): SpendCheck => ({ ok: true });
export const spendToast = (..._args: unknown[]) => ({});
export const columnCreditBadge = (..._args: unknown[]): { kind: string; label: string } | null => null;
export const SPEND_TOAST_MS = 0;
export const TOP_UP_HREF = '/settings/integrations';
export const USAGE_HREF = '/settings/integrations';
