'use client';
import { useWorkspace } from '@/hooks/useWorkspace';
import { canResetPasswords } from '@/lib/canResetPasswords';
import { authProvider } from '@/lib/edition';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import {
  type InvitedMember,
  type Member,
  useMembersApi,
} from '@/services/membersApi';
import { useUser } from '@/store/hooks/useUser';
import { useWorkspaceReadOnly } from '@/store/hooks/useWorkspaceReadOnly';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@repo/design-system/components/ui/alert-dialog';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { toast } from '@repo/design-system/components/ui/sonner';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@repo/design-system/components/ui/table';
import { KeyRoundIcon, PencilIcon, SendIcon, Trash2, UserPlusIcon } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { FilterDropdown } from '../components/FilterDropdown';
import {
  SettingsTableContainer,
  SettingsTableEmptyState,
  SettingsTablePagination,
  SettingsTableRowNumberCell,
} from '../components/SettingsTable';
import { getTimeAgoWithPrefix } from '../utils';
import { ActionButton } from './components/ActionButton';
import { AddMemberModal } from './components/AddMemberModal';
import { ChangeRoleModal } from './components/ChangeRoleModal';
import { DeleteMembersDialog } from './components/DeleteMembersDialog';
import { EditMemberModal } from './components/EditMemberModal';
import { GetInviteLinkAction } from './components/GetInviteLinkAction';
import { InviteLinkPanel } from './components/InviteLinkPanel';
import { ResetPasswordDialog } from './components/ResetPasswordDialog';

// Pagination constants
const DEFAULT_PAGE_SIZE = 20;

// Pagination state interface
interface PaginationState {
  page: number;
  limit: number;
}

/**
 * Unified display interface for both active and invited members
 * - Active members have: name, no invitedAt
 * - Invited members have: no name, has invitedAt
 */
interface UnifiedMemberDisplay {
  id: string;
  name?: string; // Only for active members
  email: string;
  role: string;
  status: 'Active' | 'Invited';
  avatar: string;
  invitedAt?: string; // Only for invited members
  memberType: 'active' | 'invited';
}

/** Members grid context for action cell renderers */
export type MembersGridContext = {
  onEdit: (member: UnifiedMemberDisplay) => void;
  onDelete: (memberId: string) => void;
  onCancelInvite: (invitationId: string) => void;
  onReinvite: (email: string, role: string) => void;
  onInviteLink: (link: string) => void;
  onInviteLinkUnavailable: () => void;
  onChangeRole: (invite: InvitedMember) => void;
  onResetPassword: (memberId: string) => void;
  canManageMembers: boolean;
  canResetPassword: boolean;
  isDeleteDisabled: (memberId: string, memberRole: string) => boolean;
  currentPage: number;
  pageSize: number;
};

/** Name/Email cell renderer */
function NameOrEmailCell({ member }: { member: UnifiedMemberDisplay }) {
  return (
    <span className="font-semibold text-muted-foreground">
      {member.memberType === 'invited'
        ? member.email
        : member.name || member.email}
    </span>
  );
}

/** Email cell renderer */
function EmailCell({ member }: { member: UnifiedMemberDisplay }) {
  return <span className="text-foreground">{member.email}</span>;
}

/** Role cell renderer — plain text, no color; role isn't a status, so it doesn't need one (reserve color for meaning, matching Integrations' Category style) */
function RoleCell({ member }: { member: UnifiedMemberDisplay }) {
  const roleLabel: Record<string, string> = {
    OWNER: 'Owner',
    ADMIN: 'Admin',
    EDITOR: 'Editor',
    VIEWER: 'Viewer',
  };

  return (
    <span className="font-medium text-foreground">
      {roleLabel[member.role] ?? member.role}
    </span>
  );
}

/** Status cell renderer — color-coded pill, matching Webhooks/Integrations' Status style */
function StatusCell({ member }: { member: UnifiedMemberDisplay }) {
  const isActive = member.status === 'Active';
  return (
    <Badge variant={isActive ? 'success-subtle' : 'primary-subtle'}>
      {member.status}
    </Badge>
  );
}

