/**
 * @fileoverview API Client Service
 *
 * This module provides a centralized HTTP client for making authenticated API requests
 * to the TexAu backend. It handles authentication, error management, and
 * provides a consistent interface for all API operations.
 *
 */

import { env } from "../env";
import { authProvider } from "@/lib/edition";
import type { ApiError, ApiResponse } from "../store/types";
import { expireLocalSession } from "./sessionExpiry";

/**
 * Configuration options for the API client
 */
interface ApiClientOptions {
  /** Base URL for API requests (defaults to dev environment) */
  baseUrl?: string;
  /** Workspace ID to include in X-Workspace-Id header */
  workspaceId?: string;
  /** Organisation ID to include in X-Organisation-Id header */
  organisationId?: string;
}

/**
 * API Client interface providing HTTP methods with type safety
 *
 * This interface defines the contract for making HTTP requests with proper
 * TypeScript generics for response type safety and consistent error handling.
 */
interface ApiClient {
  /** Make a GET request to the specified endpoint */
  get: <T = any>(endpoint: string, options?: RequestInit) => Promise<ApiResponse<T>>;
  /** Make a POST request with optional data payload */
  post: <T = any>(endpoint: string, data?: any, options?: RequestInit) => Promise<ApiResponse<T>>;
  /** Make a PUT request with optional data payload */
  put: <T = any>(endpoint: string, data?: any, options?: RequestInit) => Promise<ApiResponse<T>>;
  /** Make a DELETE request to the specified endpoint */
  delete: <T = any>(endpoint: string, options?: RequestInit) => Promise<ApiResponse<T>>;
  /** Make a PATCH request with optional data payload */
  patch: <T = any>(endpoint: string, data?: any, options?: RequestInit) => Promise<ApiResponse<T>>;
}

function isCoreApi(baseUrl: string | undefined): boolean {
  if (authProvider() !== 'local' || typeof window === 'undefined') {
    return false;
  }
  const core = process.env.NEXT_PUBLIC_API_URL?.replace(/\/$/, '');
  if (!core) {
    return false;
  }
  const used = (baseUrl ?? core).replace(/\/$/, '');
  return used === core;
}

/**
 * Creates a configured API client instance with authentication and error handling
 *
 * This factory function creates an API client that automatically handles:
 * - Bearer token authentication
 * - Error parsing and standardization
 * - Content-Type headers
 * - Response parsing
 *
 * @param token - JWT authentication token for API requests
 * @param options - Optional configuration for base URL, workspace ID, and organisation ID
 * @returns Configured API client instance
 *
 * @example
 * ```typescript
 * // Uses NEXT_PUBLIC_API_URL from environment by default
 * const apiClient = createApiClient('jwt-token-here');
 *
 * // Or override with custom base URL and context headers
 * const apiClient = createApiClient('jwt-token-here', {
 *   baseUrl: 'https://custom-api.example.com/v1',
 *   workspaceId: 'workspace-123',
 *   organisationId: 'org-456'
 * });
 *
 * const response = await apiClient.get<User>('/users/me');
 * ```
 */
const createApiClient = (token: string, options: ApiClientOptions = {}): ApiClient => {
  const { baseUrl = env.NEXT_PUBLIC_API_URL, workspaceId, organisationId } = options;

  /**
   * Internal function to make HTTP requests with proper error handling
   *
   * @param endpoint - API endpoint path (relative to base URL)
   * @param requestOptions - Additional fetch options
   * @returns Promise resolving to typed API response
   * @throws {ApiError} When request fails or returns error status
   */
  const makeRequest = async <T = any>(
    endpoint: string,
    requestOptions: RequestInit = {}
  ): Promise<ApiResponse<T>> => {
    if (!token) {
      throw new Error("No authentication token available");
    }

    const url = `${baseUrl}${endpoint}`;

    try {
      // Build headers object, handling different HeadersInit types
      const headers: Record<string, string> = {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      };

      // Merge existing headers from requestOptions
      if (requestOptions.headers) {
        if (requestOptions.headers instanceof Headers) {
          requestOptions.headers.forEach((value, key) => {
            headers[key] = value;
          });
        } else if (Array.isArray(requestOptions.headers)) {
          requestOptions.headers.forEach(([key, value]) => {
            headers[key] = value;
          });
        } else {
          Object.assign(headers, requestOptions.headers);
        }
      }

      // Add workspace and organisation context headers if provided
      if (workspaceId) {
        headers["X-Workspace-Id"] = workspaceId;
      }
      if (organisationId) {
        headers["X-Organisation-Id"] = organisationId;
      }

      const response = await fetch(url, {
        ...requestOptions,
        headers,
      });

      if (!response.ok) {
        if (response.status === 401 && isCoreApi(baseUrl)) {
          await expireLocalSession();
        }
        const errorData = await response.json().catch(() => ({}));
        throw {
          message: errorData.message || `HTTP ${response.status}: ${response.statusText}`,
          status: response.status,
          code: errorData.code,
        } as ApiError;
      }

      const data = await response.json();
      return {
        data,
        status: response.status,
      };
    } catch (error) {
      if (error instanceof Error) {
        throw { message: error.message, status: 0 } as ApiError;
      }

      throw error;
    }
  };

  return {
    /** GET request method */
    get: <T = any>(endpoint: string, options?: RequestInit) =>
      makeRequest<T>(endpoint, { ...options, method: "GET" }),

    /** POST request method with JSON body */
    post: <T = any>(endpoint: string, data?: any, options?: RequestInit) =>
      makeRequest<T>(endpoint, {
        ...options,
        method: "POST",
        body: data ? JSON.stringify(data) : undefined,
      }),

    /** PUT request method with JSON body */
    put: <T = any>(endpoint: string, data?: any, options?: RequestInit) =>
      makeRequest<T>(endpoint, {
        ...options,
        method: "PUT",
        body: data ? JSON.stringify(data) : undefined,
      }),

    /** DELETE request method */
    delete: <T = any>(endpoint: string, options?: RequestInit) =>
      makeRequest<T>(endpoint, { ...options, method: "DELETE" }),

    /** PATCH request method with JSON body */
    patch: <T = any>(endpoint: string, data?: any, options?: RequestInit) =>
      makeRequest<T>(endpoint, {
        ...options,
        method: "PATCH",
        body: data ? JSON.stringify(data) : undefined,
      }),
  };
};

export { createApiClient };
export type { ApiClient };
