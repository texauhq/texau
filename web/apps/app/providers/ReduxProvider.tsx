'use client';
import { useAuth } from '@repo/auth/client';
import Image from 'next/image';
import { ErrorBoundary } from '@repo/design-system/components/ui/error-boundary';
import { Button } from '@repo/design-system/components/ui/button';
import { AlertCircle } from 'lucide-react';
import BdayLoader from '../app/(authenticated)/components/BdayLoader';
import React, { type ReactNode, useEffect, useCallback } from 'react';
import { Provider, useSelector } from 'react-redux';
import { useDispatch } from 'react-redux';
import { PersistGate } from 'redux-persist/integration/react';
import { persistor, store } from '../store';
import { TokenBridge } from './TokenBridge';
import { fetchUser } from '../store/slices/userSlice';
import type { AppDispatch, RootState } from '../store/types';
import { AccountFailureBanner } from '../app/(unauthenticated)/components/AccountFailureBanner';
import type { AccountFailure } from '@/lib/ensureAccount';
import TexAuLoader from '../app/(authenticated)/components/TexAuLoader';

interface ReduxProviderProps {
  children: ReactNode;
}

interface ReduxInitializerProps {
  children: ReactNode;
}

export const ReduxProvider = ({ children }: ReduxProviderProps) => {
  return (
    <ErrorBoundary
      onError={(error, errorInfo) => {
        // Log to console in development
        if (process.env.NODE_ENV === 'development') {
          console.error(
            'Redux Error Boundary caught an error:',
            error,
            errorInfo
          );
        }

        // TODO: Send to error tracking service (e.g., Sentry) in production
        if (process.env.NODE_ENV === 'production') {
          // captureException(error, { contexts: { react: { componentStack: errorInfo.componentStack } } });
        }
      }}
    >
      <Provider store={store}>
        <PersistGate loading={<PersistGateLoader />} persistor={persistor}>
          <TokenBridge />
          <ReduxInitializer>{children}</ReduxInitializer>
        </PersistGate>
      </Provider>
    </ErrorBoundary>
  );
};

/**
 * Unified loading screen with TexAuLoader component - used by PersistGate
 */
const PersistGateLoader = () => (
  <div className="fixed inset-0 flex items-center justify-center bg-background">
    <div className="flex flex-col items-center">
      <TexAuLoader size={100} />
    </div>
  </div>
);

interface ErrorDisplayProps {
  accountFailure: AccountFailure | null;
  onRetry: () => void;
  onSignOut: () => void;
}

export const ErrorDisplay = ({
  accountFailure,
  onRetry,
  onSignOut,
}: ErrorDisplayProps) => {
  if (accountFailure) {
    const canRetry =
      accountFailure === 'not_verified' || accountFailure === 'temporary';
    return (
      <div className="fixed inset-0 z-50 flex items-center justify-center bg-muted p-4">
        <div className="flex w-full max-w-md flex-col items-center gap-4 rounded-lg border border-border bg-card p-6">
          <AccountFailureBanner reason={accountFailure} onRetry={onRetry} />
          {canRetry ? (
            <Button type="button" variant="link" onClick={onSignOut}>
              Sign out
            </Button>
          ) : null}
        </div>
      </div>
    );
  }
  return (
    <div className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-muted">
      <div className="flex max-w-md flex-col items-center gap-4 rounded-lg border border-border bg-card p-6">
        <AlertCircle className="h-12 w-12 text-destructive" />
        <h2 className="font-medium text-foreground text-lg">
          We couldn't load your account
        </h2>
        <p className="text-center text-muted-foreground text-sm">
          Check your connection and try again.
        </p>
        <Button onClick={onRetry}>Retry</Button>
        <Button type="button" variant="link" onClick={onSignOut}>
          Sign out
        </Button>
      </div>
    </div>
  );
};

const ReduxInitializer = ({ children }: ReduxInitializerProps) => {
  const dispatch = useDispatch<AppDispatch>();
  const { isLoaded, isSignedIn, getToken, signOut } = useAuth();

  const userLoading = useSelector((state: RootState) => state.user?.isLoading);
  const userError = useSelector((state: RootState) => state.user?.error);
  const accountFailure = useSelector(
    (state: RootState) => state.user?.accountFailure
  );

  const [isInitializing, setIsInitializing] = React.useState(false);
  const [initializationError, setInitializationError] = React.useState<
    string | null
  >(null);

  // Ref to track if we've initiated a fetch in this mount cycle to prevent duplicate calls
  const fetchInitiatedRef = React.useRef(false);

  // Retry handler
  const handleRetry = useCallback(() => {
    // Reload the page to reinitialize the entire app
    window.location.reload();
  }, []);

  // Main initialization effect - always fetch on mount/reload when signed in
  useEffect(() => {
    let isMounted = true;

    const initializeUser = async () => {
      // Early exit if auth not loaded yet
      if (!isLoaded) {
        return;
      }
      // Skip on select-workspace page - it handles its own auth flow
      if (typeof window !== 'undefined' && window.location.pathname === '/select-workspace') {
        return;
      }

      // Early exit if not signed in
      if (!isSignedIn) {
        if (isMounted) {
          setIsInitializing(false);
          setInitializationError(null);
          fetchInitiatedRef.current = false;
        }
        return;
      }

      // Prevent duplicate fetches in the same mount cycle
      if (fetchInitiatedRef.current) {
        return;
      }

      // Skip if already loading from Redux (to avoid duplicate requests)
      if (userLoading && !isInitializing) {
        return;
      }

      try {
        if (isMounted) {
          fetchInitiatedRef.current = true;
          setIsInitializing(true);
          setInitializationError(null);
        }

        const token = await getToken();

        if (!isMounted) {
          return;
        }

        if (!token) {
          throw new Error('No authentication token available');
        }

        // Always dispatch fetchUser to ensure fresh data on every reload/signin/signup
        await dispatch(fetchUser(token));

        // Update state only if still mounted
        if (isMounted) {
          setIsInitializing(false);
          setInitializationError(null);
        }
      } catch (error) {
        // Handle errors only if component is still mounted
        if (isMounted) {
          console.error('Failed to initialize user:', error);

          const errorMessage =
            error instanceof Error
              ? error.message
              : 'Failed to initialize user data';

          setIsInitializing(false);
          setInitializationError(errorMessage);
          fetchInitiatedRef.current = false; // Allow retry
        }
      }
    };

    initializeUser();

    // Cleanup function
    return () => {
      isMounted = false;
      // Reset ref on unmount so next mount will fetch again
      fetchInitiatedRef.current = false;
    };
  }, [isLoaded, isSignedIn, getToken, dispatch]);

  // Show error state if user data failed to load
  // Note: Loading state is handled by AuthGuard for a unified experience
  if (isLoaded && isSignedIn && (initializationError || userError)) {
    return (
      <ErrorDisplay
        accountFailure={accountFailure ?? null}
        onRetry={handleRetry}
        onSignOut={() => {
          signOut({ redirectUrl: '/sign-in' }).catch(() => undefined);
        }}
      />
    );
  }

  return <>{children}</>;
};

export { store, persistor };
export type { RootState, AppDispatch } from '../store/types';
