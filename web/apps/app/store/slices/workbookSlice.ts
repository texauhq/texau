/**
 * @fileoverview Workbook Redux Slice
 *
 * Tracks the active workbook context for workbook-centric routes.
 * Workbook data itself is intentionally not cached in Redux.
 */

import { createSlice, type PayloadAction } from "@reduxjs/toolkit";

export interface WorkbookState {
  activeWorkbookId: string | null;
  activeWorkbookName: string | null;
  activeWorkbookDescription: string | null;
}

const initialState: WorkbookState = {
  activeWorkbookId: null,
  activeWorkbookName: null,
  activeWorkbookDescription: null,
};

export const workbookSlice = createSlice({
  name: "workbook",
  initialState,
  reducers: {
    setActiveWorkbook: (state, action: PayloadAction<string | null>) => {
      state.activeWorkbookId = action.payload;
    },
    setActiveWorkbookName: (state, action: PayloadAction<string | null>) => {
      state.activeWorkbookName = action.payload;
    },
    setActiveWorkbookDescription: (state, action: PayloadAction<string | null>) => {
      state.activeWorkbookDescription = action.payload;
    },
    clearActiveWorkbook: (state) => {
      state.activeWorkbookId = null;
      state.activeWorkbookName = null;
      state.activeWorkbookDescription = null;
    },
  },
});

export const {
  setActiveWorkbook,
  setActiveWorkbookName,
  setActiveWorkbookDescription,
  clearActiveWorkbook,
} = workbookSlice.actions;

export default workbookSlice.reducer;

