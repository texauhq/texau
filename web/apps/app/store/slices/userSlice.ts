import { createSlice, createAsyncThunk, PayloadAction } from "@reduxjs/toolkit";
import {
  UserState,
  User,
  UserResponse,
  UpdateUserRequest,
  UpdateUserResponse,
  Workspace,
  Organization,
  AvailableWorkspace,
  ApiResponse,
  ApiError,
} from "../types";
import { createApiClient } from "../../services/apiClient";
import { type AccountFailure, ensureAccount } from "@/lib/ensureAccount";
import { isHosted } from "@/lib/edition";

// Initial state
const initialState: UserState = {
  currentUser: null,
  isLoading: false,
  error: null,
  accountFailure: null,
  lastFetched: null,
  workspaces: [],
  organizations: [],
  isAuthenticated: false,
  profileUpdateInProgress: false,
  availableWorkspaces: [],
};

// Loads the user. On TexAu Cloud "User not found" means that sign-up did not finish, so it is
// finished once here and the user is loaded once more. Any other failure goes to the caller.
async function loadUser(token: string): Promise<UserResponse> {
  const load = async () =>
    (await createApiClient(token).get<UserResponse>("/users/me")).data;
  try {
    return await load();
  } catch (error) {
    const { status, message } = error as ApiError;
    if (!isHosted() || status !== 401 || message !== "User not found") {
      throw error;
    }
    const account = await ensureAccount(() => Promise.resolve(token));
    if (!account.ok) {
      throw { ...(error as ApiError), accountFailure: account.reason };
    }
    return load();
  }
}

// What a failed load leaves behind. accountFailure is set when sign-up itself was refused, so
// the error screen can say why.
type LoadError = { message: string; accountFailure?: AccountFailure };

function loadError(error: unknown, fallback: string): LoadError {
  const { message, accountFailure } = error as Partial<LoadError>;
  return { message: message || fallback, accountFailure };
}

// Async thunks
export const fetchUser = createAsyncThunk<UserResponse, string, { rejectValue: LoadError }>(
  "user/fetchUser",
  async (token, { rejectWithValue }) => {
    try {
      if (!token) {
        throw new Error("No authentication token available");
      }

      return await loadUser(token);
    } catch (error) {
      return rejectWithValue(loadError(error, "Failed to fetch user"));
    }
  }
);

export const updateUser = createAsyncThunk<
  UpdateUserResponse,
  { userData: UpdateUserRequest; token: string },
  { rejectValue: string }
>("user/updateUser", async ({ userData, token }, { rejectWithValue }) => {
  try {
    if (!token) {
      throw new Error("No authentication token available");
    }

    const apiClient = createApiClient(token);
    const response: ApiResponse<UpdateUserResponse> = await apiClient.put("/users/me", userData);

    return response.data;
  } catch (error) {
    const apiError = error as ApiError;
    return rejectWithValue(apiError.message || "Failed to update user");
  }
});

export const refreshUserData = createAsyncThunk<UserResponse, string, { rejectValue: LoadError }>(
  "user/refreshUserData",
  async (token, { rejectWithValue }) => {
    try {
      if (!token) {
        throw new Error("No authentication token available");
      }

      return await loadUser(token);
    } catch (error) {
      return rejectWithValue(loadError(error, "Failed to refresh user data"));
    }
  }
);

