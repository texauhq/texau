export type PlanKey = string;
export type CurrentCreditsResponse = {
  availableCredits: number;
  totalCredits: number;
  dbUsedCredits: number;
  redisUsed: number;
  redisReserved: number;
  inFlightUsage: number;
};
export type ProviderUsageItem = { providerKey: string; totalCredits: number };
export type WorkbookUsageItem = {
  workbookId: string | null;
  totalCredits: number;
  eventCount: number;
  lastActivity: string | null;
};
export type Subscription = {
  status: string;
  trial?: { end: string };
  period?: { end: string };
  pause?: { isPaused: boolean };
  plan?: { key: string; title: string };
  entitlements?: { maxColumnsPerTable: number; webhooksEnabled: boolean; httpApiEnabled: boolean; crmSyncDirection: string };
};
