/**
 * @fileoverview Users API Service
 *
 * This module provides API functions for managing user data and authentication.
 * It handles fetching current user information, workspace associations, and
 * organization memberships with proper authentication and error handling.
 *
 */

import { useApiClient } from "@/hooks/useApiClient";

/**
 * Workspace data structure
 */
export interface Workspace {
  /** Unique workspace identifier */
  id: string;
  /** Workspace name */
  name: string;
  /** Member count, when the backend sends it */
  memberCount?: number;
  /** ISO time the user last opened the workspace; null when never recorded */
  lastOpened?: string | null;
}

/**
 * Organization data structure
 */
export interface Organization {
  /** Unique organization identifier */
  id: string;
  /** Organization name */
  name: string;
  /** Organization slug */
  slug: string;
}

/**
 * Complete user data structure
 */
export interface User {
  /** Unique user identifier */
  id: string;
  /** User email address */
  email: string;
  /** User's first name */
  firstName: string;
  /** User's last name */
  lastName: string;
  /** Array of workspaces the user belongs to */
  Workspace: Workspace[];
  /** Array of organizations the user belongs to */
  organization: Organization[];
  /** Array of available workspaces the user can access (includes orgId) */
  availableWorkspaces?: Array<{
    id: string;
    name: string;
    orgId: string;
  }>;
}

/**
 * API response structure for user endpoint
 */
export interface UserResponse {
  /** Response message */
  message: string;
  /** User data */
  data: User;
}

/**
 * Query parameters for users API requests
 */
export interface UsersParams {
  /** Array of related data to include in response */
  include?: string[];
}

/**
 * Update user request body
 */
export interface UpdateUserRequest {
  /** User settings object */
  settings?: Record<string, any>;
  /** Whether user has completed onboarding */
  isOnboarded?: boolean;
  /** User's first name */
  firstName?: string;
  /** User's last name */
  lastName?: string;
  /** User's avatar URL */
  avatarUrl?: string;
  /** Answers from the unauthenticated onboarding questionnaire */
  onboardingAnswers?: Record<string, unknown>;
}

/**
 * Custom hook for users API operations
 *
 * Provides methods for fetching current user information including
 * workspace associations and organization memberships with proper
 * authentication and error handling.
 *
 * @returns Object containing users API methods and authentication state
 *
 * @example
 * ```typescript
 * const { getCurrentUser, isAuthReady } = useUsersApi();
 *
 * useEffect(() => {
 *   if (isAuthReady) {
 *     getCurrentUser({ include: ['workspaces', 'organizations'] })
 *       .then(response => console.log(response.data))
 *       .catch(error => console.error('Failed to fetch user:', error));
 *   }
 * }, [isAuthReady]);
 * ```
 */
export const useUsersApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Fetches current user information
   *
   * @param params - Optional query parameters for including related data
   * @param params.include - Array of related data to include (e.g., 'workspaces', 'organizations')
   * @returns Promise resolving to user response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * // Fetch basic user info
   * const user = await getCurrentUser();
   *
   * // Fetch user with workspaces and organizations
   * const userWithRelations = await getCurrentUser({
   *   include: ['workspaces', 'organizations']
   * });
   * ```
   */
  const getCurrentUser = async (params: UsersParams = {}): Promise<UserResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const queryParams = new URLSearchParams();

    if (params.include) {
      params.include.forEach((field) => queryParams.append("include", field));
    }

    const endpoint = `/users/me${queryParams.toString() ? `?${queryParams.toString()}` : ""}`;

    const response = await apiClient.get<UserResponse>(endpoint);
    return response.data;
  };

  /**
   * Updates current user information
   *
   * @param userData - User data to update
   * @returns Promise resolving to user response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * // Mark user as onboarded
   * await updateCurrentUser({ isOnboarded: true });
   *
   * // Update user name
   * await updateCurrentUser({
   *   firstName: 'John',
   *   lastName: 'Doe'
   * });
   * ```
   */
  const updateCurrentUser = async (userData: UpdateUserRequest): Promise<UserResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.put<UserResponse>("/users/me", userData);
    return response.data;
  };

  /**
   * Sends a POST request to /auth/clerk to authenticate a user using a Clerk token.
   *
   * @param data - Object containing Clerk token and user details.
   * @param data.token - The Clerk authentication token (string)
   * @param data.firstName - The user's first name (string)
   * @param data.lastName - The user's last name (string)
   * @returns Promise resolving to the API response data
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * await backendAuthFlow({
   *   token: 'clerk-token-here',
   *   firstName: 'Jane',
   *   lastName: 'Smith'
   * });
   * ```
   */
  const backendAuthFlow = async ({
    token,
    firstName,
    lastName,
  }: {
    token: string;
    firstName: string;
    lastName: string;
  }): Promise<any> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }
    const response = await apiClient.post("/auth/clerk", {
      token,
      firstName,
      lastName,
    });
    return response.data;
  };

  return {
    getCurrentUser,
    updateCurrentUser,
    backendAuthFlow,
    isAuthReady,
  };
};