// User slice
export const userSlice = createSlice({
  name: "user",
  initialState,
  reducers: {
    // Clear user data
    clearUser: (state) => {
      state.currentUser = null;
      state.isAuthenticated = false;
      state.workspaces = [];
      state.organizations = [];
      state.availableWorkspaces = [];
      state.error = null;
      state.lastFetched = null;
    },

    // Clear error
    clearError: (state) => {
      state.error = null;
    },

    // Set authentication status
    setAuthenticated: (state, action: PayloadAction<boolean>) => {
      state.isAuthenticated = action.payload;
    },

    // Set user data directly (for optimistic updates)
    setUserData: (state, action: PayloadAction<User>) => {
      state.currentUser = action.payload;
      state.workspaces = action.payload.Workspace || [];
      state.organizations = action.payload.organization || [];
      state.availableWorkspaces = action.payload.availableWorkspaces || [];
      state.isAuthenticated = true;
    },

    // Update user profile optimistically
    updateUserOptimistically: (state, action: PayloadAction<UpdateUserRequest>) => {
      if (state.currentUser) {
        state.currentUser = {
          ...state.currentUser,
          ...action.payload,
        };
      }
    },

    // Set workspaces
    setWorkspaces: (state, action: PayloadAction<Workspace[]>) => {
      state.workspaces = action.payload;
    },

    // Set organizations
    setOrganizations: (state, action: PayloadAction<Organization[]>) => {
      state.organizations = action.payload;
    },

    // Set loading state
    setLoading: (state, action: PayloadAction<boolean>) => {
      state.isLoading = action.payload;
    },

    // Update workspace name in state (optimistic update)
    updateWorkspaceInState: (state, action: PayloadAction<{ workspaceId: string; name: string }>) => {
      const { workspaceId, name } = action.payload;

      // Update in workspaces array
      const workspaceIndex = state.workspaces.findIndex(w => w.id === workspaceId);
      if (workspaceIndex !== -1) {
        state.workspaces[workspaceIndex].name = name;
      }

      // Update in current user's Workspace array
      if (state.currentUser && state.currentUser.Workspace) {
        const userWorkspaceIndex = state.currentUser.Workspace.findIndex(w => w.id === workspaceId);
        if (userWorkspaceIndex !== -1) {
          state.currentUser.Workspace[userWorkspaceIndex].name = name;
        }
      }
    },
  },
  extraReducers: (builder) => {
    builder
      // Fetch user
      .addCase(fetchUser.pending, (state) => {
        state.isLoading = true;
        state.error = null;
        state.accountFailure = null;
      })
      .addCase(fetchUser.fulfilled, (state, action) => {
        state.isLoading = false;
        state.currentUser = action.payload.data;
        state.workspaces = action.payload.data.Workspace || [];
        state.organizations = action.payload.data.organization || [];
        state.availableWorkspaces = action.payload.data.availableWorkspaces || [];
        state.isAuthenticated = true;
        state.lastFetched = Date.now();
        state.error = null;
      })
      .addCase(fetchUser.rejected, (state, action) => {
        state.isLoading = false;
        state.error = action.payload?.message || "Failed to fetch user";
        state.accountFailure = action.payload?.accountFailure ?? null;
        state.isAuthenticated = false;
      })

      // Update user
      .addCase(updateUser.pending, (state) => {
        state.profileUpdateInProgress = true;
        state.error = null;
      })
      .addCase(updateUser.fulfilled, (state, action) => {
        state.profileUpdateInProgress = false;
        state.currentUser = action.payload.data;
        state.workspaces = action.payload.data.Workspace || [];
        state.organizations = action.payload.data.organization || [];
        state.availableWorkspaces = action.payload.data.availableWorkspaces || [];
        state.lastFetched = Date.now();
        state.error = null;
      })
      .addCase(updateUser.rejected, (state, action) => {
        state.profileUpdateInProgress = false;
        state.error = action.payload || "Failed to update user";
      })

      // Refresh user data
      .addCase(refreshUserData.pending, (state) => {
        state.error = null;
        state.accountFailure = null;
      })
      .addCase(refreshUserData.fulfilled, (state, action) => {
        state.currentUser = action.payload.data;
        state.workspaces = action.payload.data.Workspace || [];
        state.organizations = action.payload.data.organization || [];
        state.availableWorkspaces = action.payload.data.availableWorkspaces || [];
        state.lastFetched = Date.now();
        state.error = null;
      })
      .addCase(refreshUserData.rejected, (state, action) => {
        state.error = action.payload?.message || "Failed to refresh user data";
        state.accountFailure = action.payload?.accountFailure ?? null;
      });
  },
});

// Export actions
export const {
  clearUser,
  clearError,
  setAuthenticated,
  setUserData,
  updateUserOptimistically,
  setWorkspaces,
  setOrganizations,
  setLoading,
  updateWorkspaceInState,
} = userSlice.actions;

// Export reducer
export default userSlice.reducer;
