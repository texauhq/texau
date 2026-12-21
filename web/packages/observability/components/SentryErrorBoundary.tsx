/**
 * @fileoverview Sentry Error Boundary Component
 *
 * A React error boundary that integrates with Sentry for error tracking.
 * Provides customizable fallback UI and error recovery mechanisms.
 */

'use client';

import React, { Component, type ErrorInfo, type ReactNode } from 'react';
import {
  captureException,
  setContext,
  setTag,
  addBreadcrumb,
  showReportDialog,
} from '@sentry/nextjs';
import { isSentryEnabled } from '../keys';
import { SENTRY_TAG_KEYS } from '../client';
import { ERROR_CATEGORIES } from '../error';

/**
 * Props for the SentryErrorBoundary component
 */
export interface SentryErrorBoundaryProps {
  /** Child components to wrap */
  children: ReactNode;
  /** Custom fallback UI to render on error */
  fallback?: ReactNode | ((props: FallbackRenderProps) => ReactNode);
  /** Component name for error context */
  componentName?: string;
  /** Page or route context */
  pageContext?: string;
  /** Additional tags to attach to errors */
  tags?: Record<string, string>;
  /** Additional context data */
  context?: Record<string, unknown>;
  /** Callback when error is caught */
  onError?: (error: Error, errorInfo: ErrorInfo) => void;
  /** Callback when user clicks retry/reset */
  onReset?: () => void;
  /** Whether to show Sentry's report dialog */
  showDialog?: boolean;
  /** Custom dialog options for Sentry report dialog */
  dialogOptions?: Parameters<typeof showReportDialog>[0];
  /** Log error to console in development */
  logToConsole?: boolean;
}

/**
 * Props passed to the fallback render function
 */
export interface FallbackRenderProps {
  error: Error;
  errorInfo: ErrorInfo | null;
  resetError: () => void;
  eventId: string | null;
}

/**
 * State for the SentryErrorBoundary component
 */
export interface SentryErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
  errorInfo: ErrorInfo | null;
  eventId: string | null;
}

/**
 * Error boundary component with Sentry integration
 *
 * @example
 * ```tsx
 * // Basic usage
 * <SentryErrorBoundary componentName="DataTable">
 *   <DataTable data={data} />
 * </SentryErrorBoundary>
 *
 * // With custom fallback
 * <SentryErrorBoundary
 *   componentName="WorkflowBuilder"
 *   fallback={({ error, resetError }) => (
 *     <div>
 *       <p>Error: {error.message}</p>
 *       <button onClick={resetError}>Retry</button>
 *     </div>
 *   )}
 * >
 *   <WorkflowBuilder />
 * </SentryErrorBoundary>
 *
 * // With error dialog
 * <SentryErrorBoundary showDialog>
 *   <CriticalComponent />
 * </SentryErrorBoundary>
 * ```
 */
export class SentryErrorBoundary extends Component<
  SentryErrorBoundaryProps,
  SentryErrorBoundaryState
