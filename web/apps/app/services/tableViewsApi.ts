import { useApiClient } from "@/hooks/useApiClient";
import { useCallback } from "react";
import type {
  SaveTableViewRequest,
  TableViewResponse,
  TableViewsResponse,
} from "./types";

/**
 * API service functions for saved table views.
 * A view is a stored filter+sort bundle, not a data snapshot.
 */
export const useTableViewsApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  const getTableViews = useCallback(
    async (tableId: string): Promise<TableViewsResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.get<TableViewsResponse>(
        `/tables/${tableId}/views`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  const createTableView = useCallback(
    async (
      tableId: string,
      body: SaveTableViewRequest,
    ): Promise<TableViewResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.post<TableViewResponse>(
        `/tables/${tableId}/views`,
        body,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  const updateTableView = useCallback(
    async (
      tableId: string,
      viewId: string,
      body: SaveTableViewRequest,
    ): Promise<TableViewResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.put<TableViewResponse>(
        `/tables/${tableId}/views/${viewId}`,
        body,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  const deleteTableView = useCallback(
    async (tableId: string, viewId: string): Promise<{ message: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.delete<{ message: string }>(
        `/tables/${tableId}/views/${viewId}`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  return { getTableViews, createTableView, updateTableView, deleteTableView };
};
