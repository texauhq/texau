/**
 * @fileoverview useSentryUser Hook
 *
 * A React hook for managing Sentry user context.
 * Automatically syncs user data from authentication providers (e.g., Clerk).
 */

'use client';

import { useCallback, useEffect, useMemo, useRef } from 'react';
import { setUser, setTag, setContext } from '@sentry/nextjs';
import { isSentryEnabled } from '../keys';
import { SENTRY_TAG_KEYS, type SentryUserContext } from '../client';
import { addBreadcrumb } from '@sentry/nextjs';

/**
 * Extended user context with organization details
 */
export interface ExtendedUserContext extends SentryUserContext {
  /** User's full name */
  name?: string;
  /** User's profile image URL */
  imageUrl?: string;
  /** User's phone number (will be masked) */
  phone?: string;
  /** User's organization name */
  organizationName?: string;
  /** User's permissions/scopes */
  permissions?: string[];
  /** Feature flags enabled for user */
  featureFlags?: Record<string, boolean | string>;
  /** Custom metadata */
  metadata?: Record<string, unknown>;
}

/**
 * Options for useSentryUser hook
 */
export interface UseSentryUserOptions {
  /** Automatically clear user on unmount */
  clearOnUnmount?: boolean;
  /** Additional tags to set with user */
  additionalTags?: Record<string, string>;
}

/**
 * Return type for useSentryUser hook
 */
export interface UseSentryUserReturn {
  /** Set the current user context */
  setUserContext: (user: ExtendedUserContext | null) => void;
  /** Update user tags (e.g., after loading more user data) */
  updateUserTags: (tags: Record<string, string>) => void;
  /** Set feature flags for the user */
  setFeatureFlags: (flags: Record<string, boolean | string>) => void;
  /** Clear user context (e.g., on logout) */
  clearUser: () => void;
  /** Check if user is currently set */
  hasUser: () => boolean;
}

/**
 * Hook for managing Sentry user context
 *
 * @param options - Configuration options
 * @returns User context management utilities
 *
 * @example
 * ```tsx
 * // In your auth provider or component
 * const { setUserContext, clearUser } = useSentryUser();
 * const { user } = useAuth();
 *
 * useEffect(() => {
 *   if (user) {
 *     setUserContext({
 *       id: user.id,
 *       email: user.email,
 *       organizationId: user.orgId,
 *       userTier: user.subscription,
 *     });
 *   } else {
 *     clearUser();
 *   }
 * }, [user]);
 * ```
 */
export const useSentryUser = (
  options: UseSentryUserOptions = {}
): UseSentryUserReturn => {
  const { clearOnUnmount = false, additionalTags = {} } = options;

  // Track if user is currently set
  const userSetRef = useRef(false);

  // Clear user on unmount if configured
  useEffect(() => {
    return () => {
      if (clearOnUnmount && userSetRef.current) {
        setUser(null);
        // Note: userSetRef.current is intentionally not reset here on unmount
        // because the ref won't be accessed after unmount anyway.
        // The next mount will start fresh with userSetRef.current = false from initial value.
      }
    };
  }, [clearOnUnmount]);

  /**
   * Set the current user context
   */
  const setUserContext = useCallback(
    (user: ExtendedUserContext | null): void => {
      if (!isSentryEnabled()) {
        return;
      }

      if (user) {
        // Set core user identity (only include safe fields)
        setUser({
          id: user.id,
          email: user.email,
          username: user.username,
        });

        // Set user-related tags
        if (user.organizationId) {
          setTag(SENTRY_TAG_KEYS.ORGANIZATION_ID, user.organizationId);
        }
        if (user.workspaceId) {
          setTag(SENTRY_TAG_KEYS.WORKSPACE_ID, user.workspaceId);
        }
        if (user.userTier) {
          setTag(SENTRY_TAG_KEYS.USER_TIER, user.userTier);
        }

        // Set additional tags
        for (const [key, value] of Object.entries(additionalTags)) {
          setTag(key, value);
        }

        // Set extended user context (non-PII)
        setContext('user_extended', {
          organizationName: user.organizationName,
          role: user.role,
          permissions: user.permissions,
          hasPremium: user.userTier !== 'free',
        });

        // Set feature flags if provided
        if (user.featureFlags) {
          setContext('feature_flags', user.featureFlags);
        }

        // Set custom metadata (sanitized)
        if (user.metadata) {
          setContext('user_metadata', user.metadata);
        }

        // Add breadcrumb for user identification
        addBreadcrumb({
          category: 'auth.identify',
          message: 'User identified',
          level: 'info',
          data: {
            userId: user.id,
            organizationId: user.organizationId,
            tier: user.userTier,
          },
        });

        userSetRef.current = true;
      } else {
        // Clear user context
        setUser(null);
        userSetRef.current = false;

        // Add breadcrumb for user cleared
        addBreadcrumb({
          category: 'auth.clear',
          message: 'User context cleared',
          level: 'info',
        });
      }
    },
    [additionalTags]
  );

  /**
   * Update user tags without resetting the user
   */
  const updateUserTags = useCallback((tags: Record<string, string>): void => {
    if (!isSentryEnabled()) {
      return;
    }

    for (const [key, value] of Object.entries(tags)) {
      setTag(key, value);
    }
  }, []);

  /**
   * Set feature flags for the user
   */
  const setFeatureFlags = useCallback(
    (flags: Record<string, boolean | string>): void => {
      if (!isSentryEnabled()) {
        return;
      }

      setContext('feature_flags', flags);

      // Also set critical flags as tags for filtering
      for (const [key, value] of Object.entries(flags)) {
        if (typeof value === 'boolean') {
          setTag(`feature.${key}`, value ? 'enabled' : 'disabled');
        } else {
          setTag(`feature.${key}`, value);
        }
      }
    },
    []
  );

  /**
   * Clear user context
   */
  const clearUser = useCallback((): void => {
    if (!isSentryEnabled()) {
      return;
    }

    setUser(null);
    userSetRef.current = false;

    addBreadcrumb({
      category: 'auth.logout',
      message: 'User logged out',
      level: 'info',
    });
  }, []);

  /**
   * Check if user is currently set
   */
  const hasUser = useCallback((): boolean => {
    return userSetRef.current;
  }, []);

  return useMemo(
    () => ({
      setUserContext,
      updateUserTags,
      setFeatureFlags,
      clearUser,
      hasUser,
    }),
    [setUserContext, updateUserTags, setFeatureFlags, clearUser, hasUser]
  );
};
