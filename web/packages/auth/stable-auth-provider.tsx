'use client';

import { createContext, useContext, useRef, useEffect, useMemo, type ReactNode } from 'react';
import { useAuth } from '@clerk/nextjs';

/**
 * Stable authentication context that prevents rerenders on token refresh.
 * 
 * This context wraps Clerk's useAuth hook and provides stable references to
 * authentication functions and state. This prevents unnecessary rerenders
 * when Clerk refreshes tokens in the background (every 60 seconds).
 * 
 * @example
 * ```tsx
 * // Already wrapped in AuthProvider
 * 
 * // In any component
 * const { getToken, isAuthReady } = useStableAuth();
 * ```
 */
interface StableAuthContextType {
    /**
     * Get the current authentication token.
     * Always returns the latest token without causing rerenders.
     */
    getToken: () => Promise<string | null>;

    /**
     * Whether authentication is ready (user is loaded and signed in).
     * This is a stable boolean that only changes when auth state actually changes.
     */
    isAuthReady: boolean;

    /**
     * Whether the user is currently signed in.
     */
    isSignedIn: boolean;
}

const StableAuthContext = createContext<StableAuthContextType | undefined>(undefined);

interface StableAuthProviderProps {
    children: ReactNode;
}

/**
 * Provider component that wraps Clerk's authentication and provides stable references.
 * 
 * This prevents the entire component tree from rerendering when Clerk refreshes
 * tokens in the background. The token refresh happens every 60 seconds, which
 * would otherwise cause all components using authentication to rerender.
 * 
 * How it works:
 * 1. Uses refs to store the latest values from Clerk's useAuth hook
 * 2. Updates refs in useEffect (silent updates, no rerenders)
 * 3. Returns a memoized object with stable references (never changes)
 * 4. Child components using useStableAuth never rerender on token refresh
 */
export const StableAuthProvider = ({ children }: StableAuthProviderProps) => {
    const { getToken, isLoaded, isSignedIn } = useAuth();

    // Store Clerk values in refs to prevent rerenders
    // Refs update silently without triggering component updates
    const getTokenRef = useRef(getToken);
    const isLoadedRef = useRef(isLoaded);
    const isSignedInRef = useRef(isSignedIn);

    // Update refs when Clerk values change (silent updates)
    useEffect(() => {
        getTokenRef.current = getToken;
    }, [getToken]);

    useEffect(() => {
        isLoadedRef.current = isLoaded;
    }, [isLoaded]);

    useEffect(() => {
        isSignedInRef.current = isSignedIn;
    }, [isSignedIn]);

    // Create stable API that never changes reference
    // This is the key: no dependencies means this object is created once and never recreated
    const stableGetToken = useMemo(() => {
        return () => getTokenRef.current();
    }, []); // Empty deps = stable forever

    // Memoize boolean values to only update when they actually change
    const stableIsAuthReady = useMemo(
        () => isLoaded && isSignedIn,
        [isLoaded, isSignedIn]
    );


    // TODO: MIGHT NOT NEED TO MEMOIZE THIS, CHECK IF IT IS NEEDED
    const stableIsSignedIn = useMemo(
        () => isSignedIn ?? false,
        [isSignedIn]
    );

    // Memoize the entire context value
    const value = useMemo(
        () => ({
            getToken: stableGetToken,
            isAuthReady: stableIsAuthReady,
            isSignedIn: stableIsSignedIn,
        }),
        [stableGetToken, stableIsAuthReady, stableIsSignedIn]
    );

    return (
        <StableAuthContext.Provider value={value}>
            {children}
        </StableAuthContext.Provider>
    );
};

/**
 * Hook to access stable authentication context.
 * 
 * This hook provides stable references that won't cause rerenders when
 * Clerk refreshes tokens in the background.
 * 
 * @throws {Error} If used outside of StableAuthProvider
 * 
 * @example
 * ```tsx
 * const MyComponent = () => {
 *   const { getToken, isAuthReady } = useStableAuth();
 *   
 *   const fetchData = async () => {
 *     if (!isAuthReady) return;
 *     const token = await getToken();
 *     // Use token for API calls
 *   };
 *   
 *   return <div>...</div>;
 * };
 * ```
 */
export const useStableAuth = () => {
    const context = useContext(StableAuthContext);
    if (!context) {
        throw new Error('useStableAuth must be used within StableAuthProvider');
    }
    return context;
};

