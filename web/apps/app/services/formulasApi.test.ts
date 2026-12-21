import { describe, expect, test, vi } from 'vitest';

vi.mock('@/hooks/useApiClient', () => ({
  useApiClient: () => ({ apiClient: {}, isAuthReady: true }),
}));

import { extractFormulaGenerationError } from './formulasApi';

describe('extractFormulaGenerationError', () => {
  test('extracts message from plain ApiError without suggestions', () => {
    const plainApiError = {
      message: 'No AI provider key configured. Add an OpenRouter or OpenAI key in Settings -> Integrations.',
      status: 422,
      data: {
        error: 'validation_failed',
        message: 'No AI provider key configured. Add an OpenRouter or OpenAI key in Settings -> Integrations.',
      },
    };

    expect(extractFormulaGenerationError(plainApiError)).toEqual({
      message: 'No AI provider key configured. Add an OpenRouter or OpenAI key in Settings -> Integrations.',
      suggestions: undefined,
    });
  });

  test('extracts message when only top-level ApiError message exists', () => {
    expect(
      extractFormulaGenerationError({ message: 'HTTP 422: Unprocessable Entity', status: 422 })
    ).toEqual({
      message: 'HTTP 422: Unprocessable Entity',
      suggestions: undefined,
    });
  });

  test('extracts message and suggestions from nested data', () => {
    expect(
      extractFormulaGenerationError({
        message: 'HTTP 422',
        data: {
          message: 'invalid formula',
          suggestions: ['Try simplifying your prompt'],
        },
      })
    ).toEqual({
      message: 'invalid formula',
      suggestions: ['Try simplifying your prompt'],
    });
  });

  test('supports native Error instances and fallback', () => {
    expect(extractFormulaGenerationError(new Error('Network down'))).toEqual({
      message: 'Network down',
      suggestions: undefined,
    });
    expect(extractFormulaGenerationError(null)).toEqual({
      message: 'Failed to generate formula',
      suggestions: undefined,
    });
  });
});
