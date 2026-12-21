/**
 * @fileoverview Workspace Types
 *
 * Type definitions for workspace switching feature including
 * error handling, state management, and multi-tab synchronization.
 */

/**
 * Error codes for workspace-related operations
 */
export type WorkspaceErrorCode =
  | "NOT_FOUND" // Workspace doesn't exist
  | "NO_ACCESS" // User doesn't have access to the workspace
  | "NETWORK_ERROR" // Network failure during operation
  | "DELETED" // Workspace was deleted while user was viewing it
  | "STORAGE_ERROR"; // localStorage operation failed

/**
 * Structured error for workspace operations
 */
export interface WorkspaceError {
  /** Error classification code */
  code: WorkspaceErrorCode;
  /** Human-readable error message */
  message: string;
  /** The workspace ID that caused the error (if applicable) */
  workspaceId?: string;
}

/**
 * Redux state for workspace management
 */
export interface WorkspaceState {
  /** Currently active workspace ID, null if not yet initialized */
  activeWorkspaceId: string | null;
  /** Whether workspace has been resolved from localStorage/default */
  isInitialized: boolean;
  /** Loading state during workspace switch */
  isSwitching: boolean;
  /** Error state for workspace operations */
  error: WorkspaceError | null;
}

/**
 * Message format for BroadcastChannel multi-tab sync
 */
export interface WorkspaceBroadcastMessage {
  type: "WORKSPACE_CHANGED";
  workspaceId: string;
  timestamp: number;
}

/**
 * localStorage key for persisting active workspace
 */
export const WORKSPACE_STORAGE_KEY = "texau_active_workspace";

/**
 * BroadcastChannel name for multi-tab synchronization
 */
export const WORKSPACE_BROADCAST_CHANNEL = "texau_workspace";

