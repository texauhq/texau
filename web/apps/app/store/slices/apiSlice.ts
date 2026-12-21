import { createSlice, PayloadAction } from "@reduxjs/toolkit";
import { APIState } from "../types";

// Initial state
const initialState: APIState = {};

// API slice
export const apiSlice = createSlice({
  name: "api",
  initialState,
  reducers: {
    // Set loading state for an endpoint
    setLoading: (state, action: PayloadAction<{ endpoint: string; loading: boolean }>) => {
      const { endpoint, loading } = action.payload;
      if (!state[endpoint]) {
        state[endpoint] = {
          loading: false,
          error: null,
          lastFetched: null,
          data: null,
          retryCount: 0,
        };
      }
      state[endpoint].loading = loading;
    },

    // Set error state for an endpoint
    setError: (state, action: PayloadAction<{ endpoint: string; error: string | null }>) => {
      const { endpoint, error } = action.payload;
      if (!state[endpoint]) {
        state[endpoint] = {
          loading: false,
          error: null,
          lastFetched: null,
          data: null,
          retryCount: 0,
        };
      }
      state[endpoint].error = error;
      state[endpoint].loading = false;
    },

    // Set data for an endpoint
    setData: (state, action: PayloadAction<{ endpoint: string; data: any }>) => {
      const { endpoint, data } = action.payload;
      if (!state[endpoint]) {
        state[endpoint] = {
          loading: false,
          error: null,
          lastFetched: null,
          data: null,
          retryCount: 0,
        };
      }
      state[endpoint].data = data;
      state[endpoint].lastFetched = Date.now();
      state[endpoint].loading = false;
      state[endpoint].error = null;
    },

    // Increment retry count
    incrementRetryCount: (state, action: PayloadAction<string>) => {
      const endpoint = action.payload;
      if (!state[endpoint]) {
        state[endpoint] = {
          loading: false,
          error: null,
          lastFetched: null,
          data: null,
          retryCount: 0,
        };
      }
      state[endpoint].retryCount += 1;
    },

    // Reset retry count
    resetRetryCount: (state, action: PayloadAction<string>) => {
      const endpoint = action.payload;
      if (state[endpoint]) {
        state[endpoint].retryCount = 0;
      }
    },

    // Clear endpoint data
    clearEndpoint: (state, action: PayloadAction<string>) => {
      delete state[action.payload];
    },

    // Clear all API state
    clearAllAPI: (state) => {
      Object.keys(state).forEach((key) => {
        delete state[key];
      });
    },

    // Set multiple endpoints loading
    setMultipleLoading: (
      state,
      action: PayloadAction<{ endpoints: string[]; loading: boolean }>
    ) => {
      const { endpoints, loading } = action.payload;
      endpoints.forEach((endpoint) => {
        if (!state[endpoint]) {
          state[endpoint] = {
            loading: false,
            error: null,
            lastFetched: null,
            data: null,
            retryCount: 0,
          };
        }
        state[endpoint].loading = loading;
      });
    },

    // Set multiple endpoints error
    setMultipleError: (
      state,
      action: PayloadAction<{ endpoints: string[]; error: string | null }>
    ) => {
      const { endpoints, error } = action.payload;
      endpoints.forEach((endpoint) => {
        if (!state[endpoint]) {
          state[endpoint] = {
            loading: false,
            error: null,
            lastFetched: null,
            data: null,
            retryCount: 0,
          };
        }
        state[endpoint].error = error;
        state[endpoint].loading = false;
      });
    },
  },
});

// Export actions
export const {
  setLoading,
  setError,
  setData,
  incrementRetryCount,
  resetRetryCount,
  clearEndpoint,
  clearAllAPI,
  setMultipleLoading,
  setMultipleError,
} = apiSlice.actions;

// Export reducer
export default apiSlice.reducer;
