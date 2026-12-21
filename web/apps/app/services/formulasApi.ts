/**
 * @fileoverview Formulas API Service
 *
 * This module provides API functions for formula validation and AI-powered formula generation.
 * It handles formula validation requests and AI formula generation with proper authentication
 * and error handling.
 *
 * @example
 * ```typescript
 * const { validateFormula, generateFormula, isAuthReady } = useFormulasApi();
 *
 * // Validate a formula
 * const result = await validateFormula('table-123', '=SUM({{column-id}})');
 *
 * // Generate formula with AI
 * const generated = await generateFormula({
 *   prompt: 'Get first name from full name',
 *   availableColumns: { 'Full Name': 'column-uuid' },
 *   tableInstanceId: 'table-123'
 * });
 * ```
 */

import { useApiClient } from '@/hooks/useApiClient';
import { useCallback, useMemo } from 'react';

// ============================================================================
// TYPES
// ============================================================================

/**
 * Request payload for formula validation
 */
export interface ValidateFormulaRequest {
  /** The table instance ID */
  tableId: string;
  /** The formula string to validate */
  formula: string;
}

/**
 * Response from formula validation endpoint
 */
export interface ValidateFormulaResponse {
  /** Whether the formula is valid */
  valid: boolean;
  /** Array of validation errors (if valid is false) */
  errors?: Array<{
    /** Error message */
    message: string;
    /** Error code/category */
    code?: string;
    /** Position in formula where error occurred */
    position?: {
      line: number;
      column: number;
    };
  }>;
  /** Optional message from the validation service */
  message?: string;
}

/**
 * Request payload for AI formula generation
 */
export interface GenerateFormulaRequest {
  /** Natural language description of the formula to generate */
  prompt: string;
  /** Map of column names to their IDs */
  availableColumns: Record<string, string>;
  /** The table instance ID */
  table_instance_id: string;
}

/**
 * Response from AI formula generation endpoint
 */
export interface FormulaGenerationErrorDetails {
  message: string;
  suggestions?: string[];
}

/**
 * Extracts a user-facing error message and optional suggestions from plain ApiError
 * objects thrown by useApiClient, axios-style error responses, or native Error instances.
 */
export function extractFormulaGenerationError(
  error: unknown,
  fallbackMessage = 'Failed to generate formula'
): FormulaGenerationErrorDetails {
  if (error && typeof error === 'object') {
    const apiError = error as {
      message?: unknown;
      data?: { message?: unknown; suggestions?: unknown };
      response?: { data?: { message?: unknown; suggestions?: unknown } };
      suggestions?: unknown;
    };

    const rawSuggestions =
      apiError.data?.suggestions ??
      apiError.response?.data?.suggestions ??
      apiError.suggestions;
    const suggestions = Array.isArray(rawSuggestions)
      ? rawSuggestions.filter((item): item is string => typeof item === 'string' && item.length > 0)
      : undefined;

    for (const candidate of [
      apiError.data?.message,
      apiError.response?.data?.message,
      apiError.message,
    ]) {
      if (typeof candidate === 'string' && candidate.trim().length > 0) {
        return { message: candidate, suggestions };
      }
    }

    return { message: fallbackMessage, suggestions };
  }

  return { message: fallbackMessage };
}

export interface GenerateFormulaResponse {
  /** The generated formula string */
  formula: string;
  /** Explanation of how the formula works */
  explanation: string;
  /** Confidence score (0-1) */
  confidence: number;
  /** Column IDs referenced in the formula */
  suggestedPrompts: string[];
}

// ============================================================================
// SERVICE HOOK
// ============================================================================

/**
 * Custom hook for formulas API operations
 *
 * Provides methods for formula validation and AI-powered formula generation
 * with proper authentication and error handling.
 *
 * @returns Object containing formulas API methods and authentication state
 *
 * @example
 * ```typescript
 * const { validateFormula, generateFormula, isAuthReady } = useFormulasApi();
 *
 * useEffect(() => {
 *   if (isAuthReady) {
 *     validateFormula('table-123', '=SUM({{column-id}})')
 *       .then(response => console.log('Valid:', response.data.valid))
 *       .catch(error => console.error('Validation failed:', error));
 *   }
 * }, [isAuthReady]);
 * ```
 */
export const useFormulasApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  // -------------------------------------------------------------------------
  // FORMULA VALIDATION
  // -------------------------------------------------------------------------

  /**
   * Validates a formula for a specific table
   *
   * @param tableId - Table instance identifier
   * @param formula - Formula string to validate
   * @returns Promise resolving to validation response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * const result = await validateFormula('table-123', '=SUM({{column-id}})');
   * if (result.data.valid) {
   *   console.log('Formula is valid!');
   * } else {
   *   console.error('Errors:', result.data.errors);
   * }
   * ```
   */
  const validateFormula = useCallback(
    async (tableId: string, formula: string): Promise<{ data: ValidateFormulaResponse }> => {
      if (!isAuthReady) {
        throw new Error('Authentication is not ready');
      }

      // Transform camelCase to snake_case for the API
      const response = await apiClient.post<{ data: ValidateFormulaResponse; message?: string }>('/formulas/validate', {
        table_id: tableId,
        formula,
      });
      // The API returns { data: { valid: boolean, ... }, message: string }
      // apiClient wraps this as { data: { data: { valid: boolean, ... }, message: string }, status: ... }
      return { data: response.data.data };
    },
    [apiClient, isAuthReady]
  );

  // -------------------------------------------------------------------------
  // AI FORMULA GENERATION
  // -------------------------------------------------------------------------

  /**
   * Generates a formula using AI based on a natural language prompt
   *
   * @param request - AI formula generation request
   * @returns Promise resolving to generated formula response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * const result = await generateFormula({
   *   prompt: 'Extract first name from full name',
   *   availableColumns: { 'Full Name': 'col-uuid-123' },
   *   tableInstanceId: 'table-123'
   * });
   * console.log('Generated formula:', result.data.formula);
   * console.log('Explanation:', result.data.explanation);
   * ```
   */
  const generateFormula = useCallback(
    async (request: GenerateFormulaRequest): Promise<{ data: GenerateFormulaResponse }> => {
      if (!isAuthReady) {
        throw new Error('Authentication is not ready');
      }

      // Transform camelCase to snake_case for the API
      const payload = {
        prompt: request.prompt,
        available_columns: request.availableColumns,
        table_instance_id: request.table_instance_id,
      };

      const response = await apiClient.post<GenerateFormulaResponse>('/formulas/generate', payload);
      // The API returns { data: { formula: string, explanation: string, ... } }
      // apiClient wraps this as { data: { data: { formula, explanation, ... } }, status: ... }
      return { data: response.data };
    },
    [apiClient, isAuthReady]
  );

  // -------------------------------------------------------------------------
  // RETURN API METHODS
  // -------------------------------------------------------------------------

  return useMemo(
    () => ({
      validateFormula,
      generateFormula,
      isAuthReady,
    }),
    [validateFormula, generateFormula, isAuthReady]
  );
};
