"use client";

/**
 * @fileoverview useWorkspace Hook
 *
 * Core hook for workspace management providing:
 * - Current workspace state
 * - Workspace switching functionality
 * - Multi-tab synchronization via BroadcastChannel
 * - localStorage persistence
 * - Error handling
 */

import { useCallback, useEffect, useRef } from "react";
import { useSelector, useDispatch } from "react-redux";
import type { AppDispatch, Workspace } from "@/store/types";
import { WorkspaceError } from "@/types/workspace";
import {
  selectActiveWorkspace,
  selectActiveWorkspaceId,
  selectUserWorkspaces,
  selectIsWorkspaceInitialized,
  selectIsWorkspaceSwitching,
  selectWorkspaceError,
} from "@/store/selectors";
import {
  setActiveWorkspace,
  setWorkspaceError,
  setSwitching,
  initializeWorkspace,
  clearActiveWorkspace,
} from "@/store/slices/workspaceSlice";
import {
  setWorkspaceInStorage,
  getWorkspaceFromStorage,
  clearWorkspaceStorage,
  validateWorkspaceAccess,
  broadcastWorkspaceChange,
  createWorkspaceBroadcastChannel,
  resolveInitialWorkspaceId,
} from "@/utils/workspace";
import { WORKSPACE_STORAGE_KEY } from "@/types/workspace";

/**
 * Ensures localStorage write completes before reloading
 * Uses double requestAnimationFrame to ensure write is flushed to disk
 * This prevents race conditions where reload happens before write completes
 *
 * @returns Promise that resolves when it's safe to reload
 */
function ensureStorageWriteComplete(): Promise<void> {
  return new Promise<void>((resolve) => {
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        resolve();
      });
    });
  });
}

/**
 * Return type for the useWorkspace hook
 */
export interface UseWorkspaceReturn {
  /** Currently active workspace object */
  currentWorkspace: Workspace | null;
  /** All workspaces available to the user */
  workspaces: Workspace[];
  /** Whether workspace has been initialized from localStorage */
  isInitialized: boolean;
  /** Whether a workspace switch is in progress */
  isSwitching: boolean;
  /** Current error state */
  error: WorkspaceError | null;
  /** Function to switch to a different workspace */
  switchWorkspace: (workspaceId: string) => Promise<void>;
  /** Function to clear the current error */
  clearError: () => void;
  /** Function to clear workspace state (for logout) */
  clearWorkspace: () => void;
}

/**
 * Hook for managing workspace state and switching
 *
 * Features:
 * - Initializes workspace from localStorage on mount
 * - Validates workspace exists in user's workspaces list
 * - Falls back to first workspace if stored workspace is invalid
 * - Multi-tab sync via BroadcastChannel API
 * - Storage event listener as fallback for older browsers
 * - Persists workspace selection to localStorage
 *
 * @example
 * ```tsx
 * const { currentWorkspace, switchWorkspace, isSwitching } = useWorkspace();
 *
 * const handleSelect = async (workspace) => {
 *   await switchWorkspace(workspace.id);
 * };
 * ```
 */
