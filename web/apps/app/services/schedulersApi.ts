import { useApiClient } from "@/hooks/useApiClient";
import { useCallback, useMemo } from "react";
import { getWorkspaceFromStorage } from "@/utils/workspace";

export interface ScheduleFilter {
  advancedFilter: {
    operator: 'and' | 'or';
    conditions: Array<{
      columnId: string;
      operator: string;
      value?: string;
      values?: string[];
    }>;
    groups?: Array<{
      operator: 'and' | 'or';
      conditions: Array<{
        columnId: string;
        operator: string;
        value?: string;
        values?: string[];
      }>;
      groups?: any[];
    }>;
  };
}

export interface CreateScheduleRequest {
  name: string;
  tableInstanceId: string;
  mode: 'once' | 'interval';
  scheduledAt?: string;
  cronExpression?: string;
  startDate?: string;
  endDate?: string;
  filter?: ScheduleFilter;
  userTimezone?: string;
}

export interface UpdateScheduleRequest {
  name?: string;
  // Only values the backend accepts (UpdateScheduledJobRequest binding: mode oneof once interval).
  mode?: 'once' | 'interval';
  scheduledAt?: string;
  cronExpression?: string;
  startDate?: string;
  endDate?: string;
  /** Removes a saved end date so the schedule runs indefinitely. */
  clearEndDate?: boolean;
  filter?: ScheduleFilter;
  // Backend binding: status oneof active paused failed. Pause with 'paused', not 'inactive'.
  status?: 'active' | 'paused' | 'failed';
  userTimezone?: string;
}

export interface Schedule {
  id: string;
  name: string;
  workspaceId: string;
  tableInstanceId: string;
  tableName?: string;
  createdByUserId: string;
  updatedByUserId?: string;
  mode: 'once' | 'interval' | 'manual';
  /** @deprecated Use userTimezone instead. Kept for legacy schedule compatibility. */
  timezone?: string;
  userTimezone?: string;
  status: 'active' | 'inactive' | 'paused' | 'completed' | 'failed';
  scheduledAt?: string;
  cronExpression?: string;
  /** UTC ISO string for schedule window start */
  startDate?: string;
  /** UTC ISO string for schedule window end */
  endDate?: string;
  priority: number;
  /** UTC ISO string for next scheduled execution */
  nextExecutionAt?: string;
  executionCount: number;
  errorMsg?: string;
  filter?: ScheduleFilter;
  createdAt: string;
  updatedAt: string;
  createdBy?: {
    id: string;
    email: string;
    firstName: string;
    lastName: string;
  };
  updatedBy?: {
    id: string;
    email: string;
    firstName: string;
    lastName: string;
  };
  tableInstance?: {
    id: string;
    name: string;
  };
}

export interface ScheduleHistory {
  id: string;
  organizationId: string;
  tableInstanceId: string;
  jobType: string;
  targetType: string;
  targetRows: string[];
  targetColumns: string[];
  startingRow: number;
  actualRowsProcessed: number;
  actualCreditsUsed: number;
  creditCheckPassed: boolean;
  status: string;
  priority: number;
  attempts: number;
  maxAttempts: number;
  queuedAt: string;
  startedAt?: string;
  completedAt?: string;
  startDate?: string;
  endDate?: string;
  resultSummary: string;
  errorMessage?: string;
  createdByUserId: string;
  scheduledJobId: string;
  createdAt: string;
}

export interface GetAllSchedulesResponse {
  data: Schedule[];
  message: string;
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

export interface GetScheduleResponse {
  data: Schedule;
  message: string;
}

export interface GetScheduleHistoryResponse {
  data: ScheduleHistory[];
  message: string;
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

export interface CreateScheduleResponse {
  data: Schedule;
  message: string;
}

export interface UpdateScheduleResponse {
  data: Schedule;
  message: string;
}

export interface DeleteScheduleResponse {
  message: string;
}

export const useSchedulersApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  const getMinimumIntervalMinutes = useCallback(async (workspaceId: string): Promise<number> => {
    // Scheduling and this read route use the core API in both editions.
    const { data } = await apiClient.get<{ entitlements?: { minIntervalSeconds?: number } }>(
      `/billing/subscriptions/status/${workspaceId}`,
      { skipToast: true },
    );
    const seconds = data.entitlements?.minIntervalSeconds;
    if (typeof seconds !== 'number' || !Number.isSafeInteger(seconds) || seconds <= 0) {
      throw new Error('Workspace minimum scheduling interval is unavailable');
    }
    return Math.ceil(seconds / 60);
  }, [apiClient]);

