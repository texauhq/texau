'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { useMembersApi } from '@/services/membersApi';
import { Button } from '@repo/design-system/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import { XIcon } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { InviteLinkPanel } from './InviteLinkPanel';

interface AddMemberModalProps {
    isOpen: boolean;
    onClose: () => void;
    onSuccess?: () => void;
}

interface InviteFormData {
    email: string;
    role: string;
}

export const AddMemberModal = ({ isOpen, onClose, onSuccess }: AddMemberModalProps) => {
    const [formData, setFormData] = useState<InviteFormData>({
        email: '',
        role: 'EDITOR',
    });
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [emailError, setEmailError] = useState<string | null>(null);
    const [inviteLink, setInviteLink] = useState<string | null>(null);

    const { emailEnabled } = useCapabilities();

    // Get user data and API hooks
    const { currentWorkspace } = useWorkspace();
    const { inviteMember, isAuthReady } = useMembersApi();

    // Check if current user can invite members (Owner, Admin, or Editor)
    const canInviteMembers = currentWorkspace?.role === 'OWNER' || currentWorkspace?.role === 'ADMIN' || currentWorkspace?.role === 'EDITOR';

    // Close modal immediately if user doesn't have invite permissions
    useEffect(() => {
        if (isOpen && !canInviteMembers) {
            onClose();
        }
    }, [isOpen, canInviteMembers, onClose]);

    const handleClose = useCallback(() => {
        setFormData({
            email: '',
            role: 'EDITOR',
        });
        setError(null);
        setEmailError(null);
        setInviteLink(null);
        onClose();
    }, [onClose, currentWorkspace]);

    const validateEmail = useCallback((email: string): boolean => {
        const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
        return emailRegex.test(email);
    }, []);

    const handleFormSubmit = useCallback(async (e: React.FormEvent) => {
        e.preventDefault();

        if (!formData.email || !formData.role) {
            setError('Please fill in all required fields');
            return;
        }

        // Validate email format
        if (!validateEmail(formData.email.trim())) {
            setEmailError('Please enter a valid email address');
            return;
        }

        if (!isAuthReady) {
            setError('Authentication is not ready');
            return;
        }

        if (!currentWorkspace?.id) {
            setError('No workspace selected');
            return;
        }

        try {
            setIsSubmitting(true);
            setError(null);

            // Send invite
            const result = await inviteMember({
                email: formData.email.trim(),
                role: formData.role
            });

            // Without email the invitee never gets a message, so the admin
            // has to pass the link on. Keep the modal open to show it.
            if (!emailEnabled && result.inviteLink) {
                setInviteLink(result.inviteLink);
                onSuccess?.();
                return;
            }

            handleClose();
            onSuccess?.();

        } catch (err: any) {
            console.error('Failed to invite member:', err);
            setError(err.message || 'Failed to invite member');
        } finally {
            setIsSubmitting(false);
        }
    }, [formData, isAuthReady, inviteMember, handleClose, onSuccess, validateEmail, currentWorkspace?.id, emailEnabled]);

    const handleEmailChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        const value = e.target.value;
        setFormData(prev => ({ ...prev, email: value }));

        // Clear error when user starts typing
        if (emailError) setEmailError(null);
    }, [emailError]);

    const handleEmailBlur = useCallback(() => {
        const trimmedEmail = formData.email.trim();

        if (!trimmedEmail) {
            setEmailError(null);
            return;
        }

        // Validate email format
        if (!validateEmail(trimmedEmail)) {
            setEmailError('Please enter a valid email address');
        }
    }, [formData.email, validateEmail]);

    // All available roles - will be filtered based on current user's role
    const allRoleOptions = [
        { value: 'OWNER', label: 'Owner' },
        { value: 'ADMIN', label: 'Admin' },
        { value: 'EDITOR', label: 'Editor' },
        { value: 'VIEWER', label: 'Viewer' },
    ];

    // Filter roles based on current user's role
    // Owner can invite all roles, Admin can invite Admin/Editor/Viewer, Editor can invite Editor/Viewer
    const roleOptions = useMemo(() => {
        const currentRole = currentWorkspace?.role;

        // There can only be one owner; never allow inviting OWNER.
        const nonOwnerRoles = allRoleOptions.filter((r) => r.value !== 'OWNER');

        if (currentRole === 'OWNER') {
            return nonOwnerRoles;
        }
        if (currentRole === 'ADMIN') {
            return nonOwnerRoles;
        }
        if (currentRole === 'EDITOR') {
            return nonOwnerRoles.filter((r) => r.value === 'EDITOR' || r.value === 'VIEWER');
        }

        // Viewers (or unknown roles) shouldn't be inviting, but keep a safe fallback.
        return nonOwnerRoles.filter((r) => r.value === 'VIEWER');
    }, [currentWorkspace?.role]);

    return (
        <Dialog open={isOpen} onOpenChange={handleClose}>
            <DialogContent
                className="sm:max-w-md"
                onInteractOutside={(event) => event.preventDefault()}
            >
                <DialogHeader className="flex flex-row items-center justify-between">
                    <DialogTitle className='font-semibold text-lg'>Add new member</DialogTitle>
                </DialogHeader>

                {/* Error Message */}
                {error && (
                    <div className='flex items-center gap-2 rounded-lg border border-destructive/24 bg-destructive/10 p-3'>
                        <XIcon className="h-4 w-4 shrink-0 text-destructive" />
                        <span className="flex-1 text-destructive text-sm">{error}</span>
                    </div>
                )}

                {inviteLink ? (
                    <InviteLinkPanel link={inviteLink} onDone={handleClose} />
                ) : (
                <form onSubmit={handleFormSubmit} className="space-y-4">
                    {/* Email Address */}
                    <div className="space-y-2">
                        <Label htmlFor="emailAddress">Email address</Label>
                        <div className="space-y-2">

                            <Input
                                id="emailAddress"
                                type="email"
                                placeholder="Enter email address"
                                value={formData.email}
                                onChange={handleEmailChange}
                                onBlur={handleEmailBlur}
                                className={emailError ? 'border-destructive' : ''}
                            />

                            {/* Email Error Message */}
                            {emailError && (
                                <p className="text-destructive text-sm">{emailError}</p>
                            )}
                        </div>
                    </div>

                    {/* Role Selection */}
                    <div className="space-y-2">
                        <Label htmlFor="accessType">Access type</Label>
                        <Select
                            value={formData.role}
                            onValueChange={(value) => setFormData(prev => ({ ...prev, role: value }))}
                        >
                            <SelectTrigger className="w-full">
                                <SelectValue placeholder="Select access type" />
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

                    {/* Submit Button */}
                    <div className="flex justify-start pt-4">
                        <Button
                            type="submit"
                            disabled={isSubmitting || !isAuthReady}
                            className="w-full"
                        >
                            {isSubmitting ? 'Inviting…' : 'Send invite'}
                        </Button>
                    </div>
                </form>
                )}
            </DialogContent>
        </Dialog>
    );
};