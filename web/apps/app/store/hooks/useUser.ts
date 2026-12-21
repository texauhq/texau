import { useCallback, useMemo } from "react";
import { useSelector, useDispatch } from "react-redux";
import { RootState, AppDispatch, UpdateUserRequest } from "../types";
import {
  fetchUser,
  updateUser,
  refreshUserData,
  clearUser,
  clearError,
  setUserData,
  updateUserOptimistically,
} from "../slices/userSlice";
import { clearActiveWorkspace } from "../slices/workspaceSlice";
import { clearWorkspaceStorage } from "../../utils/workspace";
import { useStableAuth } from "@repo/auth/client";
import {
  selectCurrentUser,
  selectUserLoading,
  selectUserError,
  selectIsAuthenticated,
  selectUserWorkspaces,
  selectUserOrganizations,
  selectProfileUpdateInProgress,
  selectUserFullName,
  selectUserInitials,
  selectUserEmail,
  selectUserID,
  selectActiveWorkspace,
  selectActiveOrganization,
  selectUserProfile,
  selectUserWorkspaceInfo,
} from "../selectors";

// Main user hook
export const useUser = () => {
  const dispatch = useDispatch<AppDispatch>();
  const { getToken } = useStableAuth();

  // Selectors
  const user = useSelector(selectCurrentUser);
  const isLoading = useSelector(selectUserLoading);
  const error = useSelector(selectUserError);
  const isAuthenticated = useSelector(selectIsAuthenticated);
  const workspaces = useSelector(selectUserWorkspaces);
  const organizations = useSelector(selectUserOrganizations);
  const profileUpdateInProgress = useSelector(selectProfileUpdateInProgress);

  // Actions
  const refetchUser = useCallback(async () => {
    try {
      const token = await getToken();
      if (token) {
        await dispatch(fetchUser(token)).unwrap();
      }
    } catch (error) {
      console.error("Failed to fetch user:", error);
    }
  }, [dispatch, getToken]);

  const updateUserProfile = useCallback(
    async (userData: UpdateUserRequest) => {
      try {
        const token = await getToken();
        if (token) {
          await dispatch(updateUser({ userData, token })).unwrap();
        }
      } catch (error) {
        console.error("Failed to update user:", error);
        throw error;
      }
    },
    [dispatch, getToken]
  );

  const refreshUser = useCallback(async () => {
    try {
      const token = await getToken();
      if (token) {
        await dispatch(refreshUserData(token)).unwrap();
      }
    } catch (error) {
      console.error("Failed to refresh user:", error);
    }
  }, [dispatch, getToken]);

  const clearUserData = useCallback(() => {
    // Clear user data
    dispatch(clearUser());
    // Clear workspace state and localStorage
    dispatch(clearActiveWorkspace());
    clearWorkspaceStorage();
  }, [dispatch]);

  const clearUserError = useCallback(() => {
    dispatch(clearError());
  }, [dispatch]);

  const setUserDataDirectly = useCallback(
    (userData: any) => {
      dispatch(setUserData(userData));
    },
    [dispatch]
  );

  const updateUserOptimisticallyAction = useCallback(
    (userData: UpdateUserRequest) => {
      dispatch(updateUserOptimistically(userData));
    },
    [dispatch]
  );

  // Memoize return object to prevent reference changes on rerenders
  return useMemo(
    () => ({
      // State
      user,
      isLoading,
      error,
      isAuthenticated,
      workspaces,
      organizations,
      profileUpdateInProgress,

      // Actions
      refetchUser,
      updateUserProfile,
      refreshUser,
      clearUserData,
      clearUserError,
      setUserDataDirectly,
      updateUserOptimisticallyAction,
    }),
    [
      user,
      isLoading,
      error,
      isAuthenticated,
      workspaces,
      organizations,
      profileUpdateInProgress,
      refetchUser,
      updateUserProfile,
      refreshUser,
      clearUserData,
      clearUserError,
      setUserDataDirectly,
      updateUserOptimisticallyAction,
    ]
  );
};

// Computed user data hook
export const useUserComputed = () => {
  const fullName = useSelector(selectUserFullName);
  const initials = useSelector(selectUserInitials);
  const email = useSelector(selectUserEmail);
  const userId = useSelector(selectUserID);
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const activeOrganization = useSelector(selectActiveOrganization);

  return {
    fullName,
    initials,
    email,
    userId,
    activeWorkspace,
    activeOrganization,
  };
};

// User profile hook (combined state)
export const useUserProfile = () => {
  const profile = useSelector(selectUserProfile);
  const workspaceInfo = useSelector(selectUserWorkspaceInfo);

  return {
    ...profile,
    ...workspaceInfo,
  };
};

// User workspace hook
export const useUserWorkspaces = () => {
  const workspaces = useSelector(selectUserWorkspaces);
  const activeWorkspace = useSelector(selectActiveWorkspace);

  return {
    workspaces,
    activeWorkspace,
    hasWorkspaces: workspaces.length > 0,
  };
};

// User organizations hook
export const useUserOrganizations = () => {
  const organizations = useSelector(selectUserOrganizations);
  const activeOrganization = useSelector(selectActiveOrganization);

  return {
    organizations,
    activeOrganization,
    hasOrganizations: organizations.length > 0,
  };
};

// User authentication hook
export const useUserAuth = () => {
  const isAuthenticated = useSelector(selectIsAuthenticated);
  const user = useSelector(selectCurrentUser);
  const isLoading = useSelector(selectUserLoading);
  const error = useSelector(selectUserError);

  return {
    isAuthenticated,
    user,
    isLoading,
    error,
    isLoggedIn: isAuthenticated && !!user,
  };
};

// User loading states hook
export const useUserLoading = () => {
  const isLoading = useSelector(selectUserLoading);
  const profileUpdateInProgress = useSelector(selectProfileUpdateInProgress);

  return {
    isLoading,
    profileUpdateInProgress,
    isAnyLoading: isLoading || profileUpdateInProgress,
  };
};

// User error handling hook
export const useUserError = () => {
  const error = useSelector(selectUserError);
  const dispatch = useDispatch<AppDispatch>();

  const clearError = useCallback(() => {
    dispatch(clearError());
  }, [dispatch]);

  return {
    error,
    hasError: !!error,
    clearError,
  };
};
