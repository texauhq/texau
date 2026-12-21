// API service functions for templates
import { useApiClient } from "@/hooks/useApiClient";
import { TemplatesResponse, TemplatePreviewResponse } from "./types";

/**
 * Custom hook for templates API operations
 *
 * Provides methods for fetching templates with proper authentication and error handling.
 *
 * @returns Object containing templates API methods and authentication state
 */
export const useTemplateApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Fetches all templates
   *
   * @param options - Optional query parameters (page, limit, search, etc.)
   * @returns Promise resolving to templates response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getTemplates = async (options?: {
    page?: number;
    limit?: number;
    search?: string;
    category?: string;
    difficulty?: "beginner" | "intermediate" | "advanced";
    role?: string;
    goal?: string[];
    isPublic?: boolean;
    getDefault?: boolean;
    isFavorite?: boolean;
    isFeatured?: boolean;
    workspaceId?: string;
    sortBy?: string;
    sortOrder?: "asc" | "desc";
  }): Promise<TemplatesResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const queryParams = new URLSearchParams();

    if (options?.page) {
      queryParams.append("page", options.page.toString());
    }

    if (options?.limit) {
      queryParams.append("limit", options.limit.toString());
    }

    if (options?.search) {
      queryParams.append("search", options.search);
    }

    if (options?.category) {
      queryParams.append("category", options.category);
    }

    if (options?.difficulty) {
      queryParams.append("difficulty", options.difficulty);
    }

    if (options?.role) {
      queryParams.append("role", options.role);
    }

    if (options?.goal && Array.isArray(options.goal)) {
      // Handle goal as array - append each goal separately
      options.goal.forEach(g => queryParams.append("goal", g));
    }

    if (options?.isPublic !== undefined) {
      queryParams.append("isPublic", options.isPublic.toString());
    }

    if (options?.getDefault !== undefined) {
      queryParams.append("getDefault", options.getDefault.toString());
    }
    if (options?.isFavorite !== undefined) {
      queryParams.append("isFavorite", options.isFavorite.toString());
    }

    if (options?.isFeatured !== undefined) {
      queryParams.append("isFeatured", options.isFeatured.toString());
    }

    if (options?.workspaceId) {
      queryParams.append("workspaceId", options.workspaceId);
    }

    if (options?.sortBy) {
      queryParams.append("sortBy", options.sortBy);
    }

    if (options?.sortOrder) {
      queryParams.append("sortOrder", options.sortOrder);
    }

    const endpoint = `/templates${queryParams.toString() ? `?${queryParams.toString()}` : ""}`;
    const response = await apiClient.get<TemplatesResponse>(endpoint);
    return response.data;
  };

  /**
   * Fetches a single template by ID
   *
   * @param templateId - Unique template identifier
   * @returns Promise resolving to template response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getTemplate = async (templateId: string): Promise<TemplatesResponse["data"][0]> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    // API returns template directly, apiClient.get wraps it in { data: ... }
    const response = await apiClient.get<TemplatesResponse["data"][0]>(`/templates/${templateId}`);
    return response.data;
  };

  /**
   * Fetches template preview data including columns and preview table data
   *
   * @param templateId - Unique template identifier
   * @returns Promise resolving to template preview response with graphStructure, columns, and tableData
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getTemplatePreview = async (templateId: string): Promise<TemplatePreviewResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.get<TemplatePreviewResponse>(
      `/templates/${templateId}/preview`
    );
    return response.data;
  };

  /**
   * Clones a template to a workspace
   *
   * @param templateId - Unique template identifier to clone
   * @param cloneData - Clone request data containing workspaceId, name, and description
   * @returns Promise resolving to cloned template response with table ID
   * @throws {Error} When authentication is not ready or API request fails
   */
  const cloneTemplate = async (
    templateId: string,
    cloneData: {
      workspaceId: string;
      name?: string;
      description?: string;
    }
  ): Promise<{
    table_instance_id: string;
    workbook_id?: string;
  }> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.post<{
      table_instance_id: string;
      workbook_id?: string;
    }>(`/templates/${templateId}/clone`, cloneData);
    return response.data;
  };

  /**
   * Toggle favorite status for a template
   *
   * @param itemId - The template ID
   * @param itemType - The item type (e.g., "table_template")
   * @returns Promise resolving to favorite response with isFavorite status
   * @throws {Error} When authentication is not ready or API request fails
   */
  const toggleFavorite = async (
    itemId: string,
    itemType: string = "table_template"
  ): Promise<{
    isFavorite: boolean;
    message: string;
  }> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.put<{
      isFavorite: boolean;
      message: string;
    }>("/favorites", {
      itemId,
      itemType,
    });
    return response.data;
  };

  return {
    getTemplates,
    getTemplate,
    getTemplatePreview,
    cloneTemplate,
    toggleFavorite,
    isAuthReady,
  };
};
