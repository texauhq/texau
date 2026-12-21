// Constants for settings pages

// API Configuration
export const API_CONFIG = {
  MAX_API_KEYS: 10,
  KEY_MASK_LENGTH: 20,
  DEFAULT_WORKSPACE: "default",
} as const;

// UI Constants
export const UI_CONSTANTS = {
  ANIMATION_DURATION: 200,
  DEBOUNCE_DELAY: 300,
  PAGINATION_SIZE: 20,
  MAX_INVOICE_ITEMS: 50,
} as const;

// Status Types
export const STATUS_TYPES = {
  ACTIVE: "active",
  INACTIVE: "inactive",
  EXPIRED: "expired",
  PAID: "Paid",
  PENDING: "Pending",
  FAILED: "Failed",
} as const;

// Permission Types
export const PERMISSION_TYPES = {
  READ: "read",
  WRITE: "write",
  ADMIN: "admin",
} as const;

// Workspace Options
export const WORKSPACE_OPTIONS = [
  { value: "default", label: "Default Workspace" },
  { value: "development", label: "Development" },
  { value: "staging", label: "Staging" },
  { value: "production", label: "Production" },
] as const;

// Access Types
export const ACCESS_TYPES = [
  { value: "admin", label: "Admin" },
  { value: "member", label: "Member" },
  { value: "viewer", label: "Viewer" },
] as const;

// Integration Categories
export const INTEGRATION_CATEGORIES = [
  { value: "all", label: "All" },
  { value: "marketing", label: "Marketing" },
  { value: "crm", label: "CRM" },
  { value: "email", label: "Email" },
] as const;

// ARIA Labels
export const ARIA_LABELS = {
  COPY_API_KEY: "Copy API key to clipboard",
  TOGGLE_KEY_VISIBILITY: "Toggle API key visibility",
  REVOKE_API_KEY: "Revoke API key",
  GENERATE_NEW_KEY: "Generate new API key",
  UPGRADE_PLAN: "Upgrade to higher plan",
  EXPORT_DATA: "Export data",
  SEARCH_ACTIVITIES: "Search activities",
  CLOSE_MODAL: "Close modal",
} as const;

// Role Badge Styles using brand colors
export const ROLE_BADGE_STYLES = {
  owner: {
    bg: 'bg-primary/10',
    text: 'text-primary',
    border: 'border-primary/20',
    label: 'Owner',
  },
  admin: {
    bg: 'bg-primary/10',
    text: 'text-primary',
    border: 'border-primary/20',
    label: 'Admin',
  },
  member: {
    bg: 'bg-success/10',
    text: 'text-success',
    border: 'border-success/20',
    label: 'Member',
  },
  viewer: {
    bg: 'bg-muted-foreground/10',
    text: 'text-muted-foreground',
    border: 'border-muted-foreground/20',
    label: 'Viewer',
  },
} as const;

// Status Badge Styles using brand colors
export const STATUS_BADGE_STYLES = {
  active: {
    bg: 'bg-success/10',
    text: 'text-success',
    dot: 'bg-success',
    label: 'Active',
  },
  inactive: {
    bg: 'bg-muted-foreground/10',
    text: 'text-muted-foreground',
    dot: 'bg-muted-foreground',
    label: 'Inactive',
  },
  pending: {
    bg: 'bg-warning/10',
    text: 'text-warning',
    dot: 'bg-warning',
    label: 'Pending',
  },
  expired: {
    bg: 'bg-destructive/10',
    text: 'text-destructive',
    dot: 'bg-destructive',
    label: 'Expired',
  },
  paid: {
    bg: 'bg-success/10',
    text: 'text-success',
    dot: 'bg-success',
    label: 'Paid',
  },
  failed: {
    bg: 'bg-destructive/10',
    text: 'text-destructive',
    dot: 'bg-destructive',
    label: 'Failed',
  },
} as const;

// Helper function to get role badge styles
export const getRoleBadgeStyles = (role: keyof typeof ROLE_BADGE_STYLES) => {
  return ROLE_BADGE_STYLES[role] || ROLE_BADGE_STYLES.member;
};

// Helper function to get status badge styles
export const getStatusBadgeStyles = (status: string) => {
  const normalizedStatus = status.toLowerCase() as keyof typeof STATUS_BADGE_STYLES;
  return STATUS_BADGE_STYLES[normalizedStatus] || STATUS_BADGE_STYLES.inactive;
};
