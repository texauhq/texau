/**
 * Role definitions and utilities for workspace access control
 * Single source of truth for all role-related logic
 */

export type UserRole = 'OWNER' | 'ADMIN' | 'MEMBER' | 'EDITOR' | 'VIEWER';

/** Product roles. Owner outranks admin. Admin outranks member. */
export type Role = 'owner' | 'admin' | 'member';

/**
 * Roles that have access to billing features
 * Billing is restricted to OWNER. ADMIN, MEMBER, EDITOR, and VIEWER must not see billing
 */
export const BILLING_ALLOWED_ROLES: UserRole[] = ['OWNER'];

/**
 * Role display information, using the design system's Badge variants for role colour
 */
export interface RoleInfo {
    label: string;
    badgeVariant: 'purple' | 'success' | 'default' | 'teal' | 'secondary';
    description: string;
}

/**
 * Role information map with badge variant and description
 */
export const ROLE_INFO_MAP: Record<UserRole, RoleInfo> = {
    OWNER: {
        label: 'Owner',
        badgeVariant: 'purple',
        description: 'Full access to all workspace features and settings'
    },
    ADMIN: {
        label: 'Admin',
        badgeVariant: 'success',
        description: 'Can manage workspace settings and members'
    },
    MEMBER: {
        label: 'Member',
        badgeVariant: 'default',
        description: 'Can view and edit workspace content'
    },
    EDITOR: {
        label: 'Member',
        badgeVariant: 'teal',
        description: 'Can edit workspace content'
    },
    VIEWER: {
        label: 'Member',
        badgeVariant: 'secondary',
        description: 'Read-only access to workspace content'
    }
};

/**
 * Default role info for unknown roles
 */
export const DEFAULT_ROLE_INFO: RoleInfo = {
    label: 'Custom',
    badgeVariant: 'secondary',
    description: 'Custom role'
};

/**
 * Get role display information
 * @param role - The user's role
 * @returns Role information including badge variant and description
 */
export const getRoleInfo = (role: string): RoleInfo => {
    return ROLE_INFO_MAP[role as UserRole] || { ...DEFAULT_ROLE_INFO, label: role };
};

/**
 * Check if a role has access to billing features
 * @param role - The user's role
 * @returns True if the role can access billing
 */
export const canAccessBilling = (role: string): boolean => {
    return BILLING_ALLOWED_ROLES.includes(role as UserRole);
};

const ROLE_RANK: Record<Role, number> = {
    member: 0,
    admin: 1,
    owner: 2,
};

const ROLE_TITLE: Record<Role, string> = {
    owner: 'Owner',
    admin: 'Admin',
    member: 'Member',
};

/**
 * Only the exact upper-case strings OWNER and ADMIN map to those roles.
 * A missing workspace role, and every other value, is member.
 */
export const toRole = (raw: string | null | undefined): Role => {
    if (raw === 'OWNER') return 'owner';
    if (raw === 'ADMIN') return 'admin';
    return 'member';
};

/** A role can do its own rank and every lower rank. */
export const can = (role: Role, need: Role): boolean => {
    return ROLE_RANK[role] >= ROLE_RANK[need];
};

const askFor = (need: Role): string => {
    if (need === 'owner') return 'Ask an Owner to do this.';
    if (need === 'admin') return 'Ask an Admin or Owner to do this.';
    return 'Ask a Member, an Admin, or an Owner to do this.';
};

export const denyMessage = (role: Role, need: Role): string => {
    return `Your role is ${ROLE_TITLE[role]}. ${askFor(need)}`;
};
