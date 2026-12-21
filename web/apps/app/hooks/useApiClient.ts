"use client";

import { useStableAuth } from "@repo/auth/client";
import { useEffect, useMemo, useRef } from "react";
import { useSelector } from "react-redux";
import { env } from "@/env";
import {
  captureApiErrorWithContext,
  trackApiPerformance,
  type HttpMethod,
} from "@repo/observability/api";
import { addBreadcrumb } from "@sentry/nextjs";
import { selectActiveWorkspaceOrganizationId } from "@/store/selectors";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { toast } from '@repo/design-system/components/ui/sonner';
import { formatErrorMessage } from "@/utils/errorFormatter";

interface ApiClientOptions {
  baseUrl?: string;
}

interface ApiResponse<T = unknown> {
  data: T;
  status: number;
  message?: string;
}

interface ApiError {
  message: string;
  status: number;
  code?: string;
  data?: any; // Preserve full error response data
}

/**
 * Extended RequestInit interface with skipToast option
 * for controlling automatic error toast notifications
 */
interface ApiRequestOptions extends RequestInit {
  /** Set to true to prevent automatic error toast notification */
  skipToast?: boolean;
}

export const useApiClient = (options: ApiClientOptions = {}) => {
  const { getToken, isAuthReady, isSignedIn } = useStableAuth();
  const { baseUrl = env.NEXT_PUBLIC_API_URL } = options;
  const getTokenRef = useRef(getToken);
  // Keep the ref in sync synchronously during render — updating only in the effect below leaves
  // a brief stale window between commit and effect execution where a handler firing right after
  // commit could read the previous getToken. The effect stays as a backstop.
  getTokenRef.current = getToken;

  useEffect(() => {
    getTokenRef.current = getToken;
  }, [getToken]);

  // Get organisation ID from Redux (workspace ID is read from localStorage on each request)
  const organisationId = useSelector(selectActiveWorkspaceOrganizationId);

  const apiClient = useMemo(() => {
    const makeRequest = async <T = unknown>(
      endpoint: string,
      requestOptions: ApiRequestOptions = {}
    ): Promise<ApiResponse<T>> => {
      const method = (requestOptions.method || "GET").toUpperCase() as HttpMethod;
      const startTime = performance.now();

      // Validate baseUrl inside the request function to avoid conditional hooks
      if (!baseUrl) {
        throw new Error("NEXT_PUBLIC_API_URL is not set. Please add it to your .env.local file.");
      }

      // Wait for auth to be ready
      if (!isAuthReady) {
        const error = new Error("Authentication is not ready");
        throw error;
      }

      // Check if user is signed in
      if (!isSignedIn) {
        const error = new Error("User is not authenticated");
        throw error;
      }

      // Get the session token - always gets the latest token without causing rerenders
      const token = await getTokenRef.current();
      if (!token) {
        const error = new Error("Unable to get authentication token");
        throw error;
      }

      const url = `${baseUrl}${endpoint}`;

      try {
        const isFormData = requestOptions.body instanceof FormData;

        // Helper to check if headers have Content-Type
        const hasContentType = (headers: HeadersInit | undefined): boolean => {
          if (!headers) return false;
          if (headers instanceof Headers) {
            return headers.has("Content-Type");
          }
          if (Array.isArray(headers)) {
            return headers.some(([key]) => key.toLowerCase() === "content-type");
          }
          return "Content-Type" in headers || "content-type" in headers;
        };

        const headers: Record<string, string> = {
          ...(requestOptions.headers instanceof Headers
            ? Object.fromEntries(requestOptions.headers.entries())
            : Array.isArray(requestOptions.headers)
            ? Object.fromEntries(requestOptions.headers)
            : requestOptions.headers || {}),
          Authorization: `Bearer ${token}`,
        };

        // Only set Content-Type for non-FormData requests
        // For FormData, browser will set Content-Type with boundary automatically
        if (!isFormData && !hasContentType(requestOptions.headers)) {
          headers["Content-Type"] = "application/json";
        }

        // Read workspace ID fresh from localStorage on each request
        // This ensures we always use the latest workspace, even if React state hasn't updated yet
        const currentWorkspaceId = getWorkspaceFromStorage();
        if (currentWorkspaceId) {
          headers["X-Workspace-Id"] = currentWorkspaceId;
        }

        // For organisation ID, use the Redux value (derived from active workspace)
        if (organisationId) {
          headers["X-Organisation-Id"] = organisationId;
        }

        const response = await fetch(url, {
          ...requestOptions,
          headers,
        });

        const durationMs = performance.now() - startTime;

        // Track API performance
        trackApiPerformance(endpoint, method, durationMs, response.status);

        if (!response.ok) {
          const errorData = await response.json().catch(() => ({}));
          const apiError: ApiError = {
            // Backend HandleError sends { error, code }; other routes send { message }.
            message:
              errorData.message ||
              (typeof errorData.error === "string" ? errorData.error : "") ||
              `HTTP ${response.status}: ${response.statusText}`,
            status: response.status,
            code: errorData.code,
            data: errorData, // Preserve full error response data
          };

          // Capture API error with full context
          captureApiErrorWithContext(new Error(apiError.message), {
            request: {
              endpoint,
              method,
              body: isFormData ? "[FormData]" : requestOptions.body,
              startTime,
            },
            response: {
              statusCode: response.status,
              body: errorData,
              durationMs,
            },
          });

          // Show automatic error toast unless explicitly disabled
          if (!requestOptions.skipToast) {
            const formattedMessage = formatErrorMessage(apiError);
            toast.error(formattedMessage);
          }

          throw apiError;
        }

        const data = await response.json();

        // Add success breadcrumb
        addBreadcrumb({
          category: "api.success",
          message: `${method} ${endpoint}`,
          level: "info",
          data: {
            status: response.status,
            durationMs: Math.round(durationMs),
          },
        });

        return {
          data,
          status: response.status,
        };
      } catch (error) {
        const durationMs = performance.now() - startTime;

        // If it's already an ApiError (has message + status + optional code), rethrow it (already captured)
        // We check for the specific shape of ApiError to be more precise than just "status" existence
        if (
          typeof error === "object" &&
          error !== null &&
          "status" in error &&
          "message" in error &&
          typeof (error as ApiError).status === "number" &&
          typeof (error as ApiError).message === "string"
        ) {
          throw error;
        }

        // Capture network/unexpected errors
        const errorMessage = error instanceof Error ? error.message : String(error);
        captureApiErrorWithContext(error instanceof Error ? error : new Error(errorMessage), {
          request: {
            endpoint,
            method,
            startTime,
          },
          response: {
            durationMs,
          },
          tags: { error_type: "network_error" },
        });

        const networkError = { message: errorMessage, status: 0 } as ApiError;

        // Show automatic error toast for network errors unless explicitly disabled
        if (!requestOptions.skipToast) {
          const formattedMessage = formatErrorMessage(networkError);
          toast.error(formattedMessage);
        }

        throw networkError;
      }
    };

    return {
      get: <T = unknown>(endpoint: string, options?: ApiRequestOptions) =>
        makeRequest<T>(endpoint, { ...options, method: "GET" }),

      post: <T = unknown>(endpoint: string, data?: unknown, options?: ApiRequestOptions) =>
        makeRequest<T>(endpoint, {
          ...options,
          method: "POST",
          body: data ? (data instanceof FormData ? data : JSON.stringify(data)) : undefined,
        }),

      put: <T = unknown>(endpoint: string, data?: unknown, options?: ApiRequestOptions) =>
        makeRequest<T>(endpoint, {
          ...options,
          method: "PUT",
          body: data ? JSON.stringify(data) : undefined,
        }),

      delete: <T = unknown>(endpoint: string, options?: ApiRequestOptions) =>
        makeRequest<T>(endpoint, { ...options, method: "DELETE" }),

      patch: <T = unknown>(endpoint: string, data?: unknown, options?: ApiRequestOptions) =>
        makeRequest<T>(endpoint, {
          ...options,
          method: "PATCH",
          body: data ? JSON.stringify(data) : undefined,
        }),
    };
  }, [baseUrl, isAuthReady, isSignedIn, organisationId]);

  // Return memoized object to prevent reference changes
  return useMemo(
    () => ({
      apiClient,
      isAuthReady,
      isSignedIn,
    }),
    [apiClient, isAuthReady, isSignedIn]
  );
};
