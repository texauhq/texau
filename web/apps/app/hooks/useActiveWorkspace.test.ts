import { configureStore } from '@reduxjs/toolkit';
import { act, cleanup, renderHook } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { Provider } from 'react-redux';
import { afterEach, expect, test } from 'vitest';
import type { Workspace } from '@/store/types';
import {
  initializeWorkspace,
  setActiveWorkspace,
  workspaceSlice,
} from '@/store/slices/workspaceSlice';
import { useActiveWorkspace } from './useActiveWorkspace';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const ws1: Workspace = {
  id: 'ws-1',
  name: 'First Workspace',
  orgId: 'org-1',
  memberId: 'm-1',
  role: 'OWNER',
};

const ws2: Workspace = {
  id: 'ws-2',
  name: 'Second Workspace',
  orgId: 'org-2',
  memberId: 'm-2',
  role: 'MEMBER',
};

function makeStore(initialWorkspaceId: string | null, initialize = true) {
  const store = configureStore({
    reducer: {
      workspace: workspaceSlice.reducer,
      user: (
        state = {
          currentUser: {
            id: 'u1',
            Workspace: [ws1, ws2],
          },
          isLoading: false,
          error: null,
          lastFetched: null,
          workspaces: [ws1, ws2],
          organizations: [],
          isAuthenticated: true,
          profileUpdateInProgress: false,
          availableWorkspaces: [],
        }
      ) => state,
    },
  });
  if (initialize) {
    store.dispatch(initializeWorkspace(initialWorkspaceId));
  }
  return store;
}

afterEach(() => {
  cleanup();
});

test('returns the workspace matching activeWorkspaceId instead of workspaces[0]', () => {
  const store = makeStore('ws-2');
  const { result } = renderHook(() => useActiveWorkspace(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(Provider, { store, children }),
  });

  expect(result.current).toEqual(ws2);
  expect(result.current?.orgId).toBe('org-2');

  act(() => {
    store.dispatch(setActiveWorkspace('ws-1'));
  });
  expect(result.current).toEqual(ws1);
});

test('returns null before workspace state is initialized', () => {
  const store = makeStore(null, false);
  const { result } = renderHook(() => useActiveWorkspace(), {
    wrapper: ({ children }: { children: ReactNode }) =>
      createElement(Provider, { store, children }),
  });

  expect(result.current).toBeNull();
});
