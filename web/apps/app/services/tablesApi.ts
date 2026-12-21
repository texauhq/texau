/**
 * @fileoverview Tables API Service
 *
 * This module provides API functions for managing tables.
 * It handles CRUD operations for tables including create, read, update, delete,
 * clone, and other table-related operations.
 *
 * API Endpoints:
 * - GET    /workspaces/:workspaceId/tables - List tables
 * - GET    /tables/:tableId - Get single table
 * - POST   /tables - Create table
 * - PATCH  /tables/:tableId - Update table (rename)
 * - DELETE /workspaces/:workspaceId/tables/:tableId - Delete table
 * - POST   /tables/:tableId/clone - Clone table
 */

import { useApiClient } from "@/hooks/useApiClient";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { useCallback } from "react";
import type { WorkspaceTableItem, WorkspaceTablesParams, WorkspaceTablesResponse } from "./types";

/**
 * Request body for creating a new table
 */
export interface CreateTableRequest {
    /** Workspace ID where the table will be created */
    workspaceId: string;
    /**
     * Workbook ID where the table will be created.
     *
     * Breaking change: backend now requires every table to belong to a workbook.
     */
    workbookId: string;
    /** Name of the new table */
    name: string;
    /** Optional description for the table */
    description?: string;
    /**
     * When false, the table is created without its default column + row. Guided Setup's
     * CRM / Lead Search flows use this since the chosen data source fills the table itself.
     */
    createDefaults?: boolean;
}

/**
 * Request body for updating a table
 */
export interface UpdateTableRequest {
    /** New name for the table */
    name?: string;
    /** New description for the table */
    description?: string;
    /** Target workbook ID (move table to another workbook) */
    workbookId?: string;
    /** Table settings */
    settings?: Record<string, unknown>;
}

/**
 * Response structure for table operations
 */
export interface TableResponse {
    /** Response data containing the table */
    data: WorkspaceTableItem & {
        /** Table columns (included in single table response) */
        columns?: Array<{
            id: string;
            type: string;
            name: string;
            description: string | null;
            createdAt: string;
            updatedAt: string;
        }>;
    };
}

/**
 * Response structure for delete operation
 */
export interface DeleteTableResponse {
    /** Success message */
    message?: string;
}

/**
 * Response structure for table CSV export jobs
 */
export interface ExportJob {
    id: string;
    workspaceId: string;
    tableId: string;
    userId: string;
    fileName: string;
    status: "PENDING" | "ACTIVE" | "COMPLETED" | "FINISHED" | "FAILED";
    uploadedFilePath?: string | null;
    createdAt: string;
    updatedAt: string;
    totalRecordsInViewCount: number;
    recordsExportedCount: number;
    downloadUrl?: string | null;
    expiresAt?: string | null;
    errorMessage?: string | null;
}

export interface ExportJobApiResponse {
    data: ExportJob;
    message: string;
}

export interface CreateExportBody {
    columnIds?: string[];
    rowIds?: string[];
    filter?: {
        advancedFilter: {
            operator: "and" | "or";
            conditions: { columnId: string; operator: string; value?: string; values?: string[] }[];
            groups?: unknown[];
        };
    };
}

/**
 * Custom hook for tables API operations
 *
 * Provides methods for all table CRUD operations with proper
 * authentication and error handling.
 *
 * @returns Object containing tables API methods and authentication state
 *
 * @example
 * ```typescript
 * const { getTables, createTable, updateTable, deleteTable, isAuthReady } = useTablesApi();
 *
 * // List tables
 * const tables = await getTables({ page: 1, limit: 15 });
 *
 * // Create a table
 * const newTable = await createTable({ workspaceId: 'ws-123', name: 'My Table' });
 *
 * // Rename a table
 * await updateTable('table-123', { name: 'New Name' });
 *
 * // Delete a table
 * await deleteTable('table-123');
 * ```
 */