  const getAllSchedules = useCallback(async (page = 1, limit = 20): Promise<GetAllSchedulesResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    // TODO: Add Sentry breadcrumb for schedule list fetch
    const response = await apiClient.get<GetAllSchedulesResponse>(
      `/workspaces/${workspaceId}/schedules?page=${page}&limit=${limit}`
    );
    return response.data;
  }, [apiClient, isAuthReady]);

  const getSchedule = useCallback(async (scheduleId: string): Promise<GetScheduleResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.get<GetScheduleResponse>(
      `/workspaces/${workspaceId}/schedules/${scheduleId}`
    );
    return response.data;
  }, [apiClient, isAuthReady]);

  const getScheduleHistory = useCallback(async (
    scheduleId: string,
    page = 1,
    limit = 20
  ): Promise<GetScheduleHistoryResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.get<GetScheduleHistoryResponse>(
      `/workspaces/${workspaceId}/schedules/${scheduleId}/history?page=${page}&limit=${limit}`
    );
    return response.data;
  }, [apiClient, isAuthReady]);

  const createSchedule = useCallback(async (data: CreateScheduleRequest): Promise<CreateScheduleResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    // TODO: Add PostHog event tracking for schedule creation
    // TODO: Add Sentry breadcrumb for schedule creation
    const response = await apiClient.post<CreateScheduleResponse>(
      `/workspaces/${workspaceId}/schedules`,
      data
    );
    return response.data;
  }, [apiClient, isAuthReady]);

  const updateSchedule = useCallback(async (
    scheduleId: string,
    data: UpdateScheduleRequest
  ): Promise<UpdateScheduleResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    // TODO: Add PostHog event tracking for schedule updates
    // TODO: Add Sentry breadcrumb for schedule update
    const response = await apiClient.put<UpdateScheduleResponse>(
      `/workspaces/${workspaceId}/schedules/${scheduleId}`,
      data
    );
    return response.data;
  }, [apiClient, isAuthReady]);

  const deleteSchedule = useCallback(async (scheduleId: string): Promise<DeleteScheduleResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    // TODO: Add PostHog event tracking for schedule deletion
    // TODO: Add Sentry breadcrumb for schedule deletion
    const response = await apiClient.delete<DeleteScheduleResponse>(
      `/workspaces/${workspaceId}/schedules/${scheduleId}`
    );
    return response.data;
  }, [apiClient, isAuthReady]);

  /**
   * Gets schedules for a specific table.
   * 
   * NOTE: This currently fetches all schedules and filters client-side, which is inefficient.
   * TODO: Request backend to add tableInstanceId query parameter to /schedules endpoint
   *       or create a dedicated endpoint: GET /workspaces/:id/tables/:tableId/schedules
   *       This will improve performance as the number of schedules grows.
   */
  const getSchedulesByTableId = useCallback(async (tableId: string): Promise<Schedule[]> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    // Filter on the server: a client-side filter over the first 100 schedules missed
    // tables whose schedule wasn't on that page.
    const response = await apiClient.get<GetAllSchedulesResponse>(
      `/workspaces/${workspaceId}/schedules?page=1&limit=100&tableInstanceId=${encodeURIComponent(tableId)}`
    );
    return response.data.data;
  }, [apiClient, isAuthReady]);

  return useMemo(() => ({
    getMinimumIntervalMinutes,
    getAllSchedules,
    getSchedule,
    getScheduleHistory,
    createSchedule,
    updateSchedule,
    deleteSchedule,
    getSchedulesByTableId,
    isAuthReady,
  }), [getMinimumIntervalMinutes, getAllSchedules, getSchedule, getScheduleHistory, createSchedule, updateSchedule, deleteSchedule, getSchedulesByTableId, isAuthReady]);
};
