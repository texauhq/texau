/**
 * @fileoverview useBreadcrumb Hook
 *
 * A React hook for adding user action breadcrumbs to Sentry.
 * Tracks navigation, clicks, form interactions, and custom events.
 */

'use client';

import { useCallback, useRef, useEffect, useMemo } from 'react';
import { addBreadcrumb } from '@sentry/nextjs';
import { isSentryEnabled } from '../keys';

/**
 * Breadcrumb categories for grouping
 */
export const BREADCRUMB_CATEGORIES = {
  // Navigation
  NAVIGATION: 'navigation',
  ROUTE_CHANGE: 'route_change',

  // User interactions
  UI_CLICK: 'ui.click',
  UI_INPUT: 'ui.input',
  UI_SUBMIT: 'ui.submit',
  UI_SCROLL: 'ui.scroll',

  // Table interactions
  TABLE_SORT: 'table.sort',
  TABLE_FILTER: 'table.filter',
  TABLE_SELECT: 'table.select',
  TABLE_EDIT: 'table.edit',
  TABLE_DELETE: 'table.delete',
  TABLE_EXPORT: 'table.export',

  // Workflow interactions
  WORKFLOW_CREATE: 'workflow.create',
  WORKFLOW_RUN: 'workflow.run',
  WORKFLOW_PAUSE: 'workflow.pause',
  WORKFLOW_DELETE: 'workflow.delete',

  // Provider interactions
  PROVIDER_CONNECT: 'provider.connect',
  PROVIDER_DISCONNECT: 'provider.disconnect',
  PROVIDER_CONFIG: 'provider.config',

  // File operations
  FILE_UPLOAD: 'file.upload',
  FILE_DOWNLOAD: 'file.download',

  // Auth events
  AUTH_LOGIN: 'auth.login',
  AUTH_LOGOUT: 'auth.logout',
  AUTH_SESSION: 'auth.session',

  // Custom
  CUSTOM: 'custom',
} as const;

export type BreadcrumbCategory = (typeof BREADCRUMB_CATEGORIES)[keyof typeof BREADCRUMB_CATEGORIES];

/**
 * Breadcrumb level
 */
export type BreadcrumbLevel = 'debug' | 'info' | 'warning' | 'error';

/**
 * Options for adding a breadcrumb
 */
export interface AddBreadcrumbOptions {
  /** Additional data to attach */
  data?: Record<string, unknown>;
  /** Severity level */
  level?: BreadcrumbLevel;
}

/**
 * Return type for useBreadcrumb hook
 */
export interface UseBreadcrumbReturn {
  /** Add a navigation breadcrumb */
  trackNavigation: (from: string, to: string) => void;
  /** Add a click breadcrumb */
  trackClick: (element: string, data?: Record<string, unknown>) => void;
  /** Add a table interaction breadcrumb */
  trackTableAction: (
    action: 'sort' | 'filter' | 'select' | 'edit' | 'delete' | 'export',
    tableId: string,
    data?: Record<string, unknown>
  ) => void;
  /** Add a workflow interaction breadcrumb */
  trackWorkflowAction: (
    action: 'create' | 'run' | 'pause' | 'delete',
    workflowId: string,
    data?: Record<string, unknown>
  ) => void;
  /** Add a provider interaction breadcrumb */
  trackProviderAction: (
    action: 'connect' | 'disconnect' | 'config',
    providerId: string,
    data?: Record<string, unknown>
  ) => void;
  /** Add a file operation breadcrumb */
  trackFileAction: (
    action: 'upload' | 'download',
    filename: string,
    data?: Record<string, unknown>
  ) => void;
  /** Add a custom breadcrumb */
  track: (
    category: BreadcrumbCategory,
    message: string,
    options?: AddBreadcrumbOptions
  ) => void;
}

/**
 * Hook for tracking user actions as Sentry breadcrumbs
 *
 * @param componentName - Optional component name for context
 * @returns Breadcrumb tracking utilities
 *
 * @example
 * ```tsx
 * const { trackClick, trackTableAction, track } = useBreadcrumb('DataTable');
 *
 * const handleSort = (column: string) => {
 *   trackTableAction('sort', tableId, { column });
 *   // ... sort logic
 * };
 *
 * const handleCustomAction = () => {
 *   track(BREADCRUMB_CATEGORIES.CUSTOM, 'User performed custom action', {
 *     data: { actionType: 'special' }
 *   });
 * };
 * ```
 */
