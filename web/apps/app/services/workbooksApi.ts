"use client";

import { useApiClient } from "@/hooks/useApiClient";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { useCallback, useMemo } from "react";
import { toast } from "@repo/design-system/components/ui/sonner";
import type { Workbook, WorkbookListResponse } from "./types";

type WorkbookApiError = {
  code?: string;
  message?: string;
  status?: number;
  data?: {
    message?: string;
  };
};

function unwrapEnvelope<T>(payload: unknown): T {
  if (!payload || typeof payload !== "object") return payload as T;
  if (!("data" in payload)) return payload as T;

  // Only unwrap when server uses an envelope like `{ data: ... }`.
  // Do NOT unwrap APIs whose *actual* response contains `data` + other keys (e.g. pagination).
  const keys = Object.keys(payload as Record<string, unknown>);
  if (keys.length === 1) {
    return (payload as { data: T }).data;
  }
  return payload as T;
}

function remapCreateWorkbookError(error: WorkbookApiError): WorkbookApiError {
  if (error.code !== "QUOTA_EXCEEDED") {
    return error;
  }

  const sourceMessage = error.message ?? error.data?.message ?? "";
  const tableLimitMatch = sourceMessage.match(/\((\d+)\/(\d+)\)/);
  const limitText = tableLimitMatch ? `${tableLimitMatch[1]}/${tableLimitMatch[2]}` : null;

  return {
    ...error,
    code: "WORKBOOK_LIMIT_REACHED",
    message: limitText
      ? `You've reached the maximum table limit (${limitText}) on your current plan. Upgrade your plan or delete an existing table to create a new workbook.`
      : "You've reached the maximum table limit on your current plan. Upgrade your plan or delete an existing table to create a new workbook.",
  };
}

export interface ListWorkbooksParams {
  page?: number;
  limit?: number;
  search?: string;
  isFavorite?: boolean;
}

export interface CreateWorkbookRequest {
  name: string;
  description?: string;
  tableName?: string;
  settings?: Record<string, unknown>;
}

export interface UpdateWorkbookRequest {
  name?: string;
  description?: string;
  isActive?: boolean;
  settings?: Record<string, unknown>;
}

