'use client';

import * as React from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Loader2, Mail } from 'lucide-react';

export interface InviteConfirmationModalProps {
    /** Whether the modal is open */
    open: boolean;
    /** Name of the workspace the user is invited to */
    workspaceName: string;
    /** Name of the person who sent the invite */
    senderName?: string;
    /** Role the user will join as */
    role?: string;
    /** Whether an accept operation is in progress */
    accepting?: boolean;
    /** Whether a decline operation is in progress */
    declining?: boolean;
    /** Callback when the user accepts the invite */
    onAccept: () => void;
    /** Callback when the user declines the invite */
    onDecline: () => void;
}

/**
 * InviteConfirmationModal - Shown during onboarding when an invited workspace is detected.
 *
 * Replaces the previous auto-accept behaviour. The user can choose to accept
 * (joining the workspace) or decline (which surfaces the workspace selection
 * screen so they can join/create a different workspace).
 */
export const InviteConfirmationModal: React.FC<InviteConfirmationModalProps> = ({
    open,
    workspaceName,
    senderName,
    role,
    accepting = false,
    declining = false,
    onAccept,
    onDecline,
}) => {
    const handleInteractOutside = React.useCallback((e: Event) => {
        e.preventDefault();
    }, []);

    // Generate avatar color consistent with WorkspaceSelectionModal.
    // Guard against empty string: the modal is always mounted (not conditionally rendered),
    // so workspaceName is '' when the modal is closed and pendingInvite is null.
    // charCodeAt(0) on an empty string returns NaN, producing a broken className.
    const colors = [
        'bg-primary/15 text-primary',
        'bg-success/15 text-success',
        'bg-warning/15 text-warning',
        'bg-accent text-accent-foreground',
    ];
    const safeWorkspaceName = workspaceName.trim() || 'W';
    const initial = safeWorkspaceName.charAt(0).toUpperCase();
    const colorIndex = safeWorkspaceName.charCodeAt(0) % colors.length;
    const avatarColor = colors[colorIndex];

    const roleLabel = role
        ? role.charAt(0).toUpperCase() + role.slice(1).toLowerCase()
        : 'Member';

    return (
        <Dialog open={open} onOpenChange={() => { /* prevent close */ }}>
            <DialogContent
                className="w-[min(500px,calc(100dvw-24px))]! flex flex-col [&>button]:hidden animate-in fade-in-0 zoom-in-95 duration-200 rounded-none sm:rounded-lg"
                onInteractOutside={handleInteractOutside}
            >
                <DialogHeader className="flex-shrink-0 text-center items-center">
                    <div className="flex items-center justify-center w-12 h-12 rounded-full bg-primary/10 mb-2">
                        <Mail className="w-6 h-6 text-primary" />
                    </div>
                    <DialogTitle className="text-xl">You&apos;ve been invited!</DialogTitle>
                    <DialogDescription>
                        {senderName
                            ? <><span className="font-medium text-foreground">{senderName}</span> has invited you to join a workspace.</>
                            : 'You have been invited to join a workspace.'}
                    </DialogDescription>
                </DialogHeader>

                {/* Workspace card */}
                <div className="flex items-center gap-4 p-4 border border-border rounded-lg bg-muted/30 my-2">
                    <div className={`flex-shrink-0 w-12 h-12 rounded-lg ${avatarColor} flex items-center justify-center font-semibold text-base`}>
                        {initial}
                    </div>
                    <div className="flex flex-col min-w-0 flex-1">
                        <span className="font-bold text-foreground text-base truncate">{workspaceName}</span>
                        <span className="text-xs text-muted-foreground mt-0.5">
                            You will join as <span className="font-medium text-foreground">{roleLabel}</span>
                        </span>
                    </div>
                </div>

                <DialogFooter className="flex-shrink-0 flex-col sm:flex-row gap-2 pt-2">
                    <Button
                        variant="outline"
                        onClick={onDecline}
                        disabled={accepting || declining}
                        loading={declining}
                        className="w-full sm:w-auto min-h-[48px] touch-manipulation order-2 sm:order-1"
                    >
                        {declining ? 'Declining...' : 'Decline'}
                    </Button>
                    <Button
                        onClick={onAccept}
                        disabled={accepting || declining}
                        className="w-full sm:w-auto min-h-[48px] touch-manipulation order-1 sm:order-2"
                    >
                        {accepting ? (
                            <>
                                <Loader2 className="w-4 h-4 animate-spin" />
                                Joining...
                            </>
                        ) : (
                            'Accept & Join'
                        )}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};
