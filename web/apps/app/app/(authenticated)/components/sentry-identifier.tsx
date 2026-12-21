'use client';

import { useUser } from '@repo/auth/client';
import { usePathname } from 'next/navigation';
import { useEffect, useRef } from 'react';
import { useSelector } from 'react-redux';
import { RootState } from '../../../store/types';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { useSentryUser, useBreadcrumb } from '@repo/observability/hooks';

/**
 * SentryIdentifier Component
 * 
 * Identifies the current user to Sentry for error tracking and session replay.
 * Also tracks page views as breadcrumbs for better error context.
 * 
 * This component should be rendered within the authenticated layout.
 */
export const SentryIdentifier = () => {
  const { user } = useUser();
  const pathname = usePathname();
  
  // Get Redux state for additional context
  const currentUser = useSelector((state: RootState) => state.user?.currentUser);
  const activeWorkspace = useActiveWorkspace();
  
  // Sentry hooks
  const { setUserContext, clearUser } = useSentryUser();
  const { trackNavigation } = useBreadcrumb('SentryIdentifier');
  
  // Track if user has been identified and which user/workspace context was sent
  const identifiedContextKey = useRef<string | null>(null);
  const lastPathname = useRef<string | null>(null);

  // Track page views as breadcrumbs
  useEffect(() => {
    if (pathname && lastPathname.current !== pathname) {
      const fromPath = lastPathname.current || 'initial';
      trackNavigation(fromPath, pathname);
      lastPathname.current = pathname;
    }
  }, [pathname, trackNavigation]);

  // Identify user to Sentry
  useEffect(() => {
    if (!user) {
      // Clear Sentry user context on logout
      if (identifiedContextKey.current) {
        clearUser();
        identifiedContextKey.current = null;
      }
      return;
    }

    const contextKey = `${user.id}:${activeWorkspace?.id ?? ''}:${activeWorkspace?.role ?? ''}`;
    if (identifiedContextKey.current === contextKey) {
      return;
    }

    const activeOrg =
      currentUser?.organization?.find((org) => org.id === activeWorkspace?.orgId) ??
      currentUser?.organization?.[0];

    // Set Sentry user context
    setUserContext({
      id: user.id,
      email: user.emailAddresses.at(0)?.emailAddress,
      username: user.username || undefined,
      name: `${user.firstName || ''} ${user.lastName || ''}`.trim() || undefined,
      imageUrl: user.imageUrl,
      // Add organization context from Redux if available
      organizationId: activeOrg?.id,
      organizationName: activeOrg?.name,
      workspaceId: activeWorkspace?.id,
      role: activeWorkspace?.role,
    });

    identifiedContextKey.current = contextKey;
  }, [user, currentUser, activeWorkspace, setUserContext, clearUser]);

  return null;
};