export const useTablesApi = () => {
    const { apiClient, isAuthReady } = useApiClient();

    /**
     * Get the current workspace ID from storage
     * @throws {Error} When no workspace is selected
     */
    const getWorkspaceId = useCallback((): string => {
        const workspaceId = getWorkspaceFromStorage();
        if (!workspaceId) {
            throw new Error("No workspace selected");
        }
        return workspaceId;
    }, []);

    /**
     * Fetches all tables for the current workspace
     *
     * @param params - Optional query parameters for pagination and filtering
     * @param params.page - Page number (1-indexed)
     * @param params.limit - Number of items per page
     * @param params.search - Search query for filtering tables by name
     * @param params.workbookId - Optional. Filters tables to only those belonging to the specified workbook. Combines with `search` if both are provided.
     * @returns Promise resolving to tables list response
     * @throws {Error} When authentication is not ready or API request fails
     */
    const getTables = useCallback(async (params?: WorkspaceTablesParams): Promise<WorkspaceTablesResponse> => {
        if (!isAuthReady) {
            throw new Error("Authentication is not ready");
        }

        const workspaceId = getWorkspaceId();

        const searchParams = new URLSearchParams();
        if (params?.page) {
            searchParams.set("page", params.page.toString());
        }
        if (params?.limit) {
            searchParams.set("limit", params.limit.toString());
        }
        if (params?.search) {
            searchParams.set("search", params.search);
        }
        if (params?.workbookId) {
            searchParams.set("workbookId", params.workbookId);
        }
        if (params?.sortBy) {
            searchParams.set("sortBy", params.sortBy);
        }
        if (params?.sortOrder) {
            searchParams.set("sortOrder", params.sortOrder);
        }

        const queryString = searchParams.toString();
        const endpoint = `/workspaces/${workspaceId}/tables${queryString ? `?${queryString}` : ""}`;

        const response = await apiClient.get<WorkspaceTablesResponse>(endpoint);
        return response.data;
    }, [apiClient, isAuthReady, getWorkspaceId]);

    /**
     * Fetches a single table by ID
     *
     * @param tableId - The ID of the table to fetch
     * @returns Promise resolving to table response with columns
     * @throws {Error} When authentication is not ready or API request fails
     */
    const getTable = useCallback(async (tableId: string): Promise<TableResponse> => {
        if (!isAuthReady) {
            throw new Error("Authentication is not ready");
        }

        const response = await apiClient.get<TableResponse>(`/tables/${tableId}`);
        return response.data;
    }, [apiClient, isAuthReady]);

    /**
     * Creates a new table
     *
     * @param data - Table creation data
     * @param data.workspaceId - Workspace ID where the table will be created
     * @param data.name - Name of the new table
     * @param data.description - Optional description
     * @returns Promise resolving to the created table
     * @throws {Error} When authentication is not ready or API request fails
     */
    const createTable = useCallback(async (
        data: CreateTableRequest,
        opts?: { createDefaults?: boolean },
    ): Promise<TableResponse> => {
        if (!isAuthReady) {
            throw new Error("Authentication is not ready");
        }

        // `createDefaults: false` creates the table but skips its default column + row — used by
        // Guided Setup's CRM / Lead Search flows, where the chosen data source fills the table itself.
        const body = opts?.createDefaults !== undefined
            ? { ...data, createDefaults: opts.createDefaults }
            : data;

        const response = await apiClient.post<TableResponse>("/tables", body);
        return response.data;
    }, [apiClient, isAuthReady]);

    /**
     * Updates an existing table (rename, description, settings)
     *
     * @param tableId - The ID of the table to update
     * @param data - Update data
     * @param data.name - New name for the table
     * @param data.description - New description
     * @param data.settings - Table settings
     * @returns Promise resolving to the updated table
     * @throws {Error} When authentication is not ready or API request fails
     */
    const updateTable = useCallback(async (tableId: string, data: UpdateTableRequest): Promise<TableResponse> => {
        if (!isAuthReady) {
            throw new Error("Authentication is not ready");
        }

        const response = await apiClient.patch<TableResponse>(`/tables/${tableId}`, data);
        return response.data;
    }, [apiClient, isAuthReady]);

    /**
     * Deletes a table
     *
     * @param tableId - The ID of the table to delete
     * @returns Promise resolving when deletion is complete
     * @throws {Error} When authentication is not ready or API request fails
     */
    const deleteTable = useCallback(async (tableId: string): Promise<DeleteTableResponse> => {
        if (!isAuthReady) {
            throw new Error("Authentication is not ready");
        }

        const workspaceId = getWorkspaceId();

        const response = await apiClient.delete<DeleteTableResponse>(
            `/workspaces/${workspaceId}/tables/${tableId}`
        );
        return response.data;
    }, [apiClient, isAuthReady, getWorkspaceId]);

    /**
     * Duplicates a table (columns, settings, views, and rows) into the same workbook.
     */
    const duplicateTable = useCallback(async (tableId: string): Promise<TableResponse> => {
        if (!isAuthReady) {
            throw new Error("Authentication is not ready");
        }

        const response = await apiClient.post<TableResponse>(`/tables/${tableId}/duplicate`);
        return response.data;
    }, [apiClient, isAuthReady]);

  /**
   * Creates a CSV export job for a table
   *
   * @param tableId - The ID of the table to export
   * @param body - Optional request body (columnIds, rowIds, filter)
   * @returns Promise resolving to the created export job
   * @throws {Error} When authentication is not ready or API request fails
   */
  const createExport = useCallback(async (tableId: string, body?: CreateExportBody): Promise<ExportJob> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const url = `/tables/${tableId}/export`;
    const response = body === undefined
      ? await apiClient.post<ExportJobApiResponse>(url)
      : await apiClient.post<ExportJobApiResponse>(url, body);
    return response.data.data;
  }, [apiClient, isAuthReady]);

  /**
   * Gets the status of a CSV export job
   *
   * @param exportId - The export job ID
   * @returns Promise resolving to the current export job state
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getExportStatus = useCallback(async (exportId: string): Promise<ExportJob> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.get<ExportJobApiResponse>(`/exports/${exportId}`);
    return response.data.data;
  }, [apiClient, isAuthReady]);

    /**
     * Toggle favorite status for a table
     *
     * @param itemId - The table ID
     * @param itemType - The item type (defaults to "table_instance")
     * @returns Promise resolving to favorite response with isFavorite status
     * @throws {Error} When authentication is not ready or API request fails
     */
    const toggleFavorite = useCallback(async (
        itemId: string,
        itemType: string = "table_instance"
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
    }, [apiClient, isAuthReady]);

    return {
        getTables,
        getTable,
        createTable,
        updateTable,
        deleteTable,
        duplicateTable,
        toggleFavorite,
        createExport,
        getExportStatus,
        isAuthReady,
    };
};
