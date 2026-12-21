'use client';

import { useMembersApi } from '@/services/membersApi';
import { useUser } from '@/store/hooks/useUser';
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
import type React from 'react';
import { useCallback, useState } from 'react';

/**
 * Props for the DeleteMembersDialog component
 */
interface DeleteMembersDialogProps {
    /** Whether the dialog is open */
    isOpen: boolean;
    /** Function to call when the dialog should be closed */
    onClose: () => void;
    /** Array of member IDs to be deleted */
    selectedMemberIds: string[];
    /** Function to call when members are successfully deleted */
    onSuccess?: () => void;
}

/**
 * Confirmation dialog component for bulk deleting members
 *
 * This component provides a confirmation dialog for bulk deletion of team members.
 * It displays the number of members to be deleted and includes proper warnings
 * about the consequences of this action. It handles the actual deletion process
 * and provides loading states during the operation.
 *
 * @param props - The component props
 * @returns JSX element representing the member deletion confirmation dialog
 */
export const DeleteMembersDialog: React.FC<DeleteMembersDialogProps> = ({
    isOpen,
    onClose,
    selectedMemberIds,
    onSuccess
}) => {
    const [isDeleting, setIsDeleting] = useState(false);
    const [error, setError] = useState<string | null>(null);

    // Get user data and API hooks
    const { workspaces } = useUser();
    const { removeMember, getMembers, getInvitedMembers, isAuthReady } = useMembersApi();

    /**
     * Reset state when dialog is closed
     */
    const handleClose = useCallback(() => {
        setIsDeleting(false);
        setError(null);
        onClose();
    }, [onClose]);

    /**
     * Handle the bulk deletion of selected members
     */
    const confirmBulkDelete = useCallback(async () => {
        if (!isAuthReady || workspaces.length === 0 || selectedMemberIds.length === 0) {
            handleClose();
            return;
        }

        try {
            setIsDeleting(true);
            setError(null);

            // Delete each selected member individually
            const deletePromises = selectedMemberIds.map(memberId =>
                removeMember(memberId)
            );

            // Wait for all deletions to complete
            await Promise.all(deletePromises);

            // Refresh the members list after successful deletion
            await Promise.all([
                getMembers(),
                getInvitedMembers()
            ]);

            // Success - close dialog and trigger callback
            handleClose();
            onSuccess?.();

        } catch (err: unknown) {
            const errorMessage = err instanceof Error ? err.message : 'Failed to delete selected members';
            setError(errorMessage);
        } finally {
            setIsDeleting(false);
        }
    }, [selectedMemberIds, isAuthReady, workspaces, removeMember, getMembers, getInvitedMembers, handleClose, onSuccess]);

    const memberCount = selectedMemberIds.length;
    const isMultiple = memberCount > 1;

    return (
        <AlertDialog open={isOpen} onOpenChange={(open) => !open && handleClose()}>
            <AlertDialogContent className="gap-5">
                <AlertDialogHeader className="gap-3">
                    <AlertDialogTitle className="font-semibold text-base text-foreground">
                        Confirm Delete
                    </AlertDialogTitle>
                    <AlertDialogDescription className="text-muted-foreground text-sm">
                        This will permanently remove the selected member{isMultiple ? 's' : ''} - including workspace access, project assignments, and activity history. This action cannot be undone.
                    </AlertDialogDescription>
                </AlertDialogHeader>

                {error && (
                    <p className="text-destructive text-sm">{error}</p>
                )}

                <AlertDialogFooter className="mt-1">
                    <AlertDialogCancel disabled={isDeleting}>
                        Cancel
                    </AlertDialogCancel>
                    <AlertDialogAction
                        onClick={(e) => {
                            e.preventDefault();
                            confirmBulkDelete();
                        }}
                        disabled={isDeleting}
                        className="bg-destructive text-white hover:bg-destructive/90"
                    >
                        {isDeleting ? 'Deleting...' : 'Delete Member'}
                    </AlertDialogAction>
                </AlertDialogFooter>
            </AlertDialogContent>
        </AlertDialog>
    );
};