/** Actions cell renderer — flat inline icon buttons directly in the row (no menu) */
function ActionsCell({
  member,
  context,
}: { member: UnifiedMemberDisplay; context: MembersGridContext }) {
  if (member.memberType === 'active') {
    // Active member actions - Only show if current user is OWNER or ADMIN, and target member is not OWNER
    if (!context.canManageMembers || member.role === 'OWNER') return null;
    const deleteDisabled = context.isDeleteDisabled(member.id, member.role);
    return (
      <div className="flex flex-wrap items-center justify-end gap-1 lg:flex-nowrap">
        <ActionButton label="Edit member" onClick={() => context.onEdit(member)}>
          <PencilIcon className="h-4 w-4 text-muted-foreground" />
        </ActionButton>
        {context.canResetPassword && (
          <ActionButton
            label="Reset password"
            onClick={() => context.onResetPassword(member.id)}
          >
            <KeyRoundIcon className="h-4 w-4 text-muted-foreground" />
          </ActionButton>
        )}
        <ActionButton
          label={
            deleteDisabled
              ? 'Cannot delete the only owner of the workspace'
              : 'Remove member'
          }
          onClick={() => context.onDelete(member.id)}
          disabled={deleteDisabled}
        >
          <Trash2 className="h-4 w-4 text-destructive" />
        </ActionButton>
      </div>
    );
  } else {
    // Invited member actions - Only show if current user can manage members (Owner or Admin)
    if (!context.canManageMembers) return null;
    return (
      <div className="flex flex-wrap items-center justify-end gap-1 lg:flex-nowrap">
        <ActionButton
          label="Change role"
          onClick={() => context.onChangeRole(member as any)}
        >
          <PencilIcon className="h-4 w-4 text-muted-foreground" />
        </ActionButton>
        <GetInviteLinkAction
          inviteId={member.id}
          onLink={context.onInviteLink}
          onUnavailable={context.onInviteLinkUnavailable}
        />
        <ActionButton
          label="Reinvite"
          onClick={() => context.onReinvite(member.email, member.role)}
        >
          <SendIcon className="h-4 w-4 text-muted-foreground" />
        </ActionButton>
        <ActionButton
          label="Cancel invitation"
          onClick={() => context.onCancelInvite(member.id)}
        >
          <Trash2 className="h-4 w-4 text-destructive" />
        </ActionButton>
      </div>
    );
  }
}

const ROLE_FILTER_OPTIONS: {
  value: 'OWNER' | 'ADMIN' | 'EDITOR' | 'VIEWER';
  label: string;
}[] = [
  { value: 'OWNER', label: 'Owner' },
  { value: 'ADMIN', label: 'Admin' },
  { value: 'EDITOR', label: 'Editor' },
  { value: 'VIEWER', label: 'Viewer' },
];

const STATUS_FILTER_OPTIONS: { value: 'active' | 'invited'; label: string }[] =
  [
    { value: 'active', label: 'Active' },
    { value: 'invited', label: 'Invited' },
  ];

/**
 * MembersPage Component
 *
 * A comprehensive page for managing team members within the .
 * This component provides functionality to:
 * - View active team members and their roles
 * - View pending invitations
 * - Invite new team members with role assignments
 * - Edit existing member roles and permissions
 * - Bulk select and manage multiple members
 * - Cancel pending invitations
 * - Delete members with proper confirmation
 *
 * The page uses a tabbed interface to separate active members from pending
 * invitations, and includes modal dialogs for member management operations.
 *
 * @returns JSX element representing the team members management page
 */
