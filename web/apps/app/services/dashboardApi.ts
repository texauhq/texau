// Workspace table list used by the schedulers page
import { useApiClient } from "@/hooks/useApiClient";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import type { WorkspaceTablesParams, WorkspaceTablesResponse } from "./types";

export const useDashboardApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  const getWorkspaceTables = async (params?: WorkspaceTablesParams): Promise<WorkspaceTablesResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const searchParams = new URLSearchParams();
    if (params?.page) {
      searchParams.set('page', params.page.toString());
    }
    if (params?.limit) {
      searchParams.set('limit', params.limit.toString());
    }
    if (params?.search) {
      searchParams.set('search', params.search);
    }

    const queryString = searchParams.toString();
    const url = `/workspaces/${workspaceId}/tables${queryString ? `?${queryString}` : ''}`;

    const response = await apiClient.get<WorkspaceTablesResponse>(url);
    return response.data;
  };

  return {
    getWorkspaceTables,
    isAuthReady,
  };
};