export const useBreadcrumb = (componentName?: string): UseBreadcrumbReturn => {
  // Ref to track recent breadcrumbs (deduplication)
  const recentBreadcrumbs = useRef<Map<string, number>>(new Map());
  const DEBOUNCE_MS = 100;

  // Cleanup old breadcrumb records periodically
  useEffect(() => {
    const cleanup = setInterval(() => {
      const now = Date.now();
      for (const [key, timestamp] of recentBreadcrumbs.current.entries()) {
        if (now - timestamp > 5000) {
          recentBreadcrumbs.current.delete(key);
        }
      }
    }, 5000);

    return () => clearInterval(cleanup);
  }, []);

  /**
   * Internal function to add breadcrumb with deduplication
   */
  const addBreadcrumbInternal = useCallback(
    (
      category: BreadcrumbCategory,
      message: string,
      data?: Record<string, unknown>,
      level: BreadcrumbLevel = 'info'
    ): void => {
      if (!isSentryEnabled()) {
        return;
      }

      // Debounce identical breadcrumbs
      const key = `${category}:${message}`;
      const now = Date.now();
      const lastTime = recentBreadcrumbs.current.get(key);

      if (lastTime && now - lastTime < DEBOUNCE_MS) {
        return;
      }

      recentBreadcrumbs.current.set(key, now);

      addBreadcrumb({
        category,
        message,
        level,
        timestamp: now / 1000,
        data: {
          ...data,
          component: componentName,
        },
      });
    },
    [componentName]
  );

  const trackNavigation = useCallback(
    (from: string, to: string): void => {
      addBreadcrumbInternal(BREADCRUMB_CATEGORIES.NAVIGATION, `Navigate: ${from} → ${to}`, {
        from,
        to,
      });
    },
    [addBreadcrumbInternal]
  );

  const trackClick = useCallback(
    (element: string, data?: Record<string, unknown>): void => {
      addBreadcrumbInternal(BREADCRUMB_CATEGORIES.UI_CLICK, `Click: ${element}`, data);
    },
    [addBreadcrumbInternal]
  );

  const trackTableAction = useCallback(
    (
      action: 'sort' | 'filter' | 'select' | 'edit' | 'delete' | 'export',
      tableId: string,
      data?: Record<string, unknown>
    ): void => {
      const categoryMap = {
        sort: BREADCRUMB_CATEGORIES.TABLE_SORT,
        filter: BREADCRUMB_CATEGORIES.TABLE_FILTER,
        select: BREADCRUMB_CATEGORIES.TABLE_SELECT,
        edit: BREADCRUMB_CATEGORIES.TABLE_EDIT,
        delete: BREADCRUMB_CATEGORIES.TABLE_DELETE,
        export: BREADCRUMB_CATEGORIES.TABLE_EXPORT,
      };

      addBreadcrumbInternal(
        categoryMap[action],
        `Table ${action}: ${tableId}`,
        { tableId, ...data }
      );
    },
    [addBreadcrumbInternal]
  );

  const trackWorkflowAction = useCallback(
    (
      action: 'create' | 'run' | 'pause' | 'delete',
      workflowId: string,
      data?: Record<string, unknown>
    ): void => {
      const categoryMap = {
        create: BREADCRUMB_CATEGORIES.WORKFLOW_CREATE,
        run: BREADCRUMB_CATEGORIES.WORKFLOW_RUN,
        pause: BREADCRUMB_CATEGORIES.WORKFLOW_PAUSE,
        delete: BREADCRUMB_CATEGORIES.WORKFLOW_DELETE,
      };

      addBreadcrumbInternal(
        categoryMap[action],
        `Workflow ${action}: ${workflowId}`,
        { workflowId, ...data }
      );
    },
    [addBreadcrumbInternal]
  );

  const trackProviderAction = useCallback(
    (
      action: 'connect' | 'disconnect' | 'config',
      providerId: string,
      data?: Record<string, unknown>
    ): void => {
      const categoryMap = {
        connect: BREADCRUMB_CATEGORIES.PROVIDER_CONNECT,
        disconnect: BREADCRUMB_CATEGORIES.PROVIDER_DISCONNECT,
        config: BREADCRUMB_CATEGORIES.PROVIDER_CONFIG,
      };

      addBreadcrumbInternal(
        categoryMap[action],
        `Provider ${action}: ${providerId}`,
        { providerId, ...data }
      );
    },
    [addBreadcrumbInternal]
  );

  const trackFileAction = useCallback(
    (
      action: 'upload' | 'download',
      filename: string,
      data?: Record<string, unknown>
    ): void => {
      const categoryMap = {
        upload: BREADCRUMB_CATEGORIES.FILE_UPLOAD,
        download: BREADCRUMB_CATEGORIES.FILE_DOWNLOAD,
      };

      addBreadcrumbInternal(
        categoryMap[action],
        `File ${action}: ${filename}`,
        { filename, ...data }
      );
    },
    [addBreadcrumbInternal]
  );

  const track = useCallback(
    (
      category: BreadcrumbCategory,
      message: string,
      options: AddBreadcrumbOptions = {}
    ): void => {
      addBreadcrumbInternal(category, message, options.data, options.level);
    },
    [addBreadcrumbInternal]
  );

  return useMemo(
    () => ({
      trackNavigation,
      trackClick,
      trackTableAction,
      trackWorkflowAction,
      trackProviderAction,
      trackFileAction,
      track,
    }),
    [
      trackNavigation,
      trackClick,
      trackTableAction,
      trackWorkflowAction,
      trackProviderAction,
      trackFileAction,
      track,
    ]
  );
};
