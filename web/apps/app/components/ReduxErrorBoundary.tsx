'use client';
import React, { Component, ErrorInfo, ReactNode } from 'react';
import { Card, CardContent, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { AlertTriangleIcon, RefreshCwIcon } from 'lucide-react';
import {
    captureException,
    setContext,
    addBreadcrumb,
    showReportDialog,
} from '@sentry/nextjs';

interface Props {
    children: ReactNode;
    fallback?: ReactNode;
}

interface State {
    hasError: boolean;
    error?: Error;
    eventId?: string;
}

export class ReduxErrorBoundary extends Component<Props, State> {
    constructor(props: Props) {
        super(props);
        this.state = { hasError: false };
    }

    static getDerivedStateFromError(error: Error): State {
        // Update state so the next render will show the fallback UI
        return { hasError: true, error };
    }

    componentDidCatch(error: Error, errorInfo: ErrorInfo) {
        // Log the error to console in development
        if (process.env.NODE_ENV === 'development') {
            console.error('Redux Error Boundary caught an error:', error, errorInfo);
        }

        // Capture error with Sentry
        this.captureErrorWithSentry(error, errorInfo);

        this.setState({
            error,
        });
    }

    private captureErrorWithSentry = (error: Error, errorInfo: ErrorInfo) => {
        try {
            // Add breadcrumb for the error
            addBreadcrumb({
                category: 'error.redux_boundary',
                message: 'Error caught in Redux Error Boundary',
                level: 'error',
                data: {
                    errorMessage: error.message,
                    componentStack: errorInfo.componentStack?.slice(0, 500),
                },
            });

            // Set Redux context
            setContext('redux_error_boundary', {
                componentStack: errorInfo.componentStack,
                errorMessage: error.message,
                errorName: error.name,
            });

            // Capture the exception
            const eventId = captureException(error, {
                tags: {
                    error_category: 'redux_state_error',
                    error_boundary: 'ReduxErrorBoundary',
                },
                contexts: {
                    react: {
                        componentStack: errorInfo.componentStack,
                    },
                },
            });

            this.setState({ eventId });
        } catch (captureError) {
            // Fallback to console if Sentry fails
            console.error('Failed to capture error with Sentry:', captureError);
        }
    };

    private handleRetry = () => {
        // Add breadcrumb for retry attempt
        addBreadcrumb({
            category: 'error.recovery',
            message: 'User attempted to retry after Redux error',
            level: 'info',
        });

        this.setState({ hasError: false, error: undefined, eventId: undefined });
    };

    private handleReload = () => {
        // Add breadcrumb for reload
        addBreadcrumb({
            category: 'error.recovery',
            message: 'User chose to reload page after Redux error',
            level: 'info',
        });

        window.location.reload();
    };

    private handleReportIssue = () => {
        const { eventId } = this.state;
        if (eventId) {
            showReportDialog({
                eventId,
                title: 'Report an Issue',
                subtitle: 'Help us understand what went wrong',
                subtitle2: 'Our team will investigate this issue.',
            });
        }
    };

    render() {
        if (this.state.hasError) {
            // Custom fallback UI
            if (this.props.fallback) {
                return this.props.fallback;
            }

            // Default error UI
            return (
                <div className="min-h-screen flex items-center justify-center bg-muted">
                    <Card className="w-full max-w-md mx-4">
                        <CardHeader className="text-center">
                            <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-destructive/10">
                                <AlertTriangleIcon className="h-6 w-6 text-destructive" />
                            </div>
                            <CardTitle className="text-xl font-semibold text-foreground">
                                Something went wrong
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <p className="text-sm text-muted-foreground text-center">
                                We encountered an unexpected error. This might be related to the application state.
                            </p>

                            {process.env.NODE_ENV === 'development' && this.state.error && (
                                <details className="mt-4">
                                    <summary className="cursor-pointer text-sm font-medium text-foreground">
                                        Error Details (Development)
                                    </summary>
                                    <div className="mt-2 p-3 bg-muted rounded-md">
                                        <pre className="text-xs text-muted-foreground whitespace-pre-wrap">
                                            {this.state.error.message}
                                            {this.state.error.stack && `\n\nStack Trace:\n${this.state.error.stack}`}
                                        </pre>
                                    </div>
                                </details>
                            )}

                            <div className="flex gap-2">
                                <Button
                                    onClick={this.handleRetry}
                                    variant="outline"
                                    size="sm"
                                    className="flex-1"
                                >
                                    <RefreshCwIcon className="h-4 w-4 mr-2" />
                                    Try Again
                                </Button>
                                <Button
                                    onClick={this.handleReload}
                                    variant="default"
                                    size="sm"
                                    className="flex-1"
                                >
                                    Reload Page
                                </Button>
                            </div>

                            {this.state.eventId && (
                                <div className="pt-2 border-t">
                                    <Button
                                        onClick={this.handleReportIssue}
                                        variant="ghost"
                                        size="sm"
                                        className="w-full text-xs"
                                    >
                                        Report this issue
                                    </Button>
                                    <p className="text-xs text-muted-foreground text-center mt-1">
                                        Error ID: {this.state.eventId}
                                    </p>
                                </div>
                            )}

                            <p className="text-xs text-muted-foreground text-center">
                                If the problem persists, please contact support.
                            </p>
                        </CardContent>
                    </Card>
                </div>
            );
        }

        return this.props.children;
    }
}

// Higher-order component for wrapping components with error boundary
export const withReduxErrorBoundary = <P extends object>(
    Component: React.ComponentType<P>,
    fallback?: ReactNode
) => {
    const WrappedComponent = (props: P) => (
        <ReduxErrorBoundary fallback={fallback}>
            <Component {...props} />
        </ReduxErrorBoundary>
    );

    WrappedComponent.displayName = `withReduxErrorBoundary(${Component.displayName || Component.name})`;

    return WrappedComponent;
};

// Hook for error boundary context
export const useReduxErrorBoundary = () => {
    const [error, setError] = React.useState<Error | null>(null);

    const resetError = React.useCallback(() => {
        setError(null);
    }, []);

    const captureError = React.useCallback((error: Error) => {
        setError(error);
    }, []);

    React.useEffect(() => {
        if (error) {
            throw error;
        }
    }, [error]);

    return { captureError, resetError };
};