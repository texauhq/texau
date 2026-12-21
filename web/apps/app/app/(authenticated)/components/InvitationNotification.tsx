'use client';
import { type InvitedMember, useMembersApi } from '@/services/membersApi';
import { useUser } from '@/store/hooks/useUser';
import { Button } from '@repo/design-system/components/ui/button';
import { toast } from '@repo/design-system/lib/utils';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { useEffect, useRef, useState } from 'react';


interface InvitationNotificationProps {
    onClose: () => void;
    // When true, the dialog was opened manually by the user (e.g. clicking the
    // notification feed) — if no pending invites exist we show a toast so the
    // click isn't a silent no-op. SSE-driven opens don't need this since the
    // event itself implies an invite arrived.
    isManualOpen?: boolean;
}

export function InvitationNotification({ onClose, isManualOpen = false }: InvitationNotificationProps) {
    const [invitation, setInvitation] = useState<InvitedMember | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const [isProcessing, setIsProcessing] = useState(false);
    const { getUserPendingInvites, acceptInvitation, declineInvitation, isAuthReady } = useMembersApi();
    const { refreshUser } = useUser();
    // Helper function to get avatar color
    const getAvatarColor = (email: string) => {
        const colors = [
            'bg-primary',
            'bg-success',
            'bg-primary',
            'bg-warning',
            'bg-pink-500',
            'bg-primary',
            'bg-destructive',
            'bg-primary'
        ];
        const hash = email.split('').reduce((a, b) => {
            a = ((a << 5) - a) + b.charCodeAt(0);
            return a & a;
        }, 0);
        return colors[Math.abs(hash) % colors.length];
    };

    // Helper function to get initials from email
    const getInitials = (email: string) => {
        const name = email.split('@')[0];
        const parts = name.split('.');
        if (parts.length >= 2) {
            return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
        }
        return name.substring(0, 2).toUpperCase();
    };

    // Helper function to format inviter name
    const getInviterName = (email: string) => {
        const name = email.split('@')[0];
        return name.split('.').map(part =>
            part.charAt(0).toUpperCase() + part.slice(1)
        ).join(' ');
    };

    // Helper function to calculate days until expiration
    const getDaysUntilExpiration = (expiresAt: string) => {
        const now = new Date();
        const expiration = new Date(expiresAt);
        const diffTime = expiration.getTime() - now.getTime();
        const diffDays = Math.ceil(diffTime / (1000 * 60 * 60 * 24));
        return diffDays;
    };

    // Tracks whether the component is still mounted so async fetches can avoid
    // setting state after onClose() unmounts us via the wrapper.
    const isMountedRef = useRef(true);
    useEffect(() => {
        isMountedRef.current = true;
        return () => {
            isMountedRef.current = false;
        };
    }, []);

    // Load pending invites
    useEffect(() => {
        const loadPendingInvites = async () => {
            if (!isAuthReady) {
                if (isMountedRef.current) setIsLoading(false);
                return;
            }

            try {
                const response = await getUserPendingInvites();
                if (!isMountedRef.current) return;
                if (response.data && response.data.length > 0) {
                    setInvitation(response.data[0]); // Show the first invitation
                } else if (isManualOpen) {
                    toast.info('No pending invitations', {
                        description: 'You don\'t have any open workspace invitations right now.',
                    });
                    onClose();
                    return;
                }
            } catch (error) {
                console.error('Failed to load pending invites:', error);
                if (!isMountedRef.current) return;
                if (isManualOpen) {
                    toast.error('Could not load invitations', {
                        description: 'Please try again in a moment.',
                    });
                    onClose();
                    return;
                }
            } finally {
                if (isMountedRef.current) setIsLoading(false);
            }
        };

        loadPendingInvites();
    }, [isAuthReady, isManualOpen]);

    const handleAccept = async () => {
        if (!invitation || !isAuthReady) return;

        try {
            setIsProcessing(true);
            await acceptInvitation(invitation.workspaceId, invitation.id);

            toast.success('Invitation accepted', {
                description: `You're now a member of ${invitation.workspace?.name || 'the workspace'}.`,
            });

            // Close notification immediately - API returns {message: 'Invite accepted successfully'}
            onClose();
            // Refresh user data in background to get updated workspace list
            refreshUser();
        } catch (error) {
            console.error('Failed to accept invitation:', error);
            toast.error('Could not accept invitation', {
                description: 'Please try again or contact the workspace owner.',
            });
        } finally {
            setIsProcessing(false);
        }
    };

    const handleDecline = async () => {
        if (!invitation || !isAuthReady) return;

        try {
            setIsProcessing(true);
            await declineInvitation(invitation.id);

            toast.success('Invitation declined', {
                description: `You've declined the invitation to ${invitation.workspace?.name || 'the workspace'}.`,
            });

            // Close notification - API returns success message
            onClose();
        } catch (error) {
            console.error('Failed to decline invitation:', error);
            toast.error('Could not decline invitation', {
                description: 'Please try again.',
            });
        } finally {
            setIsProcessing(false);
        }
    };

    if (isLoading || !invitation) {
        return null;
    }

    const daysUntilExpiration = getDaysUntilExpiration(invitation.expiresAt);
    const inviterInitials = getInitials(invitation.email);
    const inviterName = getInviterName(invitation.email);

    return (
        <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
            <DialogContent className="max-w-lg border-primary/24 bg-card" closeButtonClassName="hidden">
                <DialogDescription className="sr-only">Accept or decline this workspace invitation.</DialogDescription>
                <div className="flex items-start gap-4">
                    {/* Inviter Avatar */}
                    <div className={`flex h-12 w-12 items-center justify-center rounded-full font-medium text-sm text-white ${getAvatarColor(invitation.email)}`}>
                        {inviterInitials}
                    </div>

                    {/* Main Content */}
                    <div className='min-w-0 flex-1'>
                        <DialogTitle className="mb-2 font-semibold text-base text-foreground">
                            Workspace Invitation
                        </DialogTitle>
                        <div className="mb-1 text-foreground text-sm">
                            You have been invited as <span className="font-semibold text-primary">{invitation.role.charAt(0) + invitation.role.slice(1).toLowerCase()}</span> to <span className="font-semibold">{invitation.workspace?.name || 'Workspace'}</span>
                        </div>
                        <div className="mb-4 text-muted-foreground text-xs">
                            Invitation expires in {daysUntilExpiration} days.
                        </div>

                        {/* Action Buttons */}
                        <div className="flex items-center gap-3">
                            <Button
                                variant="outline"
                                size="sm"
                                onClick={handleDecline}
                                disabled={isProcessing}
                                className='border-border'
                            >
                                Decline
                            </Button>
                            <Button
                                size="sm"
                                onClick={handleAccept}
                                disabled={isProcessing}
                            >
                                {isProcessing ? 'Processing...' : 'Accept Invitation'}
                            </Button>
                        </div>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
}
