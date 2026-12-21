'use client';

import { clearUser } from '@/store/slices/userSlice';
import { clearActiveWorkspace } from '@/store/slices/workspaceSlice';
import { clearAllBrowserStorage } from '@/utils/clearBrowserStorage';
import { useAuthClient } from '@repo/auth/client';
import { useCallback, useState } from 'react';
import { useDispatch } from 'react-redux';

/** Clears the store and browser storage, then signs out of Clerk. */
export function useSignOut() {
  const { signOut } = useAuthClient();
  const dispatch = useDispatch();
  const [isSigningOut, setIsSigningOut] = useState(false);

  const handleSignOut = useCallback(async () => {
    try {
      setIsSigningOut(true);
      dispatch(clearUser());
      dispatch(clearActiveWorkspace());
      clearAllBrowserStorage();
      // Clerk redirects to sign-in.
      await signOut({ redirectUrl: '/sign-in' });
    } catch (error) {
      console.error('[SignOut] Failed to sign out:', error);
      setIsSigningOut(false);
    }
  }, [dispatch, signOut]);

  return { handleSignOut, isSigningOut };
}
