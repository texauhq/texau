import type { CurrentCreditsResponse } from '@/billing/billingTypes';

export function useCredits() {
  return {
    credits: null as CurrentCreditsResponse | null,
    isLoading: false,
    isRefetching: false,
    error: null,
    refetch: async () => {},
  };
}
export type UseCreditsReturn = ReturnType<typeof useCredits>;
