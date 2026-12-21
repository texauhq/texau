'use client';

import React, { useState, useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Label } from '@repo/design-system/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { useMembersApi, type Member } from '@/services/membersApi';

interface EditMemberModalProps {
    isOpen: boolean;
    onClose: () => void;
    member: Member | null;
    onSuccess: () => void;
}

export const EditMemberModal = ({ isOpen, onClose, member, onSuccess }: EditMemberModalProps) => {
    const [selectedRole, setSelectedRole] = useState('');
    const [isLoading, setIsLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);

    // Get API hooks
    const { updateMemberRole, isAuthReady } = useMembersApi();

    // Initialize form data when member changes
    React.useEffect(() => {
        if (member) {
            setSelectedRole(member.role);
        }
    }, [member]);

    const handleClose = useCallback(() => {
        setSelectedRole('');
        setError(null);
        onClose();
    }, [onClose]);

    const handleUpdateMember = useCallback(async () => {
        if (!member || !isAuthReady) {
            setError('Missing required data');
            return;
        }

        try {
            setIsLoading(true);
            setError(null);

            // Update member role if it has changed
            if (selectedRole !== member.role) {
                await updateMemberRole(member.id, selectedRole);
            }

            // Refresh the members list
            onSuccess();
            handleClose();

        } catch (err: any) {
            console.error('Failed to update member:', err);
            setError(err.message || 'Failed to update member');
        } finally {
            setIsLoading(false);
        }
    }, [member, selectedRole, isAuthReady, updateMemberRole, onSuccess, handleClose]);

    const roleOptions = [
        { value: 'ADMIN', label: 'Admin' },
        { value: 'EDITOR', label: 'Editor' },
        { value: 'VIEWER', label: 'Viewer' },
    ];

    if (!member) return null;

    return (
        <Dialog open={isOpen} onOpenChange={handleClose}>
            <DialogContent
                className="sm:max-w-md"
                onInteractOutside={(event) => event.preventDefault()}
            >
                <DialogHeader className="flex flex-row items-center justify-between">
                    <DialogTitle className="text-lg font-semibold">Edit Member</DialogTitle>
                </DialogHeader>

                {/* Error Message */}
                {error && (
                    <p className="text-destructive text-sm">{error}</p>
                )}

                <div className="space-y-4">
                    {/* Role Selection */}
                    <div className="space-y-2">
                        <Label htmlFor="role">Role</Label>
                        <Select
                            value={selectedRole}
                            onValueChange={setSelectedRole}
                        >
                            <SelectTrigger className="w-full">
                                <SelectValue placeholder="Select role" />
                            </SelectTrigger>
                            <SelectContent>
                                {roleOptions.map((role) => (
                                    <SelectItem key={role.value} value={role.value}>
                                        {role.label}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </div>

                    {/* Action Buttons */}
                    <div className="flex justify-end pt-4">
                        <Button
                            onClick={handleUpdateMember}
                            disabled={isLoading}
                        >
                            {isLoading ? 'Saving…' : 'Save changes'}
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};
