import { useCallback } from 'react';
import { useMoney } from '@/hooks/useMoney';
import { estimateGate } from '@/lib/runPlan';
import { useV3 } from '@/providers/V3Provider';
import {
  useRunEstimateMutation,
  type RunEstimate,
  type RunEstimateArgs,
} from '@/store/api/runApi';

export type RunPrecheckScope = Omit<RunEstimateArgs, 'tableId'>;

export type RunPrecheckAction = { label: string; href: string };

export type RunPrecheckResult =
  | { mode: 'legacy' }
  | { mode: 'v3'; ok: true; estimate: RunEstimate | null }
  | {
      mode: 'v3';
      ok: false;
      message: string;
      action: RunPrecheckAction | null;
    };

export function useRunPrecheck(tableId: string) {
  const v3 = useV3();
  const [estimateRun] = useRunEstimateMutation();
  const { spendCheck } = useMoney();

  return useCallback(
    async (scope: RunPrecheckScope): Promise<RunPrecheckResult> => {
      if (!v3) {
        return { mode: 'legacy' };
      }
      if (tableId === '') {
        return { mode: 'v3', ok: true, estimate: null };
      }
      let estimate: RunEstimate;
      try {
        estimate = await estimateRun({ tableId, ...scope }).unwrap();
      } catch (error) {
        const gate = estimateGate(error);
        if (gate.ok) {
          return { mode: 'v3', ok: true, estimate: null };
        }
        return { mode: 'v3', ok: false, message: gate.message, action: null };
      }
      const check = spendCheck(estimate.credits);
      if (!check.ok) {
        return {
          mode: 'v3',
          ok: false,
          message: check.message,
          action: check.action,
        };
      }
      return { mode: 'v3', ok: true, estimate };
    },
    [estimateRun, spendCheck, tableId, v3]
  );
}