> {
  constructor(props: SentryErrorBoundaryProps) {
    super(props);
    this.state = {
      hasError: false,
      error: null,
      errorInfo: null,
      eventId: null,
    };
  }

  /**
   * Update state when an error is caught
   */
  static getDerivedStateFromError(error: Error): Partial<SentryErrorBoundaryState> {
    return {
      hasError: true,
      error,
    };
  }

  /**
   * Handle caught errors - report to Sentry
   */
  componentDidCatch(error: Error, errorInfo: ErrorInfo): void {
    const {
      componentName,
      pageContext,
      tags = {},
      context = {},
      onError,
      showDialog = false,
      dialogOptions,
      logToConsole = process.env.NODE_ENV === 'development',
    } = this.props;

    // Log to console in development
    if (logToConsole) {
      // biome-ignore lint/suspicious/noConsole: Intentional dev logging
      console.error(
        `[SentryErrorBoundary${componentName ? ` - ${componentName}` : ''}] Caught error:`,
        error
      );
      // biome-ignore lint/suspicious/noConsole: Intentional dev logging
      console.error('Component stack:', errorInfo.componentStack);
    }

    // Store error info in state
    this.setState({ errorInfo });

    // Report to Sentry if enabled
    if (isSentryEnabled()) {
      // Add breadcrumb for error occurrence
      addBreadcrumb({
        category: 'error.boundary',
        message: `Error caught in ${componentName || 'ErrorBoundary'}`,
        level: 'error',
        data: {
          componentName,
          pageContext,
          componentStack: errorInfo.componentStack 
            ? errorInfo.componentStack.length > 500 
              ? `${errorInfo.componentStack.slice(0, 500)}...truncated` 
              : errorInfo.componentStack
            : undefined,
        },
      });

      // Set error context
      setContext('react_error', {
        componentName,
        pageContext,
        componentStack: errorInfo.componentStack,
        ...context,
      });

      // Set tags
      setTag(SENTRY_TAG_KEYS.ERROR_CATEGORY, ERROR_CATEGORIES.COMPONENT);
      if (componentName) {
        setTag('component_name', componentName);
      }
      if (pageContext) {
        setTag(SENTRY_TAG_KEYS.PAGE_TYPE, pageContext);
      }
      for (const [key, value] of Object.entries(tags)) {
        setTag(key, value);
      }

      // Capture the exception
      const eventId = captureException(error, {
        contexts: {
          react: {
            componentStack: errorInfo.componentStack,
          },
        },
        tags: {
          [SENTRY_TAG_KEYS.ERROR_CATEGORY]: ERROR_CATEGORIES.COMPONENT,
          component_name: componentName,
          ...tags,
        },
      });

      this.setState({ eventId });

      // Show report dialog if configured
      if (showDialog && eventId) {
        showReportDialog({
          eventId,
          ...dialogOptions,
        });
      }
    }

    // Call custom error handler
    onError?.(error, errorInfo);
  }

  /**
   * Reset error state to retry rendering
   */
  resetError = (): void => {
    const { onReset } = this.props;

    // Add breadcrumb for reset attempt
    if (isSentryEnabled()) {
      addBreadcrumb({
        category: 'error.reset',
        message: 'Error boundary reset attempted',
        level: 'info',
        data: {
          componentName: this.props.componentName,
          previousError: this.state.error?.message,
        },
      });
    }

    this.setState({
      hasError: false,
      error: null,
      errorInfo: null,
      eventId: null,
    });

    onReset?.();
  };

  render(): ReactNode {
    const { hasError, error, errorInfo, eventId } = this.state;
    const { children, fallback, componentName } = this.props;

    if (hasError && error) {
      // Render custom fallback if provided
      if (fallback) {
        if (typeof fallback === 'function') {
          return fallback({
            error,
            errorInfo,
            resetError: this.resetError,
            eventId,
          });
        }
        return fallback;
      }

      // Default fallback UI
      return (
        <div className="flex flex-col items-center justify-center p-8 bg-destructive/10 rounded-lg border border-destructive/24">
          <div className="text-destructive text-xl font-semibold mb-2">
            Something went wrong
          </div>
          <div className="text-destructive text-sm mb-4">
            {componentName
              ? `Error in ${componentName}`
              : 'An unexpected error occurred'}
          </div>
          {process.env.NODE_ENV === 'development' && (
            <details className="mb-4 text-xs text-muted-foreground max-w-lg">
              <summary className="cursor-pointer text-destructive font-medium">
                Error Details
              </summary>
              <pre className="mt-2 p-2 bg-muted rounded overflow-auto max-h-40">
                {error.message}
                {'\n\n'}
                {error.stack}
              </pre>
            </details>
          )}
          <div className="flex gap-2">
            <button
              type="button"
              onClick={this.resetError}
              className="px-4 py-2 bg-destructive text-white rounded hover:bg-destructive/90 transition-colors"
            >
              Try Again
            </button>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="px-4 py-2 bg-border text-foreground rounded hover:bg-border/80 transition-colors"
            >
              Reload Page
            </button>
          </div>
          {eventId && (
            <div className="mt-4 text-xs text-muted-foreground">
              Error ID: {eventId}
            </div>
          )}
        </div>
      );
    }

    return children;
  }
}

/**
 * Higher-order component to wrap components with SentryErrorBoundary
 *
 * @param Component - Component to wrap
 * @param boundaryProps - Props for the error boundary
 * @returns Wrapped component
 *
 * @example
 * ```tsx
 * const SafeDataTable = withSentryErrorBoundary(DataTable, {
 *   componentName: 'DataTable',
 *   fallback: <TableErrorFallback />,
 * });
 * ```
 */
export function withSentryErrorBoundary<P extends object>(
  WrappedComponent: React.ComponentType<P>,
  boundaryProps?: Omit<SentryErrorBoundaryProps, 'children'>
): React.FC<P> {
  const displayName =
    WrappedComponent.displayName || WrappedComponent.name || 'Component';

  const WithErrorBoundary: React.FC<P> = (props) => (
    <SentryErrorBoundary
      componentName={displayName}
      {...boundaryProps}
    >
      <WrappedComponent {...props} />
    </SentryErrorBoundary>
  );

  WithErrorBoundary.displayName = `withSentryErrorBoundary(${displayName})`;

  return WithErrorBoundary;
}
