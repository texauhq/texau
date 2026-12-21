/**
 * @fileoverview Error Formatting Utilities
 *
 * This module provides utilities for formatting API and frontend errors into
 * user-friendly messages for toast notifications. It handles error message
 * transformation, status code mapping, and determines when errors should be displayed.
 */

import { toast } from "@repo/design-system/components/ui/sonner";

/**
 * API Error structure from the API client
 */
export interface ApiError {
  message: string;
  status: number;
  code?: string;
}

/**
 * Options for controlling toast behavior
 */
interface ToastOptions {
  skipToast?: boolean;
}

/**
 * Maps HTTP status codes to user-friendly error messages
 *
 * @param status - HTTP status code
 * @returns User-friendly error message for the status code
 */
export const getStatusCodeMessage = (status: number): string => {
  // Authentication errors
  if (status === 401) {
    return "Authentication required. Please sign in again.";
  }
  if (status === 403) {
    return "You do not have permission to perform this action.";
  }

  // Client errors (4xx)
  if (status === 404) {
    return "Resource not found.";
  }
  if (status === 400) {
    return "Invalid request. Please check your input.";
  }
  if (status === 409) {
    return "This action conflicts with existing data.";
  }
  if (status === 422) {
    return "Validation failed. Please check your input.";
  }
  if (status === 429) {
    return "Too many requests. Please try again later.";
  }
  if (status >= 400 && status < 500) {
    return "Request failed. Please check your input and try again.";
  }

  // Server errors (5xx)
  if (status === 500) {
    return "Something went wrong. Please try again.";
  }
  if (status === 502 || status === 503) {
    return "Service temporarily unavailable. Please try again later.";
  }
  if (status === 504) {
    return "Request timed out. Please try again.";
  }
  if (status >= 500) {
    return "Server error. Please try again later.";
  }

  // Network errors (status: 0)
  if (status === 0) {
    return "Connection failed. Please check your internet.";
  }

  // Default fallback
  return "An unexpected error occurred. Please try again.";
};

/**
 * Returns the API error message as-is, without any modifications
 *
 * The API error message is displayed exactly as received from the backend.
 * If no message is provided, falls back to a generic message based on HTTP status code.
 *
 * @param error - API error object
 * @returns API error message (unmodified) or status-based fallback
 */
export const formatErrorMessage = (error: ApiError): string => {
  const { message, status } = error;

  // If API provided a message, return it as-is
  if (message && message.trim().length > 0) {
    return message;
  }

  // If no message provided, use status-based fallback
  return getStatusCodeMessage(status);
};

/**
 * Determines if an error should show a toast notification
 *
 * @param error - The error object
 * @param options - Toast control options
 * @returns True if toast should be shown
 */
export const shouldShowToast = (error: unknown, options?: ToastOptions): boolean => {
  // Check if toast is explicitly disabled
  if (options?.skipToast) {
    return false;
  }

  // Always show toast for errors by default
  return true;
};

/**
 * Type guard to check if an error is an ApiError
 *
 * @param error - Unknown error object
 * @returns True if error is an ApiError
 */
export const isApiError = (error: unknown): error is ApiError => {
  return (
    typeof error === "object" &&
    error !== null &&
    "status" in error &&
    "message" in error &&
    typeof (error as ApiError).status === "number" &&
    typeof (error as ApiError).message === "string"
  );
};

/**
 * Formats any error (API or frontend) for display
 * Handles both ApiError objects and regular Error objects
 *
 * @param error - Any error type
 * @returns Formatted error message
 */
export const formatAnyError = (error: unknown): string => {
  // Handle ApiError
  if (isApiError(error)) {
    return formatErrorMessage(error);
  }

  // Handle Error objects
  if (error instanceof Error) {
    let message = error.message;

    // Remove technical prefixes
    message = message.replace(/^(Error|Exception):\s*/i, "");

    // Capitalize and add punctuation
    if (message.length > 0) {
      message = message.charAt(0).toUpperCase() + message.slice(1);
      if (!/[.!?]$/.test(message)) {
        message += ".";
      }
    }

    return message || "An error occurred. Please try again.";
  }

  // Handle string errors
  if (typeof error === "string") {
    let message = error.trim();
    if (message.length > 0) {
      message = message.charAt(0).toUpperCase() + message.slice(1);
      if (!/[.!?]$/.test(message)) {
        message += ".";
      }
      return message;
    }
  }

  // Fallback for unknown error types
  return "An unexpected error occurred. Please try again.";
};

/**
 * Generic error handler that displays any error as a toast
 * Works with API errors, Error objects, strings, or unknown types
 *
 * @param error - Any error type
 * @param options - Optional toast control options
 *
 * @example
 * ```typescript
 * try {
 *   validateEmail(email);
 * } catch (error) {
 *   showErrorToast(error);
 * }
 * ```
 */
export const showErrorToast = (error: unknown, options?: ToastOptions): void => {
  if (!shouldShowToast(error, options)) {
    return;
  }

  const formattedMessage = formatAnyError(error);
  toast.error(formattedMessage);
};