function MembersPage() {
  // Selection and modal state
  /** Array of selected member IDs for bulk operations */
  const [selectedMembers, setSelectedMembers] = useState<string[]>([]);
  /** Whether the add member modal is open */
  const [isModalOpen, setIsModalOpen] = useState(false);
  /** Whether the edit member modal is open */
  const [isEditModalOpen, setIsEditModalOpen] = useState(false);
  /** Currently selected member for editing */
  const [selectedMember, setSelectedMember] = useState<Member | null>(null);
  /** Whether the delete confirmation dialog is open */
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  /** Invitation id pending cancellation confirmation, if any */
  const [invitationToCancel, setInvitationToCancel] = useState<string | null>(
    null
  );
  /** Whether the cancel-invitation confirmation is being processed */
  const [isCancellingInvite, setIsCancellingInvite] = useState(false);
  /** Whether the change role modal is open */
  const [isChangeRoleOpen, setIsChangeRoleOpen] = useState(false);
  /** Currently selected invite for role changing */
  const [selectedInvite, setSelectedInvite] = useState<InvitedMember | null>(
    null
  );

  // Data state
  /** List of active members from API */
  const [apiMembers, setApiMembers] = useState<Member[]>([]);
  /** List of invited members from API */
  const [apiInvitedMembers, setApiInvitedMembers] = useState<InvitedMember[]>(
    []
  );
  /** Loading state for data operations */
  const [isLoading, setIsLoading] = useState(true);
  /** Error message for display */
  const [error, setError] = useState<string | null>(null);
  /** Pagination state */
  const [pagination, setPagination] = useState<PaginationState>({
    page: 1,
    limit: DEFAULT_PAGE_SIZE,
  });
  /** Status filter state - selected member statuses; empty means "all statuses" */
  const [statusFilter, setStatusFilter] = useState<Array<'active' | 'invited'>>(
    []
  );
  /** Role filter state - selected roles; empty means "all roles" */
  const [roleFilter, setRoleFilter] = useState<
    Array<'OWNER' | 'ADMIN' | 'EDITOR' | 'VIEWER'>
  >([]);
  /** Search query for filtering members by name/email */
  const [searchQuery, setSearchQuery] = useState('');

  // Get user data and API hooks
  /** User workspace data */
  const { workspaces, user } = useUser();
  /** Current workspace for role check */
  const { currentWorkspace } = useWorkspace();
  const { emailEnabled } = useCapabilities();
  /** Member whose password is being reset */
  const [memberToReset, setMemberToReset] = useState<Member | null>(null);
  /** Invite link to hand over when the server cannot send email */
  const [inviteLink, setInviteLink] = useState<string | null>(null);
  /** True when the link was issued from a pending invite, which retires earlier links */
  const [inviteLinkReissued, setInviteLinkReissued] = useState(false);
  const closeInviteLink = () => {
    setInviteLink(null);
    setInviteLinkReissued(false);
  };
  /** Members API methods and state */
  const {
    getMembers,
    getInvitedMembers,
    inviteMember,
    cancelInvitation,
    isAuthReady,
  } = useMembersApi();
  // Reinvite handler
  const handleReinvite = async (email: string, role: string) => {
    try {
      const result = await inviteMember({ email, role });
      const responseInvitedMembers = await getInvitedMembers();
      setApiInvitedMembers(responseInvitedMembers.data);
      if (!emailEnabled && result.inviteLink) {
        setInviteLink(result.inviteLink);
        return;
      }
      toast.success('Invitation resent');
    } catch (err) {
      toast.error('Failed to resend invitation');
    }
  };

  /** Check if current user can manage members (Owner only) */
  const canManageMembers = currentWorkspace?.role === 'OWNER';

  /** Check if current user can invite members (Owner, Admin, or Editor; Viewer cannot invite) */
  const canInviteMembers =
    currentWorkspace?.role === 'OWNER' ||
    currentWorkspace?.role === 'ADMIN' ||
    currentWorkspace?.role === 'EDITOR';
  const { isReadOnly: isWorkspaceReadOnly, message: readOnlyMessage } =
    useWorkspaceReadOnly();

  /** Count of owners in the workspace */
  const ownerCount = useMemo(() => {
    return apiMembers.filter((member) => member.role === 'OWNER').length;
  }, [apiMembers]);

  /** Check if a member is the current user (for preventing self-deletion when sole owner) */
  const isSelfMember = useCallback(
    (memberId: string) => {
      return currentWorkspace?.memberId === memberId;
    },
    [currentWorkspace?.memberId]
  );

  /** Check if delete should be disabled for a member (sole owner trying to delete themselves) */
  const isDeleteDisabled = useCallback(
    (memberId: string, memberRole: string) => {
      return (
        memberRole === 'OWNER' && ownerCount === 1 && isSelfMember(memberId)
      );
    },
    [ownerCount, isSelfMember]
  );

  // Refs to prevent infinite API calls
  const isLoadingRef = useRef(false);
  const hasLoadedRef = useRef(false);

  /**
   * Load members and invitations from API when component mounts or dependencies change
   */
  useEffect(() => {
    const loadMembers = async () => {
      // Wait for auth to be ready
      if (!isAuthReady) {
        return;
      }

      // If no workspaces, stop loading but don't fetch
      if (workspaces.length === 0) {
        setIsLoading(false);
        return;
      }

      // Prevent duplicate calls
      if (isLoadingRef.current || hasLoadedRef.current) {
        return;
      }

      try {
        isLoadingRef.current = true;
        setIsLoading(true);
        setError(null);

        // Fetch the full member and invite lists in one shot (the API's
        // page/limit params are opt-in; omitting them returns everything,
        // same as the refresh handlers below). Pagination for display is
        // handled entirely client-side so search/filters can operate over
        // the whole list rather than just one server page.
        const [responseMembers, responseInvitedMembers] = await Promise.all([
          getMembers(),
          getInvitedMembers(),
        ]);

        setApiMembers(responseMembers.data);
        setApiInvitedMembers(responseInvitedMembers.data);

        hasLoadedRef.current = true;
      } catch (err: unknown) {
        // TODO: Add Sentry.captureException for member loading failures
        const apiError = err as {
          code?: string;
          status?: number;
          message?: string;
        };
        const errorMessage =
          apiError?.message ||
          (err instanceof Error ? err.message : 'Failed to load members');
        setError(errorMessage);
        setApiMembers([]);
        setApiInvitedMembers([]);
      } finally {
        setIsLoading(false);
        isLoadingRef.current = false;
      }
    };

    loadMembers();
  }, [isAuthReady, workspaces, getMembers, getInvitedMembers]);

  // Handle page change (client-side — the full, filtered list is already in memory)
  const handlePageChange = useCallback((newPage: number) => {
    if (newPage < 1) return;
    setPagination((prev) => ({ ...prev, page: newPage }));
  }, []);

  // Handle page size change
  const handlePageSizeChange = useCallback((newSize: string) => {
    const size = Number.parseInt(newSize, 10);
    setPagination((prev) => ({ ...prev, page: 1, limit: size }));
  }, []);

  /**
   * Refresh members list after successful invite
   */
  const handleInviteSuccess = useCallback(async () => {
    if (!isAuthReady || workspaces.length === 0) {
      return;
    }

    try {
      const [responseMembers, responseInvitedMembers] = await Promise.all([
        getMembers(),
        getInvitedMembers(),
      ]);
      setApiMembers(responseMembers.data);
      setApiInvitedMembers(responseInvitedMembers.data);
      // TODO: Add PostHog event tracking: 'member_invited'
    } catch (err: unknown) {
      // TODO: Add Sentry.captureException for member refresh failures
      console.error('Failed to refresh members:', err);
    }
  }, [isAuthReady, workspaces, getMembers, getInvitedMembers]);

  // Transform API data to match UI format
  const membersData = useMemo(() => {
    return apiMembers.map((member) => ({
      id: member.id,
      name: `${member.user.firstName} ${member.user.lastName}`,
      email: member.user.email,
      role: member.role,
      status: 'Active' as const,
      avatar: `${member.user.firstName.charAt(0)}${member.user.lastName.charAt(0)}`,
      memberType: 'active' as const,
    }));
  }, [apiMembers]);

  // Filter members by role
  const filteredMembers = useMemo(() => {
    if (roleFilter.length === 0) {
      return membersData;
    }
    return membersData.filter((member) =>
      (roleFilter as string[]).includes(member.role)
    );
  }, [membersData, roleFilter]);

  // Transform invited members API data to match UI format
  const invitedMembersData = useMemo(() => {
    return apiInvitedMembers.map((invitedMember) => ({
      id: invitedMember.id,
      email: invitedMember.email,
      role: invitedMember.role,
      status: 'Invited' as const,
      avatar: invitedMember.email.charAt(0).toUpperCase(),
      invitedAt: getTimeAgoWithPrefix(invitedMember.createdAt, 'Invited'),
      memberType: 'invited' as const,
    }));
  }, [apiInvitedMembers]);

  // Filter invited members by role
  const filteredInvitedMembers = useMemo(() => {
    if (roleFilter.length === 0) {
      return invitedMembersData;
    }
    return invitedMembersData.filter((invitedMember) =>
      (roleFilter as string[]).includes(invitedMember.role)
    );
  }, [invitedMembersData, roleFilter]);

  // Combine both active and invited members for "All Members" view
  const allMembersData = useMemo(() => {
    // Combine active members and invited members, with invited members after active
    return [...filteredMembers, ...filteredInvitedMembers];
  }, [filteredMembers, filteredInvitedMembers]);

  /**
   * Handle successful member deletion
   */
  const handleDeleteSuccess = useCallback(async () => {
    if (!isAuthReady || workspaces.length === 0) {
      return;
    }

    try {
      const [responseMembers, responseInvitedMembers] = await Promise.all([
        getMembers(),
        getInvitedMembers(),
      ]);
      setApiMembers(responseMembers.data);
      setApiInvitedMembers(responseInvitedMembers.data);

      // Clear selection
      setSelectedMembers([]);
      // TODO: Add PostHog event tracking: 'member_deleted'
    } catch (err: unknown) {
      // TODO: Add Sentry.captureException for member deletion failures
      if (err instanceof Error) {
        setError(err.message || 'Failed to delete members');
      } else {
        setError('Failed to delete members');
      }
    }
  }, [isAuthReady, workspaces, getMembers, getInvitedMembers]);

  /**
   * Close the delete confirmation dialog
   */
  const handleCloseDeleteConfirm = useCallback(() => {
    setShowDeleteConfirm(false);
  }, []);

  const handleOpenModal = useCallback(() => {
    setIsModalOpen(true);
  }, []);

  const handleCloseModal = useCallback(() => {
    setIsModalOpen(false);
  }, []);

  const handleCloseEditModal = useCallback(() => {
    setIsEditModalOpen(false);
    setSelectedMember(null);
  }, []);

  const handleEditSuccess = useCallback(async () => {
    if (!isAuthReady || workspaces.length === 0) {
      return;
    }

    try {
      const [responseMembers, responseInvitedMembers] = await Promise.all([
        getMembers(),
        getInvitedMembers(),
      ]);
      setApiMembers(responseMembers.data);
      setApiInvitedMembers(responseInvitedMembers.data);
      // TODO: Add PostHog event tracking: 'member_role_updated'
    } catch (err: unknown) {
      // TODO: Add Sentry.captureException for member edit failures
    }
  }, [isAuthReady, workspaces, getMembers, getInvitedMembers]);

  const handleCancelInvitation = useCallback(
    async (invitationId: string) => {
      if (!isAuthReady || workspaces.length === 0) {
        toast.error('Authentication not ready or no workspace available');
        return;
      }

      try {
        setIsCancellingInvite(true);
        const result = await cancelInvitation(invitationId);

        // Remove the invitation from the list immediately after API call succeeds
        setApiInvitedMembers((prev) =>
          prev.filter((invite) => invite.id !== invitationId)
        );
        // Show success toast notification
        toast.success('Invitation canceled successfully');
        // TODO: Add PostHog event tracking: 'invitation_canceled'
      } catch (err: unknown) {
        // TODO: Add Sentry.captureException for invitation cancellation errors
        if (err instanceof Error) {
          toast.error(err.message || 'Failed to cancel invitation');
        } else {
          toast.error('Failed to cancel invitation');
        }
      } finally {
        setIsCancellingInvite(false);
      }
    },
    [isAuthReady, workspaces.length, cancelInvitation]
  );

  /** Open the cancel-invitation confirmation dialog */
  const handleRequestCancelInvite = useCallback((invitationId: string) => {
    setInvitationToCancel(invitationId);
  }, []);

  /** Confirm and perform the pending invitation cancellation */
  const handleConfirmCancelInvite = useCallback(async () => {
    if (!invitationToCancel) return;
    await handleCancelInvitation(invitationToCancel);
    setInvitationToCancel(null);
  }, [invitationToCancel, handleCancelInvitation]);

  // Handler to open ChangeRoleModal
  const handleOpenChangeRole = (invite: InvitedMember) => {
    setSelectedInvite(invite);
    setIsChangeRoleOpen(true);
  };

  // Handler to update role
  const handleChangeRole = async (role: string) => {
    if (!selectedInvite) return;
    try {
      const result = await inviteMember({ email: selectedInvite.email, role });
      const responseInvitedMembers = await getInvitedMembers();
      setApiInvitedMembers(responseInvitedMembers.data);
      if (!emailEnabled && result.inviteLink) {
        setInviteLink(result.inviteLink);
        return;
      }
      toast.success('Role updated and invitation resent');
    } catch (err) {
      toast.error('Failed to update role');
    }
  };

  // Create grid context with callbacks
  const gridContext = useMemo<MembersGridContext>(
    () => ({
      onEdit: (member) => {
        const memberData = apiMembers.find((m) => m.id === member.id);
        if (memberData) {
          setSelectedMember(memberData);
          setIsEditModalOpen(true);
        }
      },
      onDelete: (memberId) => {
        setSelectedMembers([memberId]);
        setShowDeleteConfirm(true);
      },
      onCancelInvite: handleRequestCancelInvite,
      onReinvite: handleReinvite,
      onInviteLink: (link: string) => {
        setInviteLinkReissued(true);
        setInviteLink(link);
      },
      onInviteLinkUnavailable: handleInviteSuccess,
      onChangeRole: handleOpenChangeRole,
      onResetPassword: (memberId) => {
        setMemberToReset(apiMembers.find((m) => m.id === memberId) ?? null);
      },
      canManageMembers,
      canResetPassword: canResetPasswords({
        canManageMembers,
        isPlatformAdmin: user?.isPlatformAdmin,
        localAuth: authProvider() === 'local',
      }),
      isDeleteDisabled,
      currentPage: pagination.page,
      pageSize: pagination.limit,
    }),
    [
      apiMembers,
      canManageMembers,
      user?.isPlatformAdmin,
      isDeleteDisabled,
      handleRequestCancelInvite,
      handleReinvite,
      handleOpenChangeRole,
      pagination.page,
      pagination.limit,
    ]
  );

  // Whether the status filter narrows the view to exactly one of active/invited
  const isActiveOnly =
    statusFilter.length === 1 && statusFilter[0] === 'active';
  const isInvitedOnly =
    statusFilter.length === 1 && statusFilter[0] === 'invited';

  // Rows currently visible given the active status filter (both/neither selected shows everyone)
  const statusFilteredMembers = isActiveOnly
    ? filteredMembers
    : isInvitedOnly
      ? filteredInvitedMembers
      : allMembersData;

  // Further narrow by the search query, matching against name/email. The full
  // member/invite lists are loaded up front (see loadMembers above), so this
  // searches across the whole workspace, not just whichever page is displayed.
  const visibleMembers = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    if (!query) return statusFilteredMembers;
    return statusFilteredMembers.filter(
      (member) =>
        member.email.toLowerCase().includes(query) ||
        (member.memberType === 'active' &&
          (member.name ?? '').toLowerCase().includes(query))
    );
  }, [statusFilteredMembers, searchQuery]);

  // Reset to page 1 whenever the underlying result set changes shape, so an
  // active page number from a previous filter/search doesn't run off the end.
  useEffect(() => {
    setPagination((prev) => ({ ...prev, page: 1 }));
  }, [searchQuery, roleFilter, statusFilter]);

  // Client-side pagination over whichever view is active — applied uniformly
  // to active/invited/all so none of them render an unbounded row count.
  const totalPages = Math.max(
    1,
    Math.ceil(visibleMembers.length / pagination.limit)
  );
  const currentPage = Math.min(pagination.page, totalPages);
  const paginatedMembers = useMemo(
    () =>
      visibleMembers.slice(
        (currentPage - 1) * pagination.limit,
        currentPage * pagination.limit
      ),
    [visibleMembers, currentPage, pagination.limit]
  );

  // Whether any visible row actually has an actions menu (owner rows and read-only viewers don't)
  const hasAnyRowActions =
    canManageMembers &&
    paginatedMembers.some(
      (member) => !(member.memberType === 'active' && member.role === 'OWNER')
    );

  // Loading state
  if (isLoading) {
    return (
      <div className="flex h-64 items-center justify-center">
        <div className="font-light text-muted-foreground text-sm">
          Loading members...
        </div>
      </div>
    );
  }

  // Error state
  if (error && !apiMembers.length) {
    return (
      <div className="flex h-64 flex-col items-center justify-center gap-2">
        <div className="font-light text-destructive text-sm">Error: {error}</div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => {
            hasLoadedRef.current = false;
            setError(null);
            setIsLoading(true);
          }}
        >
          Retry
        </Button>
      </div>
    );
  }

  return (
    <>
      <div className="@container space-y-4">
        {/* Members Section - Check if there are any members or invites */}
        {apiMembers.length === 0 && apiInvitedMembers.length === 0 ? (
          <SettingsTableEmptyState
            icon={UserPlusIcon}
            title="No members found"
            description="Get started by inviting your first team member."
          />
        ) : (
          <>
            {/* Filter Row */}
            <div className="flex flex-col items-start gap-3 @2xl:flex-row @2xl:items-center @2xl:justify-between">
              <div className="flex w-full min-w-0 flex-wrap items-center gap-3">
                <Input
                  icon="Search"
                  placeholder="Search members…"
                  aria-label="Search members"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  className="min-w-0 basis-full @2xl:w-[260px] @2xl:basis-auto"
                  inputClassName="h-9"
                />
                <FilterDropdown
                  label="Role"
                  className="w-full max-w-full @sm:w-fit @sm:max-w-[220px]"
                  options={ROLE_FILTER_OPTIONS}
                  selected={roleFilter}
                  onChange={setRoleFilter}
                />
                <FilterDropdown
                  label="Status"
                  className="w-full max-w-full @sm:w-fit @sm:max-w-[220px]"
                  options={STATUS_FILTER_OPTIONS}
                  selected={statusFilter}
                  onChange={setStatusFilter}
                />
              </div>

              {/* Invite Button - Only show for users with invite permissions (Owner, Admin, Editor) */}
              {canInviteMembers && (
                <Button
                  onClick={handleOpenModal}
                  disabled={isWorkspaceReadOnly}
                  title={isWorkspaceReadOnly ? readOnlyMessage : undefined}
                  className="h-auto min-h-9 max-w-full shrink-0 whitespace-normal"
                >
                  <UserPlusIcon className="size-4" aria-hidden="true" />
                  Invite member
                </Button>
              )}
            </div>

            {/* Check if filtered data is empty */}
            {visibleMembers.length === 0 ? (
              <SettingsTableEmptyState
                icon={UserPlusIcon}
                title="No members found"
                description={
                  searchQuery.trim()
                    ? `No members match "${searchQuery.trim()}".`
                    : isInvitedOnly
                      ? 'No pending invitations.'
                      : isActiveOnly
                        ? 'No active members found.'
                        : 'Try adjusting your filter criteria.'
                }
              />
            ) : (
              <>
                <SettingsTableContainer className="mt-4">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead className="hidden w-[50px] pl-6 lg:table-cell">#</TableHead>
                        <TableHead className="px-4">
                          {isInvitedOnly ? 'Email' : 'Name'}
                        </TableHead>
                        <TableHead className="hidden px-4 lg:table-cell">Email</TableHead>
                        <TableHead className="hidden px-4 lg:table-cell">Role</TableHead>
                        <TableHead className="hidden px-4 lg:table-cell">Status</TableHead>
                        {hasAnyRowActions && (
                          <TableHead className="w-[60px] px-4" />
                        )}
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {paginatedMembers.map((member, rowIndex) => (
                        <TableRow key={member.id} className="h-14">
                          <TableCell className="hidden pl-6 lg:table-cell">
                            <SettingsTableRowNumberCell
                              value={
                                (gridContext.currentPage - 1) *
                                  gridContext.pageSize +
                                rowIndex +
                                1
                              }
                            />
                          </TableCell>
                          <TableCell className="whitespace-normal wrap-anywhere lg:px-4">
                            <NameOrEmailCell member={member} />
                            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-xs lg:hidden">
                              <StatusCell member={member} />
                              <RoleCell member={member} />
                            </div>
                            {member.memberType === 'active' && member.name && member.name !== member.email ? (
                              <details className="mt-1 text-xs text-muted-foreground lg:hidden">
                                <summary className="cursor-pointer">Email address</summary>
                                <EmailCell member={member} />
                              </details>
                            ) : null}
                          </TableCell>
                          <TableCell className="hidden whitespace-normal px-4 wrap-anywhere lg:table-cell">
                            <EmailCell member={member} />
                          </TableCell>
                          <TableCell className="hidden px-4 lg:table-cell">
                            <RoleCell member={member} />
                          </TableCell>
                          <TableCell className="hidden px-4 lg:table-cell">
                            <StatusCell member={member} />
                          </TableCell>
                          {hasAnyRowActions && (
                            <TableCell className="w-24 text-right align-top lg:w-auto lg:px-4 lg:align-middle">
                              <ActionsCell
                                member={member}
                                context={gridContext}
                              />
                            </TableCell>
                          )}
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </SettingsTableContainer>

                <SettingsTablePagination
                  page={currentPage}
                  limit={pagination.limit}
                  totalPages={totalPages}
                  onPageChange={handlePageChange}
                  onPageSizeChange={handlePageSizeChange}
                  totalItems={visibleMembers.length}
                  displayedItems={paginatedMembers.length}
                  itemLabel="member"
                />
              </>
            )}
          </>
        )}
      </div>

      {/* Add New Member Modal */}
      <AddMemberModal
        isOpen={isModalOpen}
        onClose={handleCloseModal}
        onSuccess={handleInviteSuccess}
      />

      {/* Invite link for servers without email */}
      <Dialog
        open={inviteLink !== null}
        onOpenChange={(open) => !open && closeInviteLink()}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="font-semibold text-lg">
              Invite link
            </DialogTitle>
          </DialogHeader>
          {inviteLink && (
            <InviteLinkPanel
              link={inviteLink}
              onDone={closeInviteLink}
              {...(inviteLinkReissued
                ? {
                    intro: 'Copy this link and send it to the person you invited.',
                    note: 'Earlier links for this invite no longer work.',
                  }
                : {})}
            />
          )}
        </DialogContent>
      </Dialog>

      <ResetPasswordDialog
        member={memberToReset}
        onClose={() => setMemberToReset(null)}
      />

      {/* Edit Member Modal */}
      <EditMemberModal
        isOpen={isEditModalOpen}
        onClose={handleCloseEditModal}
        member={selectedMember}
        onSuccess={handleEditSuccess}
      />

      {/* Delete Confirmation Dialog */}
      <DeleteMembersDialog
        isOpen={showDeleteConfirm}
        onClose={handleCloseDeleteConfirm}
        selectedMemberIds={selectedMembers}
        onSuccess={handleDeleteSuccess}
      />

      {/* Cancel Invitation Confirmation Dialog */}
      <AlertDialog
        open={invitationToCancel !== null}
        onOpenChange={(open) => !open && setInvitationToCancel(null)}
      >
        <AlertDialogContent className="gap-5">
          <AlertDialogHeader className="gap-3">
            <AlertDialogTitle className="font-semibold text-base text-foreground">
              Cancel Invitation
            </AlertDialogTitle>
            <AlertDialogDescription className="text-muted-foreground text-sm">
              This will cancel the pending invitation. The invitee will need
              to be invited again to join the workspace. This action cannot
              be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter className="mt-1">
            <AlertDialogCancel disabled={isCancellingInvite}>
              Keep invitation
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault();
                handleConfirmCancelInvite();
              }}
              disabled={isCancellingInvite}
              className="bg-destructive text-white hover:bg-destructive/90"
            >
              {isCancellingInvite ? 'Cancelling...' : 'Cancel Invitation'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Change Role Modal */}
      <ChangeRoleModal
        isOpen={isChangeRoleOpen}
        onClose={() => setIsChangeRoleOpen(false)}
        onSubmit={handleChangeRole}
        workspaceName={currentWorkspace?.name || ''}
        email={selectedInvite?.email || ''}
        currentRole={selectedInvite?.role || 'VIEWER'}
        roleOptions={[
          { value: 'OWNER', label: 'Owner' },
          { value: 'ADMIN', label: 'Admin' },
          { value: 'EDITOR', label: 'Editor' },
          { value: 'VIEWER', label: 'Viewer' },
        ]}
      />
    </>
  );
}

export default function MembersSettingsPage() {
  return <MembersPage />;
}
