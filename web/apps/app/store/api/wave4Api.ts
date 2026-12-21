import { baseApi } from './baseApi';

export type RunLogEntry = {
  id: string;
  jobIds: string[];
  startedAt: string;
  completedAt?: string;
  status: 'running' | 'failed' | 'cancelled' | 'completed';
  jobType: string;
  targetType: string;
  scheduledJobId?: string;
  tableId: string;
  tableName: string;
  tableDeleted: boolean;
  user?: {
    id: string;
    email: string;
    firstName: string;
    lastName: string;
    avatarUrl?: string;
  };
  columns: { id: string; name: string }[];
  rows: number;
  found: number;
  notFound: number;
  failed: number;
  creditsUsed: number;
  errorMessage?: string;
};

export type RunLogResponse = {
  data: RunLogEntry[];
  pagination: { page: number; limit: number; total: number; totalPages: number };
  message?: string;
};

export type RunLogArgs = {
  workspaceId: string;
  tableId?: string;
  userId?: string;
  page?: number;
  limit?: number;
};

export type TrashItem = {
  type: 'workbook' | 'table';
  id: string;
  name: string;
  deletedAt: string;
  purgeAt: string;
  workbookId?: string;
  workbookName?: string;
  tableCount?: number;
};

export type TrashResponse = { items: TrashItem[]; retentionDays: number };

export type FillRateItem = {
  actionId: string;
  actionKey: string;
  actionName: string;
  providerName?: string;
  attempts: number;
  found: number;
  notFound: number;
  failed: number;
  fillRate: number;
};

export type FillRatesResponse = {
  scope: 'workspace' | 'global';
  windowDays: number;
  items: FillRateItem[];
};

export type FillRatesBoth = { workspace: FillRateItem[]; global: FillRateItem[] };

export const wave4Api = baseApi.injectEndpoints({
  endpoints: (build) => ({
    runLog: build.query<RunLogResponse, RunLogArgs>({
      query: ({ workspaceId, tableId, userId, page, limit }) => {
        const params = new URLSearchParams();
        if (tableId) params.set('tableId', tableId);
        if (userId) params.set('userId', userId);
        params.set('page', String(page ?? 1));
        params.set('limit', String(limit ?? 20));
        return { url: `/workspaces/${workspaceId}/runs?${params.toString()}` };
      },
      providesTags: ['Run'],
    }),
    trash: build.query<TrashResponse, string>({
      query: (workspaceId) => ({ url: `/workspaces/${workspaceId}/trash` }),
      providesTags: ['Trash'],
    }),
    restoreWorkbook: build.mutation<unknown, { workspaceId: string; id: string }>({
      query: ({ workspaceId, id }) => ({
        url: `/workspaces/${workspaceId}/workbooks/restore/${id}`,
        method: 'PUT',
      }),
      invalidatesTags: ['Trash'],
    }),
    restoreTable: build.mutation<unknown, { workspaceId: string; id: string }>({
      query: ({ workspaceId, id }) => ({
        url: `/workspaces/${workspaceId}/tables/restore/${id}`,
        method: 'PUT',
      }),
      invalidatesTags: ['Trash'],
    }),
    // One request pair per workspace, cached as a fulfilled value even on 404,
    // so cards never refire the calls against a server without Wave 4.
    fillRates: build.query<FillRatesBoth, string>({
      async queryFn(workspaceId, api, extra, baseQuery) {
        const get = (scope: 'workspace' | 'global') =>
          baseQuery({ url: `/workspaces/${workspaceId}/actions/fill-rates?scope=${scope}` });
        const [ws, global] = await Promise.all([get('workspace'), get('global')]);
        const items = (r: typeof ws) =>
          ((r.data as FillRatesResponse | undefined)?.items ?? []);
        if (ws.error && (ws.error as { status?: number }).status !== 404) {
          return { error: ws.error };
        }
        return { data: { workspace: items(ws), global: items(global) } };
      },
    }),
  }),
});

export const {
  useRunLogQuery,
  useTrashQuery,
  useRestoreWorkbookMutation,
  useRestoreTableMutation,
  useFillRatesQuery,
} = wave4Api;
