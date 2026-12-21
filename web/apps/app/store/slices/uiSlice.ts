import { createSlice, PayloadAction } from "@reduxjs/toolkit";
import { UIState, Notification } from "../types";

// Initial state
const initialState: UIState = {
  // Removed theme from UI state
  sidebar: {
    isOpen: true,
    isCollapsed: false,
  },
  modals: {},
  notifications: [],
};

// UI slice
export const uiSlice = createSlice({
  name: "ui",
  initialState,
  reducers: {
    // Removed theme actions

    // Sidebar actions
    toggleSidebar: (state) => {
      state.sidebar.isOpen = !state.sidebar.isOpen;
    },
    setSidebarOpen: (state, action: PayloadAction<boolean>) => {
      state.sidebar.isOpen = action.payload;
    },
    toggleSidebarCollapse: (state) => {
      state.sidebar.isCollapsed = !state.sidebar.isCollapsed;
    },
    setSidebarCollapsed: (state, action: PayloadAction<boolean>) => {
      state.sidebar.isCollapsed = action.payload;
    },

    // Modal actions
    openModal: (state, action: PayloadAction<string>) => {
      state.modals[action.payload] = true;
    },
    closeModal: (state, action: PayloadAction<string>) => {
      state.modals[action.payload] = false;
    },
    closeAllModals: (state) => {
      state.modals = {};
    },

    // Notification actions
    addNotification: (state, action: PayloadAction<Omit<Notification, "id" | "timestamp">>) => {
      const notification: Notification = {
        ...action.payload,
        id: `notification_${Date.now()}_${Math.random().toString(36).substr(2, 9)}`,
        timestamp: Date.now(),
      };
      state.notifications.push(notification);
    },
    removeNotification: (state, action: PayloadAction<string>) => {
      state.notifications = state.notifications.filter(
        (notification) => notification.id !== action.payload
      );
    },
    markNotificationAsRead: (state, action: PayloadAction<string>) => {
      const notification = state.notifications.find((n) => n.id === action.payload);
      if (notification) {
        notification.read = true;
      }
    },
    markAllNotificationsAsRead: (state) => {
      state.notifications.forEach((notification) => {
        notification.read = true;
      });
    },
    clearAllNotifications: (state) => {
      state.notifications = [];
    },

    // Utility actions
    resetUI: (state) => {
      // Removed theme reset
      state.sidebar = {
        isOpen: true,
        isCollapsed: false,
      };
      state.modals = {};
      state.notifications = [];
    },
  },
});

// Export actions
export const {
  // Removed setTheme export
  toggleSidebar,
  setSidebarOpen,
  toggleSidebarCollapse,
  setSidebarCollapsed,
  openModal,
  closeModal,
  closeAllModals,
  addNotification,
  removeNotification,
  markNotificationAsRead,
  markAllNotificationsAsRead,
  clearAllNotifications,
  resetUI,
} = uiSlice.actions;

// Export reducer
export default uiSlice.reducer;
