/**
 * @fileoverview Workspace Utilities
 *
 * Helper functions for workspace localStorage operations with
 * comprehensive error handling for edge cases like incognito mode,
 * quota exceeded, and corrupted data.
 */

import {
  WORKSPACE_STORAGE_KEY,
  WORKSPACE_BROADCAST_CHANNEL,
  type WorkspaceBroadcastMessage,
} from "../types/workspace";

/**
 * Checks if localStorage is available and functional
 * Handles incognito/private browsing mode gracefully
 *
 * @returns true if localStorage is available, false otherwise
 */
export function isLocalStorageAvailable(): boolean {
  try {
    const testKey = "__texau_storage_test__";
    window.localStorage.setItem(testKey, "test");
    window.localStorage.removeItem(testKey);
    return true;
  } catch {
    return false;
  }
}

/**
 * Retrieves the stored workspace ID from localStorage
 *
 * @returns The stored workspace ID or null if not found/unavailable
 */
export function getWorkspaceFromStorage(): string | null {
  try {
    if (!isLocalStorageAvailable()) {
      return null;
    }

    const storedValue = window.localStorage.getItem(WORKSPACE_STORAGE_KEY);

    // Return null for empty or whitespace-only values
    if (!storedValue || storedValue.trim() === "") {
      return null;
    }

    return storedValue;
  } catch (error) {
    console.warn("[Workspace] Failed to read from localStorage:", error);
    return null;
  }
}

/**
 * Persists the workspace ID to localStorage
 * Handles quota exceeded and other storage errors gracefully
 *
 * @param workspaceId - The workspace ID to store
 * @returns true if storage was successful, false otherwise
 */
export function setWorkspaceInStorage(workspaceId: string): boolean {
  try {
    if (!isLocalStorageAvailable()) {
      console.warn("[Workspace] localStorage not available, skipping persistence");
      return false;
    }

    window.localStorage.setItem(WORKSPACE_STORAGE_KEY, workspaceId);
    return true;
  } catch (error) {
    // Handle quota exceeded error
    if (error instanceof DOMException && error.name === "QuotaExceededError") {
      console.warn("[Workspace] localStorage quota exceeded, skipping persistence");
    } else {
      console.warn("[Workspace] Failed to write to localStorage:", error);
    }
    return false;
  }
}

/**
 * Clears the workspace from localStorage
 * Used during logout to clean up user data
 *
 * @returns true if clear was successful, false otherwise
 */
export function clearWorkspaceStorage(): boolean {
  try {
    if (!isLocalStorageAvailable()) {
      return false;
    }

    window.localStorage.removeItem(WORKSPACE_STORAGE_KEY);
    return true;
  } catch (error) {
    console.warn("[Workspace] Failed to clear localStorage:", error);
    return false;
  }
}

/**
 * Validates if a workspace ID exists in the user's available workspaces
 *
 * @param workspaceId - The workspace ID to validate
 * @param workspaces - Array of user's available workspaces
 * @returns true if the workspace is valid and accessible
 */
export function validateWorkspaceAccess(
  workspaceId: string | null,
  workspaces: Array<{ id: string }>
): boolean {
  if (!workspaceId || workspaces.length === 0) {
    return false;
  }

  return workspaces.some((workspace) => workspace.id === workspaceId);
}

/**
 * Broadcasts a workspace change to other tabs via BroadcastChannel API
 * Falls back gracefully if BroadcastChannel is not supported
 *
 * @param workspaceId - The new workspace ID to broadcast
 */
export function broadcastWorkspaceChange(workspaceId: string): void {
  try {
    // Check if BroadcastChannel is supported
    if (typeof BroadcastChannel === "undefined") {
      return;
    }

    const channel = new BroadcastChannel(WORKSPACE_BROADCAST_CHANNEL);
    const message: WorkspaceBroadcastMessage = {
      type: "WORKSPACE_CHANGED",
      workspaceId,
      timestamp: Date.now(),
    };

    channel.postMessage(message);
    channel.close();
  } catch (error) {
    // BroadcastChannel might fail in some contexts (e.g., cross-origin iframes)
    console.warn("[Workspace] Failed to broadcast workspace change:", error);
  }
}

/**
 * Creates a BroadcastChannel for receiving workspace changes from other tabs
 * Returns null if BroadcastChannel is not supported
 *
 * @param onMessage - Callback to handle incoming workspace change messages
 * @returns BroadcastChannel instance or null
 */
export function createWorkspaceBroadcastChannel(
  onMessage: (workspaceId: string) => void
): BroadcastChannel | null {
  try {
    if (typeof BroadcastChannel === "undefined") {
      return null;
    }

    const channel = new BroadcastChannel(WORKSPACE_BROADCAST_CHANNEL);

    channel.onmessage = (event: MessageEvent<WorkspaceBroadcastMessage>) => {
      if (event.data?.type === "WORKSPACE_CHANGED" && event.data.workspaceId) {
        onMessage(event.data.workspaceId);
      }
    };

    return channel;
  } catch (error) {
    console.warn("[Workspace] Failed to create BroadcastChannel:", error);
    return null;
  }
}

/**
 * Gets the default workspace ID from the user's workspaces list
 * Returns the first workspace if available, null otherwise
 *
 * @param workspaces - Array of user's available workspaces
 * @returns The default workspace ID or null
 */
export function getDefaultWorkspaceId(workspaces: Array<{ id: string }>): string | null {
  return workspaces.length > 0 ? workspaces[0].id : null;
}

/**
 * Resolves the initial workspace ID based on priority:
 * 1. localStorage (if valid)
 * 2. First available workspace (default)
 *
 * @param workspaces - Array of user's available workspaces
 * @returns The resolved workspace ID or null if no workspaces available
 */
export function resolveInitialWorkspaceId(workspaces: Array<{ id: string }>): string | null {
  // Try localStorage first
  const storedWorkspaceId = getWorkspaceFromStorage();

  // Validate stored workspace still exists in user's workspaces
  if (storedWorkspaceId && validateWorkspaceAccess(storedWorkspaceId, workspaces)) {
    return storedWorkspaceId;
  }

  // Fall back to first workspace
  return getDefaultWorkspaceId(workspaces);
}

/**
 * Resolves the initial workspace ID (preserving any valid stored selection) and persists it
 * to localStorage. Returns the resolved ID or null when no workspaces exist.
 */
export function persistInitialWorkspace(workspaces: Array<{ id: string }>): string | null {
  const resolvedId = resolveInitialWorkspaceId(workspaces);
  if (resolvedId) {
    setWorkspaceInStorage(resolvedId);
  }
  return resolvedId;
}

