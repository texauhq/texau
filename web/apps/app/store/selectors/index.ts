import { createSelector } from "@reduxjs/toolkit";
import { RootState, User, Workspace, Organization } from "../types";

// Base selectors
const selectUserState = (state: RootState) => state.user;
const selectWorkspaceState = (state: RootState) => state.workspace;
const selectWorkbookState = (state: RootState) => state.workbook;
const selectUIState = (state: RootState) => state.ui;
const selectAPIState = (state: RootState) => state.api;

// User selectors
export const selectCurrentUser = createSelector(
  [selectUserState],
  (userState) => userState.currentUser
);

export const selectUserLoading = createSelector(
  [selectUserState],
  (userState) => userState.isLoading
);

export const selectUserError = createSelector([selectUserState], (userState) => userState.error);

export const selectIsAuthenticated = createSelector(
  [selectUserState],
  (userState) => userState.isAuthenticated
);

export const selectUserWorkspaces = createSelector(
  [selectUserState],
  (userState) => userState.workspaces
);

export const selectUserOrganizations = createSelector(
  [selectUserState],
  (userState) => userState.organizations
);

export const selectAvailableWorkspaces = createSelector(
  [selectUserState],
  (userState) => userState.availableWorkspaces
);

export const selectProfileUpdateInProgress = createSelector(
  [selectUserState],
  (userState) => userState.profileUpdateInProgress
);

export const selectLastFetched = createSelector(
  [selectUserState],
  (userState) => userState.lastFetched
);

// Computed user selectors
export const selectUserFullName = createSelector([selectCurrentUser], (user) =>
  user ? `${user.firstName} ${user.lastName}` : ""
);

export const selectUserInitials = createSelector([selectCurrentUser], (user) => {
  if (!user) return "";
  return `${user.firstName.charAt(0)}${user.lastName.charAt(0)}`.toUpperCase();
});

export const selectUserEmail = createSelector([selectCurrentUser], (user) => user?.email || "");

export const selectUserID = createSelector([selectCurrentUser], (user) => user?.id || "");

export const selectIsOnboarded = createSelector(
  [selectCurrentUser],
  (user) => user?.isOnboarded ?? false
);

// Workspace state selectors - with null safety for SSR/hydration
export const selectActiveWorkspaceId = createSelector(
  [selectWorkspaceState],
  (workspaceState) => workspaceState?.activeWorkspaceId ?? null
);

export const selectIsWorkspaceInitialized = createSelector(
  [selectWorkspaceState],
  (workspaceState) => workspaceState?.isInitialized ?? false
);

export const selectIsWorkspaceSwitching = createSelector(
  [selectWorkspaceState],
  (workspaceState) => workspaceState?.isSwitching ?? false
);

export const selectWorkspaceError = createSelector(
  [selectWorkspaceState],
  (workspaceState) => workspaceState?.error ?? null
);

// Active workspace selector - uses activeWorkspaceId from workspace slice
// Returns null until workspace is initialized to prevent showing wrong workspace during initialization
export const selectActiveWorkspace = createSelector(
  [selectActiveWorkspaceId, selectUserWorkspaces, selectIsWorkspaceInitialized],
  (activeId, workspaces, isInitialized) => {
    // Wait for initialization to complete before returning any workspace
    if (!isInitialized) {
      return null;
    }

    // If we have an activeId, try to find the matching workspace
    if (activeId) {
      const activeWorkspace = workspaces.find((w) => w.id === activeId);
      // Return the workspace if found, otherwise null
      return activeWorkspace || null;
    }
    // Only fall back to first workspace when there's explicitly no activeId and we're initialized
    return workspaces[0] || null;
  }
);

export const selectActiveWorkspaceOrganizationId = createSelector(
  [selectActiveWorkspace],
  (workspace) => workspace?.orgId || null
);

// Workbook selectors
export const selectActiveWorkbookId = createSelector(
  [selectWorkbookState],
  (workbookState) => workbookState?.activeWorkbookId ?? null,
);

export const selectActiveWorkbookName = createSelector(
  [selectWorkbookState],
  (workbookState) => workbookState?.activeWorkbookName ?? null,
);

export const selectActiveWorkbookDescription = createSelector(
  [selectWorkbookState],
  (workbookState) => workbookState?.activeWorkbookDescription ?? null,
);

