'use client';

import { useAuth } from '@repo/auth/client';
import { useLayoutEffect, useRef } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { baseApi } from '@/store/api/baseApi';
import { setTokenGetter } from '@/store/api/token';
import { selectActiveWorkspaceId } from '@/store/selectors';

export function TokenBridge() {
  const { getToken } = useAuth();
  const dispatch = useDispatch();
  const workspaceId = useSelector(selectActiveWorkspaceId);
  const seenWorkspace = useRef(false);
  const previousWorkspaceId = useRef<string | null>(null);

  useLayoutEffect(() => {
    setTokenGetter(async () => (await getToken()) ?? null);
  }, [getToken]);

  useLayoutEffect(() => {
    // The id on mount is the baseline. Only a later change drops cached data.
    if (!seenWorkspace.current) {
      seenWorkspace.current = true;
      previousWorkspaceId.current = workspaceId;
      return;
    }
    if (previousWorkspaceId.current !== workspaceId) {
      previousWorkspaceId.current = workspaceId;
      dispatch(baseApi.util.resetApiState());
    }
  }, [dispatch, workspaceId]);

  return null;
}
