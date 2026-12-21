import { selectSubscription } from '@/billing/billingSlice';

export const useBilling = () => ({ subscription: selectSubscription(), currentPlan: selectSubscription()?.plan ?? null });
export const useBillingSubscription = useBilling;
