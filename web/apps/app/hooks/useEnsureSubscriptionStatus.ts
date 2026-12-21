import { selectSubscription } from '@/billing/billingSlice';

export const useEnsureSubscriptionStatus = (_workspaceId?: string) => selectSubscription();