export function useWorkspace(): UseWorkspaceReturn {
  const dispatch = useDispatch<AppDispatch>();

  // Selectors
  const currentWorkspace = useSelector(selectActiveWorkspace);
  const activeWorkspaceId = useSelector(selectActiveWorkspaceId);
  const workspaces = useSelector(selectUserWorkspaces);
  const isInitialized = useSelector(selectIsWorkspaceInitialized);
  const isSwitching = useSelector(selectIsWorkspaceSwitching);
  const error = useSelector(selectWorkspaceError);

  // Refs to prevent stale closures and track initialization
  const initializationRef = useRef(false);
  const broadcastChannelRef = useRef<BroadcastChannel | null>(null);

  /**
   * Initialize workspace from localStorage on mount
   * Only runs once when workspaces are available and not yet initialized
   */
  useEffect(() => {
    // Skip if already initialized or no workspaces available
    if (isInitialized || workspaces.length === 0 || initializationRef.current) {
      return;
    }

    try {
      // Resolve initial workspace ID from localStorage or default
      const initialWorkspaceId = resolveInitialWorkspaceId(workspaces);

      // Initialize workspace in Redux
      dispatch(initializeWorkspace(initialWorkspaceId));

      // Persist to localStorage if we have a valid workspace
      if (initialWorkspaceId) {
        setWorkspaceInStorage(initialWorkspaceId);
      }

      // Mark initialization as successfully completed
      initializationRef.current = true;
    } catch (error) {
      // Reset flag on error so initialization can be retried
      initializationRef.current = false;
      console.error('[useWorkspace] Failed to initialize workspace:', error);
    }
  }, [dispatch, isInitialized, workspaces, activeWorkspaceId]);

  /**
   * Set up multi-tab synchronization
   */
  useEffect(() => {
    // Create BroadcastChannel for receiving workspace changes from other tabs
    broadcastChannelRef.current = createWorkspaceBroadcastChannel(async (workspaceId) => {
      // Validate the workspace exists before switching
      if (validateWorkspaceAccess(workspaceId, workspaces) && workspaceId !== activeWorkspaceId) {
        dispatch(setActiveWorkspace(workspaceId));
        // Ensure localStorage write completes before reload
        await ensureStorageWriteComplete();
        // TEMPORARY: Reload page to fetch data for new workspace
        // TODO: Replace with proper data refetching at component level
        if (typeof window !== "undefined") {
          window.location.reload();
        }
      }
    });

    // Storage event listener as fallback (fires in other tabs when localStorage changes)
    const handleStorageChange = async (event: StorageEvent) => {
      if (event.key === WORKSPACE_STORAGE_KEY && event.newValue) {
        const newWorkspaceId = event.newValue;
        // Validate and update if different from current
        if (
          validateWorkspaceAccess(newWorkspaceId, workspaces) &&
          newWorkspaceId !== activeWorkspaceId
        ) {
          dispatch(setActiveWorkspace(newWorkspaceId));
          // Ensure localStorage write completes before reload
          await ensureStorageWriteComplete();
          // TEMPORARY: Reload page to fetch data for new workspace
          // TODO: Replace with proper data refetching at component level
          if (typeof window !== "undefined") {
            window.location.reload();
          }
        }
      }
    };

    window.addEventListener("storage", handleStorageChange);

    // Cleanup
    return () => {
      broadcastChannelRef.current?.close();
      broadcastChannelRef.current = null;
      window.removeEventListener("storage", handleStorageChange);
    };
  }, [dispatch, workspaces, activeWorkspaceId]);

  /**
   * Switch to a different workspace
   * Validates workspace access, updates Redux, persists to localStorage,
   * and broadcasts to other tabs
   */
  const switchWorkspace = useCallback(
    async (workspaceId: string): Promise<void> => {
      // Skip if already on this workspace
      if (workspaceId === activeWorkspaceId) {
        return;
      }

      // Validate workspace exists in user's workspaces
      if (!validateWorkspaceAccess(workspaceId, workspaces)) {
        dispatch(
          setWorkspaceError({
            code: "NOT_FOUND",
            message: "Workspace not found or you don't have access to it.",
            workspaceId,
          })
        );
        return;
      }

      try {
        // Set switching state
        dispatch(setSwitching(true));

        // Update Redux state
        dispatch(setActiveWorkspace(workspaceId));

        // Persist to localStorage and verify success
        const storageSuccess = setWorkspaceInStorage(workspaceId);
        if (!storageSuccess) {
          console.warn("[Workspace] Failed to persist workspace to localStorage");
          // Continue anyway - Redux state is updated, reload will handle fallback
        }

        // Broadcast to other tabs
        broadcastWorkspaceChange(workspaceId);

        // Ensure localStorage write completes before reload
        // This prevents race conditions where reload happens before write completes
        await ensureStorageWriteComplete();

        // Temporary: force a full page reload to ensure all data refetches for the new workspace.
        // This can be replaced later with view-level refetch logic keyed off the active workspace.
        if (typeof window !== "undefined") {
          window.location.reload();
        }
      } catch (err) {
        // Handle unexpected errors
        dispatch(
          setWorkspaceError({
            code: "STORAGE_ERROR",
            message: "Failed to switch workspace. Please try again.",
            workspaceId,
          })
        );
      }
    },
    [dispatch, activeWorkspaceId, workspaces]
  );

  /**
   * Clear current error state
   */
  const clearError = useCallback(() => {
    dispatch(setWorkspaceError(null));
  }, [dispatch]);

  /**
   * Clear workspace state (used during logout)
   * Clears Redux state and localStorage
   */
  const clearWorkspace = useCallback(() => {
    dispatch(clearActiveWorkspace());
    clearWorkspaceStorage();
    initializationRef.current = false;
  }, [dispatch]);

  return {
    currentWorkspace,
    workspaces,
    isInitialized,
    isSwitching,
    error,
    switchWorkspace,
    clearError,
    clearWorkspace,
  };
}

export { useActiveWorkspace } from "./useActiveWorkspace";
export default useWorkspace;