export const selectIsActiveWorkspaceReadOnly = createSelector(
  [selectActiveWorkspace],
  (workspace) => workspace?.isReadOnly ?? false
);

export const selectWorkspaceNames = createSelector([selectUserWorkspaces], (workspaces) =>
  workspaces.map((workspace) => workspace.name)
);

// Organization selectors
export const selectActiveOrganization = createSelector(
  [selectUserOrganizations],
  (organizations) => organizations[0] || null
);

export const selectOrganizationNames = createSelector([selectUserOrganizations], (organizations) =>
  organizations.map((org) => org.name)
);

export const selectOrganizationSlugs = createSelector([selectUserOrganizations], (organizations) =>
  organizations.map((org) => org.slug)
);

// UI selectors
// Removed selectTheme selector

export const selectSidebarState = createSelector([selectUIState], (uiState) => uiState.sidebar);

export const selectSidebarOpen = createSelector(
  [selectUIState],
  (uiState) => uiState.sidebar.isOpen
);

export const selectSidebarCollapsed = createSelector(
  [selectUIState],
  (uiState) => uiState.sidebar.isCollapsed
);

export const selectModals = createSelector([selectUIState], (uiState) => uiState.modals);

export const selectNotifications = createSelector(
  [selectUIState],
  (uiState) => uiState.notifications
);

export const selectUnreadNotifications = createSelector([selectNotifications], (notifications) =>
  notifications.filter((notification) => !notification.read)
);

export const selectUnreadNotificationCount = createSelector(
  [selectUnreadNotifications],
  (unreadNotifications) => unreadNotifications.length
);

// API selectors
export const selectAPIEndpoint = (endpoint: string) =>
  createSelector(
    [selectAPIState],
    (apiState) =>
      apiState[endpoint] || {
        loading: false,
        error: null,
        lastFetched: null,
        data: null,
        retryCount: 0,
      }
  );

export const selectAPILoading = (endpoint: string) =>
  createSelector([selectAPIEndpoint(endpoint)], (endpointState) => endpointState.loading);

export const selectAPIError = (endpoint: string) =>
  createSelector([selectAPIEndpoint(endpoint)], (endpointState) => endpointState.error);

export const selectAPIData = (endpoint: string) =>
  createSelector([selectAPIEndpoint(endpoint)], (endpointState) => endpointState.data);

export const selectAPIRetryCount = (endpoint: string) =>
  createSelector([selectAPIEndpoint(endpoint)], (endpointState) => endpointState.retryCount);

// Combined selectors
export const selectUserProfile = createSelector(
  [selectCurrentUser, selectUserLoading, selectUserError, selectIsAuthenticated],
  (user, loading, error, isAuthenticated) => ({
    user,
    loading,
    error,
    isAuthenticated,
  })
);

export const selectUserWorkspaceInfo = createSelector(
  [selectUserWorkspaces, selectUserOrganizations],
  (workspaces, organizations) => ({
    workspaces,
    organizations,
    hasWorkspaces: workspaces.length > 0,
    hasOrganizations: organizations.length > 0,
  })
);

export const selectUIStateCombined = createSelector(
  [selectSidebarState, selectModals, selectNotifications],
  (sidebar, modals, notifications) => ({
    sidebar,
    modals,
    notifications,
  })
);

// Selector factories for dynamic endpoints
export const createAPIEndpointSelector = (endpoint: string) => {
  return createSelector(
    [selectAPIState],
    (apiState) =>
      apiState[endpoint] || {
        loading: false,
        error: null,
        lastFetched: null,
        data: null,
        retryCount: 0,
      }
  );
};

export const createAPILoadingSelector = (endpoint: string) => {
  return createSelector(
    [createAPIEndpointSelector(endpoint)],
    (endpointState) => endpointState.loading
  );
};

export const createAPIErrorSelector = (endpoint: string) => {
  return createSelector(
    [createAPIEndpointSelector(endpoint)],
    (endpointState) => endpointState.error
  );
};

export const createAPIDataSelector = (endpoint: string) => {
  return createSelector(
    [createAPIEndpointSelector(endpoint)],
    (endpointState) => endpointState.data
  );
};
