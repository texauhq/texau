/**
 * @fileoverview Members API Service
 *
 * This module provides API functions for managing workspace members and invitations.
 * It handles member management, role updates, invitation workflows, and member removal
 * operations with proper authentication and error handling.
 *
 */

import { env } from '@/env';
import { useApiClient } from '@/hooks/useApiClient';
import { getWorkspaceFromStorage } from '@/utils/workspace';

/**
 * User data structure from API response
 */
export interface User {
  /** Unique user identifier */
  id: string;
  /** User email address */
  email: string;
  /** User's first name */
  firstName: string;
  /** User's last name */
  lastName: string;
}

/**
 * Workspace member data structure
 */
export interface Member {
  /** Unique member identifier */
  id: string;
  /** Workspace identifier */
  workspaceId: string;
  /** User identifier */
  userId: string;
  /** Member role in the workspace */
  role: 'OWNER' | 'ADMIN' | 'MEMBER';
  /** ISO timestamp when member was deleted (null if active) */
  deletedAt: string | null;
  /** ISO timestamp when member was created */
  createdAt: string;
  /** ISO timestamp when member was last updated */
  updatedAt: string;
  /** Associated user data */
  user: User;
}

/**
 * API response structure for members endpoint
 */
export interface MembersResponse {
  /** Response message */
  message: string;
  /** Array of member data */
  data: Member[];
  /** Pagination information */
  pagination?: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

/**
 * Invited member data structure
 */
export interface InvitedMember {
  /** Unique invitation identifier */
  id: string;
  /** Workspace identifier */
  workspaceId: string;
  /** Email address of invited user */
  email: string;
  /** Role assigned to the invitation */
  role: 'OWNER' | 'ADMIN' | 'MEMBER';
  /** User ID of the person who sent the invitation */
  inviterUserId: string;
  /** ISO timestamp when invitation expires */
  expiresAt: string;
  /** ISO timestamp when invitation was accepted (null if pending) */
  acceptedAt: string | null;
  /** ISO timestamp when invitation was deleted (null if active) */
  deletedAt: string | null;
  /** ISO timestamp when invitation was created */
  createdAt: string;
  /** ISO timestamp when invitation was last updated */
  updatedAt: string;
  /** Workspace information (if available) */
  workspace?: {
    id: string;
    name: string;
  };
  /** Inviter information (if available) */
  inviter?: {
    id: string;
    email: string;
    firstName: string;
    lastName: string;
  };
}

/**
 * API response structure for invited members endpoint
 */
export interface InvitedMembersResponse {
  /** Response message */
  message: string;
  /** Array of invited member data */
  data: InvitedMember[];
}

/** POST /workspaces/:id/invites. inviteLink is set only when the server has no email. */
export interface InviteMemberResponse {
  message: string;
  inviteLink?: string;
}

export type InviteStatus = 'pending' | 'accepted' | 'declined' | 'expired';

/** GET /invites/:token. The token is the invite id. */
export type InviteLookup = {
  token: string;
  role: 'member' | 'admin';
  inviter: string;
  workspaceName: string;
  memberCount: number;
  expiresAt: string;
  status: InviteStatus;
  /** Sent by GET /invites/:token; optional for older backends. */
  workspaceId?: string;
};

/**
 * Query parameters for members API requests
 */
export interface MembersParams {
  /** Page number for pagination (1-based) */
  page?: number;
  /** Number of members per page */
  limit?: number;
  /** Search term to filter members */
  search?: string;
  /** Role filter */
  role?: string;
  /** Status filter */
  status?: string;
}

/**
 * Custom hook for members API operations
 *
 * Provides methods for managing workspace members including fetching members,
 * inviting new members, updating roles, removing members, and handling invitations
 * with proper authentication and error handling.
 *
 * @returns Object containing members API methods and authentication state
 *
 * @example
 * ```typescript
 * const { getMembers, inviteMember, updateMemberRole, isAuthReady } = useMembersApi();
 *
 * useEffect(() => {
 *   if (isAuthReady) {
 *     getMembers('workspace-id', { role: 'ADMIN' })
 *       .then(response => console.log(response.data))
 *       .catch(error => console.error('Failed to fetch members:', error));
 *   }
 * }, [isAuthReady]);
 * ```
 */
export const useMembersApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Fetches members for the current workspace
   *
   * @param params - Optional query parameters for filtering and pagination
   * @returns Promise resolving to members response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * // Fetch all members
   * const members = await getMembers();
   *
   * // Fetch only admin members
   * const admins = await getMembers({ role: 'ADMIN' });
   * ```
   */
  const getMembers = async (
    params: MembersParams = {}
  ): Promise<MembersResponse> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const queryParams = new URLSearchParams();

    if (params.page) queryParams.append('page', params.page.toString());
    if (params.limit) queryParams.append('limit', params.limit.toString());
    if (params.search) queryParams.append('search', params.search);
    if (params.role) queryParams.append('role', params.role);
    if (params.status) queryParams.append('status', params.status);

    const endpoint = `/workspaces/${workspaceId}/members${
      queryParams.toString() ? `?${queryParams.toString()}` : ''
    }`;

    const response = await apiClient.get<MembersResponse>(endpoint);
    return response.data;
  };

  /**
   * Invites a new member to the current workspace
   *
   * @param memberData - Member invitation data
   * @param memberData.email - Email address of the user to invite
   * @param memberData.role - Role to assign to the invited user
   * @returns Promise resolving to invitation result
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const result = await inviteMember({
   *   email: 'newuser@example.com',
   *   role: 'MEMBER'
   * });
   * ```
   */
  const inviteMember = async (memberData: {
    email: string;
    role: string;
  }): Promise<InviteMemberResponse> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/invites`;
    const response = await apiClient.post<InviteMemberResponse>(
      endpoint,
      memberData
    );
    return response.data;
  };

  /**
   * Updates a member's role in the current workspace
   *
   * @param memberId - Unique member identifier
   * @param role - New role to assign
   * @returns Promise resolving to updated member data
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const updatedMember = await updateMemberRole('member-456', 'ADMIN');
   * ```
   */
  const updateMemberRole = async (
    memberId: string,
    role: string
  ): Promise<Member> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/members/${memberId}`;
    const response = await apiClient.patch<Member>(endpoint, { role });
    return response.data;
  };

  /**
   * Removes a member from the current workspace
   *
   * @param memberId - Unique member identifier to remove
   * @returns Promise that resolves when removal is complete
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * await removeMember('member-456');
   * ```
   */
  const removeMember = async (memberId: string): Promise<void> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/members/${memberId}`;
    await apiClient.delete(endpoint);
  };

  /**
   * Fetches invited members for the current workspace
   *
   * @returns Promise resolving to invited members response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const invitedMembers = await getInvitedMembers();
   * console.log(invitedMembers.data); // Array of pending invitations
   * ```
   */
  const getInvitedMembers = async (): Promise<InvitedMembersResponse> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/invites`;
    try {
      const response = await apiClient.get<InvitedMembersResponse>(endpoint);
      return response.data;
    } catch (err) {
      // Only admins and owners may list pending invites; other roles see none.
      if ((err as { status?: number })?.status === 403) {
        return { message: 'ok', data: [] };
      }
      throw err;
    }
  };

  /**
   * Fetches pending invitations for the current workspace
   *
   * @returns Promise resolving to pending invitations response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const pendingInvites = await getPendingInvites();
   * ```
   */
  const getPendingInvites = async (): Promise<InvitedMembersResponse> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/invites`;
    try {
      const response = await apiClient.get<InvitedMembersResponse>(endpoint);
      return response.data;
    } catch (err) {
      // Only admins and owners may list pending invites; other roles see none.
      if ((err as { status?: number })?.status === 403) {
        return { message: 'ok', data: [] };
      }
      throw err;
    }
  };

  /**
   * Fetches all pending invitations for the current user
   *
   * @returns Promise resolving to pending invitations response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * const userInvites = await getUserPendingInvites();
   * ```
   */
  const getUserPendingInvites = async (): Promise<InvitedMembersResponse> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const endpoint = `/users/invites`;
    const response = await apiClient.get<InvitedMembersResponse>(endpoint);
    return response.data;
  };

  /**
   * Accepts a workspace invitation
   *
   * @param workspaceId - Unique workspace identifier
   * @param inviteId - Unique invitation identifier
   * @returns Promise resolving to acceptance result
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * const result = await acceptInvitation('workspace-123', 'invite-456');
   * if (result.success) {
   *   console.log('Invitation accepted successfully');
   * }
   * ```
   */
  const acceptInvitation = async (
    workspaceId: string,
    inviteId: string
  ): Promise<{ success: boolean; message: string }> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    return acceptInvite(apiClient, workspaceId, inviteId);
  };

  /**
   * Cancels a workspace invitation
   *
   * @param inviteId - Unique invitation identifier
   * @returns Promise resolving to cancellation result
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const result = await cancelInvitation('invite-456');
   * if (result.success) {
   *   console.log('Invitation cancelled successfully');
   * }
   * ```
   */
  const cancelInvitation = async (
    inviteId: string
  ): Promise<{ success: boolean; message: string }> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/invites/${inviteId}/cancel`;
    const response = await apiClient.post<{
      success: boolean;
      message: string;
    }>(endpoint);
    return response.data;
  };

  const declineInvitation = async (
    inviteId: string
  ): Promise<{ success: boolean; message: string }> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const endpoint = `/workspaces/${workspaceId}/invites/${inviteId}/decline`;
    const response = await apiClient.post<{
      success: boolean;
      message: string;
    }>(endpoint);
    return response.data;
  };

  /**
   * Issues a fresh link for a pending invite (POST
   * /workspaces/:id/invites/:inviteId/link). Earlier links for the invite stop
   * working. Rejects with status 404 (unknown invite) or 409 (no longer pending).
   */
  const getInviteLink = async (inviteId: string): Promise<{ inviteLink: string }> => {
    if (!isAuthReady) {
      throw new Error('Authentication is not ready');
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error('No workspace selected');
    }

    const response = await apiClient.post<{ inviteLink: string }>(
      `/workspaces/${workspaceId}/invites/${inviteId}/link`,
      undefined,
      { skipToast: true }
    );
    return response.data;
  };

  return {
    getMembers,
    inviteMember,
    getInviteLink,
    updateMemberRole,
    removeMember,
    getInvitedMembers,
    getPendingInvites,
    getUserPendingInvites,
    acceptInvitation,
    cancelInvitation,
    declineInvitation,
    isAuthReady,
  };
};

/**
 * Accepts an invite (POST /workspaces/:id/invites/:inviteId/accept). Takes the
 * client so screens without the Redux store (select-workspace, invite) and
 * useMembersApi share one call.
 */
export const acceptInvite = async (
  api: {
    post: <T>(endpoint: string) => Promise<{ data: T }>;
  },
  workspaceId: string,
  inviteId: string
): Promise<{ success: boolean; message: string }> =>
  (
    await api.post<{ success: boolean; message: string }>(
      `/workspaces/${workspaceId}/invites/${inviteId}/accept`
    )
  ).data;

/**
 * Looks up an invite by its link token (GET /invites/:token). Works signed out;
 * sends the session token when there is one. Returns null when the invite is
 * not found (404). Throws when the server fails or does not answer, so the
 * screen can offer Try again.
 */
export const getInviteByToken = async (
  token: string,
  sessionToken?: string | null
): Promise<InviteLookup | null> => {
  const response = await fetch(
    `${env.NEXT_PUBLIC_API_URL}/invites/${encodeURIComponent(token)}`,
    {
      headers: sessionToken
        ? { Authorization: `Bearer ${sessionToken}` }
        : undefined,
    }
  );
  if (response.status === 404) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`invite lookup failed: ${response.status}`);
  }
  const body = await response.json();
  return (body?.data ?? body) as InviteLookup;
};