export const useWorkbooksApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  const getWorkspaceId = useCallback((): string => {
    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }
    return workspaceId;
  }, []);

  const listWorkbooks = useCallback(
    async (params: ListWorkbooksParams = {}): Promise<WorkbookListResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const query = new URLSearchParams();
      if (params.page != null) query.set("page", String(params.page));
      if (params.limit != null) query.set("limit", String(params.limit));
      if (params.search) query.set("search", params.search);
      if (params.isFavorite !== undefined) query.set("isFavorite", String(params.isFavorite));

      const queryString = query.toString();
      const response = await apiClient.get<WorkbookListResponse | { data: WorkbookListResponse }>(
        `/workbooks${queryString ? `?${queryString}` : ""}`,
      );
      return unwrapEnvelope<WorkbookListResponse>(response.data);
    },
    [apiClient, isAuthReady],
  );

  const getWorkbook = useCallback(
    async (workbookId: string, opts?: { includeTables?: boolean; skipNotFoundToast?: boolean }): Promise<Workbook> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const query = new URLSearchParams();
      if (opts?.includeTables) query.set("includeTables", "true");
      const queryString = query.toString();

      try {
        const response = await apiClient.get<Workbook | { data: Workbook }>(
          `/workbooks/${workbookId}${queryString ? `?${queryString}` : ""}`,
          { skipToast: true },
        );
        return unwrapEnvelope<Workbook>(response.data);
      } catch (e: unknown) {
        const err = e as { status?: number; message?: string };
        if (err?.status === 404 && !opts?.skipNotFoundToast) {
          toast.error("Workbook not found", { id: `workbook-not-found-${workbookId}` });
        }
        throw e;
      }
    },
    [apiClient, isAuthReady],
  );

  const createWorkbook = useCallback(
    async (
      data: CreateWorkbookRequest,
      opts?: { createDefaultTable?: boolean; createDefaults?: boolean },
    ): Promise<Workbook> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const workspaceId = getWorkspaceId();
      // `createDefaultTable: false` opts out of the backend auto-provisioning a default table —
      // Guided Setup creates the table only when the user picks an option.
      // `createDefaultTable: true, createDefaults: false` is the other shape: create the default
      // table but skip its default column + row (so Guided Setup's tour path can reuse/rename
      // that empty table instead of creating a second one, since the tour fills it itself, e.g.
      // Lead Search).
      const query = new URLSearchParams();
      if (opts?.createDefaultTable !== undefined) query.set("createDefaultTable", String(opts.createDefaultTable));
      if (opts?.createDefaults !== undefined) query.set("createDefaults", String(opts.createDefaults));
      const queryString = query.toString();
      try {
        const response = await apiClient.post<Workbook | { data: Workbook }>(
          `/workbooks${queryString ? `?${queryString}` : ""}`,
          { ...data, workspaceId },
          { skipToast: true },
        );
        const result = unwrapEnvelope<Workbook>(response.data);
        // If id is missing the envelope wasn't unwrapped (e.g. response has extra keys like `message`)
        if (!("id" in result)) {
          return (result as unknown as { data: Workbook }).data;
        }
        return result;
      } catch (error) {
        throw remapCreateWorkbookError(error as WorkbookApiError);
      }
    },
    [apiClient, getWorkspaceId, isAuthReady],
  );

  const updateWorkbook = useCallback(
    async (workbookId: string, data: UpdateWorkbookRequest, options?: { skipToast?: boolean }): Promise<Workbook> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.patch<Workbook | { data: Workbook }>(
        `/workbooks/${workbookId}`,
        data,
        { skipToast: options?.skipToast ?? false },
      );
      return unwrapEnvelope<Workbook>(response.data);
    },
    [apiClient, isAuthReady],
  );

  /**
   * Delete one or more workbooks in a single request. The backend exposes a bulk
   * `DELETE /workbooks` endpoint that takes `{ workbookIds }` in the body and handles both the
   * single- and multi-workbook cases.
   */
  const deleteWorkbooks = useCallback(
    async (workbookIds: string[]): Promise<{ message?: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      try {
        const response = await apiClient.delete<{ message?: string }>(`/workbooks`, {
          body: JSON.stringify({ workbookIds }),
          skipToast: true,
        });
        return response.data;
      } catch (e: unknown) {
        const err = e as { status?: number };
        if (err?.status === 403) {
          toast.error(
            workbookIds.length > 1
              ? "You don't have permission to delete one or more of these workbooks"
              : "You don't have permission to delete this workbook",
          );
        }
        throw e;
      }
    },
    [apiClient, isAuthReady],
  );

  const deleteWorkbook = useCallback(
    (workbookId: string): Promise<{ message?: string }> => deleteWorkbooks([workbookId]),
    [deleteWorkbooks],
  );

  const toggleFavorite = useCallback(
    async (workbookId: string): Promise<void> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      await apiClient.put("/favorites", { itemId: workbookId, itemType: "workbook" }, { skipToast: true });
    },
    [apiClient, isAuthReady],
  );

  const reorderTables = useCallback(
    async (
      workbookId: string,
      tableOrders: Array<{ tableId: string; order: number }>,
    ): Promise<{ message?: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.patch<{ message?: string }>(
        `/workbooks/${workbookId}/tables/reorder`,
        { tableOrders },
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  return useMemo(
    () => ({
      listWorkbooks,
      getWorkbook,
      createWorkbook,
      updateWorkbook,
      deleteWorkbook,
      deleteWorkbooks,
      toggleFavorite,
      reorderTables,
      isAuthReady,
    }),
    [
      createWorkbook,
      deleteWorkbook,
      deleteWorkbooks,
      getWorkbook,
      listWorkbooks,
      reorderTables,
      toggleFavorite,
      updateWorkbook,
      isAuthReady,
    ],
  );
};

