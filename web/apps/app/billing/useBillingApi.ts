import type { WorkbookUsageItem, ProviderUsageItem } from './billingTypes';

export const useBillingApi = () => ({
  isAuthReady: false,
  getUsageByWorkbook: async (..._args: unknown[]) => ({ items: [] as WorkbookUsageItem[] }),
  getUsageByProvider: async (..._args: unknown[]) => ({ items: [] as ProviderUsageItem[] }),
});
