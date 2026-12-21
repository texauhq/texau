import type { AccountFailure } from '@/lib/ensureAccount';
import { WorkspaceState } from "../types/workspace";
import type { WorkbookState } from "./slices/workbookSlice";

// Core user types
export interface User {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  Workspace: Workspace[];
  organization: Organization[];
  isOnboarded?: boolean;
  /** Local sign-in only: false until the user opens the verify link. */
  emailVerified?: boolean;
  /** True when the user may call the admin routes. Missing means false. */
  isPlatformAdmin?: boolean;
  availableWorkspaces?: AvailableWorkspace[];
}

export interface Workspace {
  id: string;
  name: string;
  slug?: string;
  orgId: string;
  memberId: string;
  role: string;
  isReadOnly?: boolean;
  /** When this user last opened it. Null when that was never recorded. */
  lastOpened?: string | null;
  memberCount?: number;
  readOnlyReason?: string; // 'trial_expired' | 'past_due' | 'downgrade' | 'subscription_canceled'
}

export interface AvailableWorkspace {
  id: string;
  name: string;
  orgId: string;
}

export interface Organization {
  id: string;
  name: string;
  slug: string;
}

// API response types
export interface ApiResponse<T = any> {
  data: T;
  status: number;
  message?: string;
}

export interface ApiError {
  message: string;
  status: number;
  code?: string;
}

// User state interface
export interface UserState {
  currentUser: User | null;
  isLoading: boolean;
  error: string | null;
  /** Why sign-up was refused, when that is the reason for error. */
  accountFailure: AccountFailure | null;
  lastFetched: number | null;
  workspaces: Workspace[];
  organizations: Organization[];
  isAuthenticated: boolean;
  profileUpdateInProgress: boolean;
  availableWorkspaces: AvailableWorkspace[];
}

// UI state interface
export interface UIState {
  // Removed theme from UIState type
  sidebar: {
    isOpen: boolean;
    isCollapsed: boolean;
  };
  modals: {
    [key: string]: boolean;
  };
  notifications: Notification[];
}

// API state interface
export interface APIState {
  [endpoint: string]: {
    loading: boolean;
    error: string | null;
    lastFetched: number | null;
    data: any;
    retryCount: number;
  };
}

// Notification interface
export interface Notification {
  id: string;
  type: "success" | "error" | "warning" | "info";
  title: string;
  message: string;
  timestamp: number;
  read: boolean;
}

// Root state interface
export interface RootState {
  user: UserState;
  workspace: WorkspaceState;
  workbook: WorkbookState;
  ui: UIState;
  api: APIState;
  _persist?: {
    version: number;
    rehydrated: boolean;
  };
}

// App Dispatch type
export type AppDispatch = any; // Will be properly typed by Redux Toolkit

// Action types
export interface AsyncThunkConfig {
  state: RootState;
  dispatch: AppDispatch;
  extra?: unknown;
  rejectValue?: string;
  serializedErrorType?: unknown;
  pendingMeta?: unknown;
  fulfilledMeta?: unknown;
  rejectedMeta?: unknown;
}

// API response types
export interface UserResponse {
  message: string;
  data: User;
}

export interface UpdateUserRequest {
  firstName?: string;
  lastName?: string;
  email?: string;
  isOnboarded?: boolean;
  avatarUrl?: string;
  settings?: Record<string, any>;
}

export interface UpdateUserResponse {
  message: string;
  data: User;
}

// Selector types
export type UserSelector<T> = (state: RootState) => T;
export type UserSelectorWithProps<T, P> = (state: RootState, props: P) => T;

// Hook types
export interface UseUserReturn {
  user: User | null;
  isLoading: boolean;
  error: string | null;
  isAuthenticated: boolean;
  workspaces: Workspace[];
  organizations: Organization[];
  refetchUser: () => Promise<void>;
  updateUser: (data: UpdateUserRequest) => Promise<void>;
  clearError: () => void;
}

// Middleware types
export interface AnalyticsEvent {
  type: string;
  payload: Record<string, any>;
  timestamp: number;
  userId?: string;
}

export interface LogEntry {
  level: "info" | "warn" | "error" | "debug";
  message: string;
  timestamp: number;
  action?: string;
  state?: any;
}

// Error types
export interface ReduxError {
  message: string;
  code?: string;
  stack?: string;
  timestamp: number;
  action?: string;
}

// Environment types
export interface StoreConfig {
  devTools: boolean;
  middleware: any[];
  preloadedState?: Partial<RootState>;
  serializableCheck: boolean;
  immutableCheck: boolean;
}
