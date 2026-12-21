/**
 * @fileoverview Workspace Redux Slice
 *
 * Manages the active workspace state including:
 * - Active workspace ID tracking
 * - Initialization state
 * - Switching state (loading)
 * - Error handling
 */

import { createSlice, PayloadAction } from "@reduxjs/toolkit";
import { WorkspaceState, WorkspaceError } from "../../types/workspace";

/**
 * Initial state for workspace management
 */
const initialState: WorkspaceState = {
  activeWorkspaceId: null,
  isInitialized: false,
  isSwitching: false,
  error: null,
};

/**
 * Workspace slice for managing active workspace state
 */
export const workspaceSlice = createSlice({
  name: "workspace",
  initialState,
  reducers: {
    /**
     * Sets the active workspace ID
     * Clears any existing error when workspace is successfully set
     */
    setActiveWorkspace: (state, action: PayloadAction<string | null>) => {
      state.activeWorkspaceId = action.payload;
      state.error = null;
      state.isSwitching = false;
    },

    /**
     * Clears the active workspace (used during logout)
     * Resets to initial state
     */
    clearActiveWorkspace: (state) => {
      state.activeWorkspaceId = null;
      state.isInitialized = false;
      state.isSwitching = false;
      state.error = null;
    },

    /**
     * Sets the workspace error state
     */
    setWorkspaceError: (state, action: PayloadAction<WorkspaceError | null>) => {
      state.error = action.payload;
      state.isSwitching = false;
    },

    /**
     * Sets the switching (loading) state
     * Used when workspace switch is in progress
     */
    setSwitching: (state, action: PayloadAction<boolean>) => {
      state.isSwitching = action.payload;
      // Clear error when starting a new switch
      if (action.payload) {
        state.error = null;
      }
    },

    /**
     * Marks workspace as initialized
     * Called after initial workspace resolution from localStorage/default
     */
    setInitialized: (state, action: PayloadAction<boolean>) => {
      state.isInitialized = action.payload;
    },

    /**
     * Initializes workspace with ID and marks as initialized in one action
     * Used for initial setup to avoid multiple dispatches
     */
    initializeWorkspace: (state, action: PayloadAction<string | null>) => {
      state.activeWorkspaceId = action.payload;
      state.isInitialized = true;
      state.error = null;
      state.isSwitching = false;
    },
  },
});

// Export actions
export const {
  setActiveWorkspace,
  clearActiveWorkspace,
  setWorkspaceError,
  setSwitching,
  setInitialized,
  initializeWorkspace,
} = workspaceSlice.actions;

// Export reducer
export default workspaceSlice.reducer;

