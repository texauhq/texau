'use client';

import { useCreditsExit } from '@/billing/useCreditsExit';
import { useWorkspace } from '@/hooks/useWorkspace';
import {
  chargeLines,
  moneyLine as buildMoneyLine,
  spendCheck as buildSpendCheck,
  type Charges,
} from '@/billing/money';
import { LEGACY_PRICING } from '@/lib/money';
import {
  useBillingEnabled,
  useCapabilities,
} from '@/providers/CapabilitiesProvider';
import { useGetCreditsQuery } from '@/store/api/creditsApi';
import { useGetPricingQuery } from '@/store/api/pricingApi';

export { FREE_PRICING, PRO_PRICING } from '@/billing/planShapes';

export function useMoney() {
  const { currentWorkspace } = useWorkspace();
  const workspaceId = currentWorkspace?.id ?? '';
  const skip = workspaceId === '';
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const creditsExit = useCreditsExit();
  const pricingQuery = useGetPricingQuery(workspaceId, { skip });
  const creditsQuery = useGetCreditsQuery(workspaceId, {
    skip: skip || !billing,
  });
  // Fall back only while nothing has loaded or on an error. A refetch keeps the last value.
  const pricing =
    pricingQuery.isLoading || pricingQuery.isError || !pricingQuery.data
      ? LEGACY_PRICING
      : pricingQuery.data;
  const left =
    creditsQuery.isLoading || creditsQuery.isError || !creditsQuery.data
      ? null
      : creditsQuery.data.availableCredits;
  return {
    pricing,
    left,
    creditsExit,
    moneyLine: buildMoneyLine(pricing, !richApiRequired),
    costLines: (charges: Charges) => chargeLines(charges, left, billing),
    spendCheck: (needed: number) =>
      buildSpendCheck(needed, left, pricing, billing, creditsExit),
  };
}
