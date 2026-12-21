import { type ApiError, baseApi } from './baseApi';
import { newIdempotencyKey } from '@/lib/idempotency';
import type { ColumnStat, RunTableResult } from '@/lib/runPlan';
import type { RowSelection } from '@/services/types';

export type RunLookup = {
  provider: string;
  credits: number;
};

export type RunEstimate = {
  willRun: number;
  skipped: number;
  credits: number;
  lookups: RunLookup[];
  aiUsd: number;
};

export type RunEstimateArgs = {
  tableId: string;
  columnIds?: string[];
  rowIds?: string[];
  /** Same selection a run sends. When set, `rowIds` stays empty. */
  selection?: RowSelection;
  onlyEmpty?: boolean;
  statusIn?: Array<'failed'>;
  runDownstream?: boolean;
};

export type RunTableArgs = {
  tableId: string;
  body: Record<string, unknown>;
  idempotencyKey?: string;
};

import type { ActiveJobColumnProgress } from '@/lib/runSummary';

// The owner has not set the jobs/active body. Callers read column ids when present.
/** Backend sends { jobs: [{ jobId, columnIds, total, done, columns }] }. Every field stays optional. */
export type ActiveJobs = {
  jobs?: {
    jobId?: string;
    columnIds?: string[];
    total?: number;
    done?: number;
    columns?: Record<string, ActiveJobColumnProgress>;
  }[];
  columnIds?: string[];
};

function estimateBody(args: RunEstimateArgs): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  if (args.columnIds) {
    body.columnIds = args.columnIds;
  }
  if (args.rowIds) {
    body.rowIds = args.rowIds;
  }
  if (args.selection) {
    body.selection = args.selection;
  }
  if (args.onlyEmpty !== undefined) {
    body.onlyEmpty = args.onlyEmpty;
  }
  if (args.statusIn) {
    body.statusIn = args.statusIn;
  }
  if (args.runDownstream !== undefined) {
    body.runDownstream = args.runDownstream;
  }
  return body;
}

const inFlightRuns = new Map<string, Promise<{ data?: unknown; error?: ApiError }>>();

export const runApi = baseApi.injectEndpoints({
  endpoints: (build) => ({
    runEstimate: build.mutation<RunEstimate, RunEstimateArgs>({
      query: (args) => ({
        url: `/tables/${args.tableId}/run-estimate`,
        method: 'POST',
        body: estimateBody(args),
      }),
    }),
    runTable: build.mutation<RunTableResult, RunTableArgs>({
      // A second click of the same run while the first request is in flight joins it
      // instead of sending another request (which the backend would bill again).
      queryFn: async ({ tableId, body, idempotencyKey }, _api, _extra, baseQuery) => {
        const signature = `${tableId}:${JSON.stringify(body)}`;
        let pending = inFlightRuns.get(signature);
        if (!pending) {
          pending = Promise.resolve(
            baseQuery({
              url: `/tables/${tableId}/run`,
              method: 'POST',
              headers: { 'Idempotency-Key': idempotencyKey ?? newIdempotencyKey() },
              body,
            }),
          ).finally(() => inFlightRuns.delete(signature));
          inFlightRuns.set(signature, pending);
        }
        const result = await pending;
        return result.error ? { error: result.error } : { data: result.data as RunTableResult };
      },
      invalidatesTags: ['Run'],
    }),
    activeJobs: build.query<ActiveJobs, string>({
      query: (tableId) => ({
        url: `/tables/${tableId}/jobs/active`,
      }),
      providesTags: ['Run'],
    }),
    getColumnStats: build.query<{ columns: Record<string, ColumnStat> }, string>({
      query: (tableId) => ({ url: `/tables/${tableId}/column-stats` }),
      providesTags: ['Run'],
    }),
  }),
});

export const {
  useGetColumnStatsQuery,
  useRunEstimateMutation,
  useRunTableMutation,
  useActiveJobsQuery,
} = runApi;
