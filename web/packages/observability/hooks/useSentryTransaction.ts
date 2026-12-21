/**
 * @fileoverview useSentryTransaction Hook
 *
 * A React hook for performance monitoring and custom transaction tracking.
 * Enables measuring critical user operations like table renders and workflow executions.
 */

'use client';

import { useCallback, useRef, useMemo, useEffect } from 'react';
import { startSpan, setMeasurement } from '@sentry/nextjs';
import { isSentryEnabled } from '../keys';
import { addCustomBreadcrumb } from '../client';

/**
 * Operation types for categorization
 */
export const OPERATION_TYPES = {
  // Page/component operations
  PAGE_LOAD: 'page.load',
  COMPONENT_RENDER: 'component.render',
  COMPONENT_MOUNT: 'component.mount',

  // Data operations
  DATA_FETCH: 'data.fetch',
  DATA_MUTATION: 'data.mutation',
  DATA_TRANSFORM: 'data.transform',

  // Table operations
  TABLE_RENDER: 'table.render',
  TABLE_FILTER: 'table.filter',
  TABLE_SORT: 'table.sort',
  TABLE_SCROLL: 'table.scroll',
  TABLE_CELL_EDIT: 'table.cell_edit',
  TABLE_BULK_OPERATION: 'table.bulk_operation',

  // Workflow operations
  WORKFLOW_EXECUTE: 'workflow.execute',
  WORKFLOW_STEP: 'workflow.step',
  WORKFLOW_SAVE: 'workflow.save',

  // UI operations
  MODAL_OPEN: 'ui.modal_open',
  NAVIGATION: 'ui.navigation',
  SEARCH: 'ui.search',
  FORM_SUBMIT: 'ui.form_submit',

  // API operations
  API_REQUEST: 'api.request',
  API_BATCH: 'api.batch',

  // File operations
  FILE_UPLOAD: 'file.upload',
  FILE_DOWNLOAD: 'file.download',
  FILE_EXPORT: 'file.export',

  // AI operations
  AI_REQUEST: 'ai.request',
  AI_STREAMING: 'ai.streaming',
} as const;

export type OperationType = (typeof OPERATION_TYPES)[keyof typeof OPERATION_TYPES];

/**
 * Options for transaction/span
 */
export interface TransactionOptions {
  /** Custom data to attach to the span */
  data?: Record<string, unknown>;
  /** Tags for filtering */
  tags?: Record<string, string>;
  /** Parent span name for nesting */
  parentSpan?: string;
}

/**
 * Return type for useSentryTransaction
 */
export interface UseSentryTransactionReturn {
  /** Start a performance measurement */
  startMeasurement: (
    name: string,
    op: OperationType,
    options?: TransactionOptions
  ) => () => void;
  /** Measure an async operation */
  measureAsync: <T>(
    name: string,
    op: OperationType,
    fn: () => Promise<T>,
    options?: TransactionOptions
  ) => Promise<T>;
  /** Record a custom measurement */
  recordMeasurement: (name: string, value: number, unit?: string) => void;
  /** Record component render time */
  recordRenderTime: (componentName: string, renderTimeMs: number) => void;
}

/**
 * Hook for performance monitoring with Sentry
 *
 * @param componentName - Name of the component using this hook
 * @returns Performance monitoring utilities
 *
 * @example
 * ```tsx
 * const { startMeasurement, measureAsync, recordRenderTime } = useSentryTransaction('DataTable');
 *
 * // Measure table rendering
 * useEffect(() => {
 *   const end = startMeasurement('Table Initial Render', OPERATION_TYPES.TABLE_RENDER);
 *   // ... render logic
 *   return end;
 * }, []);
 *
 * // Measure async operation
 * const data = await measureAsync('Fetch Table Data', OPERATION_TYPES.DATA_FETCH, () =>
 *   fetchData()
 * );
 * ```
 */
export const useSentryTransaction = (
  componentName?: string
): UseSentryTransactionReturn => {
  // Track active measurements
  const activeMeasurements = useRef<Map<string, number>>(new Map());

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      activeMeasurements.current.clear();
    };
  }, []);

  /**
   * Start a performance measurement
   * Returns a function to call when the operation completes
   */
  const startMeasurement = useCallback(
    (
      name: string,
      op: OperationType,
      options: TransactionOptions = {}
    ): (() => void) => {
      if (!isSentryEnabled()) {
        return () => {};
      }

      const startTime = performance.now();
      const measurementKey = `${name}-${startTime}`;
      activeMeasurements.current.set(measurementKey, startTime);

      // Add breadcrumb for measurement start
      addCustomBreadcrumb(
        `Started: ${name}`,
        'performance',
        {
          operation: op,
          component: componentName,
          ...options.data,
        },
        'debug'
      );

      return () => {
        const endTime = performance.now();
        const duration = endTime - startTime;
        activeMeasurements.current.delete(measurementKey);

        // Record as custom measurement
        setMeasurement(`${op}.duration`, duration, 'millisecond');

        // Add breadcrumb for completion
        addCustomBreadcrumb(
          `Completed: ${name} (${duration.toFixed(2)}ms)`,
          'performance',
          {
            operation: op,
            component: componentName,
            duration_ms: duration,
            ...options.data,
          },
          'info'
        );
      };
    },
    [componentName]
  );

  /**
   * Measure an async operation
   */
  const measureAsync = useCallback(
    async <T>(
      name: string,
      op: OperationType,
      fn: () => Promise<T>,
      options: TransactionOptions = {}
    ): Promise<T> => {
      if (!isSentryEnabled()) {
        return fn();
      }

      return startSpan(
        {
          name,
          op,
          attributes: {
            component: componentName,
            ...options.data,
            ...options.tags,
          },
        },
        async () => {
          const startTime = performance.now();

          try {
            const result = await fn();
            const duration = performance.now() - startTime;

            // Record measurement
            setMeasurement(`${op}.duration`, duration, 'millisecond');

            return result;
          } catch (error) {
            const duration = performance.now() - startTime;

            // Record failed measurement
            setMeasurement(`${op}.duration_failed`, duration, 'millisecond');

            throw error;
          }
        }
      );
    },
    [componentName]
  );

  /**
   * Record a custom measurement value
   */
  const recordMeasurement = useCallback(
    (name: string, value: number, unit: string = 'millisecond'): void => {
      if (!isSentryEnabled()) {
        return;
      }

      setMeasurement(name, value, unit);
    },
    []
  );

  /**
   * Convenience method to record component render time
   */
  const recordRenderTime = useCallback(
    (renderComponentName: string, renderTimeMs: number): void => {
      if (!isSentryEnabled()) {
        return;
      }

      setMeasurement(`component.render.${renderComponentName}`, renderTimeMs, 'millisecond');

      // Add breadcrumb for slow renders
      if (renderTimeMs > 100) {
        addCustomBreadcrumb(
          `Slow render: ${renderComponentName} (${renderTimeMs.toFixed(2)}ms)`,
          'performance.warning',
          {
            component: renderComponentName,
            duration_ms: renderTimeMs,
          },
          'warning'
        );
      }
    },
    []
  );

  return useMemo(
    () => ({
      startMeasurement,
      measureAsync,
      recordMeasurement,
      recordRenderTime,
    }),
    [startMeasurement, measureAsync, recordMeasurement, recordRenderTime]
  );
};
