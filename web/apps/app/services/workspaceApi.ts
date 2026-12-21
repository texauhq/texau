/**
 * @fileoverview Workspace API Service
 *
 * This module provides API functions for managing workspaces including
 * updating workspace information.
 */

import { useCallback } from 'react';
import { useApiClient } from '@/hooks/useApiClient';

/**
 * Request payload for updating workspace name
 */
export interface UpdateWorkspaceRequest {
    name: string;
}

/**
 * Response for workspace update operations
 */
export interface UpdateWorkspaceResponse {
    message: string;
    data: {
        id: string;
        name: string;
        orgId: string;
        updatedAt: string;
    };
}

/**
 * Hook for workspace-related API operations
 *
 * Provides methods for:
 * - Updating workspace name
 * - Future workspace management operations
 *
 * @returns Object containing workspace API methods and loading states
 *
 * @example
 * ```typescript
 * const { updateWorkspaceName, isAuthReady } = useWorkspaceApi();
 * 
 * // Update workspace name
 * const handleUpdate = async () => {
 *   try {
 *     const response = await updateWorkspaceName('workspace-123', { name: 'New Name' });
 *     console.log('Workspace updated:', response);
 *   } catch (error) {
 *     console.error('Update failed:', error);
 *   }
 * };
 * ```
 */
export const useWorkspaceApi = () => {
    const { apiClient, isAuthReady } = useApiClient();

    /**
     * Update workspace name
     *
     * @param workspaceId - The ID of the workspace to update
     * @param data - The update payload containing the new name
     * @returns Promise resolving to the update response
     * @throws {Error} When authentication is not ready or API request fails
     *
     * @example
     * ```typescript
     * const response = await updateWorkspaceName('workspace-123', { name: 'My New Workspace' });
     * ```
     */
    const updateWorkspaceName = useCallback(
        async (workspaceId: string, data: UpdateWorkspaceRequest): Promise<UpdateWorkspaceResponse> => {
            if (!isAuthReady) {
                throw new Error('Authentication is not ready');
            }

            if (!workspaceId) {
                throw new Error('Workspace ID is required');
            }

            if (!data.name || data.name.trim().length === 0) {
                throw new Error('Workspace name cannot be empty');
            }

            try {
                const endpoint = `/workspaces/${workspaceId}`;
                const response = await apiClient.put<UpdateWorkspaceResponse>(endpoint, data);
                return response.data;
            } catch (error: unknown) {
                // Parse API error response and provide user-friendly messages
                const errorMessage =
                    error instanceof Error
                        ? error.message
                        : (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string')
                            ? error.message
                            : 'Failed to update workspace name';

                // Handle specific error cases
                if (errorMessage.toLowerCase().includes('already exists') ||
                    errorMessage.toLowerCase().includes('already taken') ||
                    errorMessage.toLowerCase().includes('duplicate')) {
                    throw new Error('A workspace with this name already exists. Please choose a different name.');
                }

                if (errorMessage.toLowerCase().includes('permission') ||
                    errorMessage.toLowerCase().includes('unauthorized')) {
                    throw new Error('You do not have permission to update this workspace.');
                }

                if (errorMessage.toLowerCase().includes('not found')) {
                    throw new Error('Workspace not found.');
                }

                // Throw the original error message or a generic one
                throw new Error(errorMessage);
            }
        },
        [apiClient, isAuthReady]
    );

    return {
        updateWorkspaceName,
        isAuthReady,
    };
};
