export type Pricing = {
  model: 'legacy' | 'v3';
  plan: 'free' | 'pro' | 'unknown';
  limits: {
    workbooks: number | null;
    rowsPerWorkbook: number | null;
    actionsPerMonth: number | null;
    columns: number | null;
  };
  carryOverDays: number;
};

export const LEGACY_PRICING: Pricing = {
  model: 'legacy',
  plan: 'unknown',
  limits: {
    workbooks: null,
    rowsPerWorkbook: null,
    actionsPerMonth: null,
    columns: null,
  },
  carryOverDays: 0,
};
