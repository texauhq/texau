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
import { PlusIcon, Inbox, Loader2 } from 'lucide-react';
import { Separator } from '@repo/design-system/components/ui/separator';

/**
 * Workspace type for the modal
 */
export interface Workspace {
    id: string;
    name: string;
    orgId: string;
    inviteId?: string;
    role?: string;
}

/**
 * Props for the WorkspaceSelectionModal component
 */
export interface WorkspaceSelectionModalProps {
    /** Whether the modal is open */
    open: boolean;
    /** Callback when modal open state changes */
    onOpenChange?: (open: boolean) => void;
    /** List of available workspaces to display */
    workspaces: Workspace[];
    /** Callback when a workspace is selected to join */
    onJoinWorkspace: (workspaceId: string, inviteId?: string, isInvited?: boolean) => void | Promise<void>;
    /** Callback when creating a new workspace */
    onCreateWorkspace: () => void | Promise<void>;
    /** Whether a workspace join operation is in progress */
    joiningWorkspace?: boolean;
    /** Whether a workspace creation operation is in progress */
    creatingWorkspace?: boolean;
    /** Optional error message to display */
    error?: string;
    /** Whether the modal can be closed by clicking outside or pressing ESC */
    preventClose?: boolean;
}

/**
 * WorkspaceSelectionModal - A reusable modal component for selecting or creating workspaces.
 * 
 * This component displays a list of available workspaces and allows users to:
 * - Join an existing workspace
 * - Create a new workspace
 * 
 * @example
 * ```tsx
 * <WorkspaceSelectionModal
 *   open={isOpen}
 *   workspaces={availableWorkspaces}
 *   onJoinWorkspace={handleJoin}
 *   onCreateWorkspace={handleCreate}
 *   joiningWorkspace={isJoining}
 *   creatingWorkspace={isCreating}
 * />
 * ```
 */
export const WorkspaceSelectionModal: React.FC<WorkspaceSelectionModalProps> = ({
    open,
    onOpenChange,
    workspaces,
    onJoinWorkspace,
    onCreateWorkspace,
    joiningWorkspace = false,
    creatingWorkspace = false,
    error,
    preventClose = true,
}) => {
    const handleOpenChange = React.useCallback((newOpen: boolean) => {
        if (preventClose && !newOpen) {
            // Prevent closing if preventClose is true
            return;
        }
        onOpenChange?.(newOpen);
    }, [onOpenChange, preventClose]);

    const handleInteractOutside = React.useCallback((e: Event) => {
        if (preventClose) {
            e.preventDefault();
        }
    }, [preventClose]);

    const handleEscapeKeyDown = React.useCallback((e: KeyboardEvent) => {
        if (preventClose) {
            e.preventDefault();
        }
    }, [preventClose]);

    const handleWorkspaceClick = React.useCallback((workspace: Workspace) => {
        if (!joiningWorkspace && !creatingWorkspace) {
            onJoinWorkspace(workspace.id, workspace.inviteId, !!workspace.inviteId);
        }
    }, [onJoinWorkspace, joiningWorkspace, creatingWorkspace]);

    return (
        <>
            <style>{`
                .workspace-scroll-container {
                    scrollbar-width: thin;
                    scrollbar-color: var(--border) transparent;
                }
                
                .workspace-scroll-container::-webkit-scrollbar {
                    width: 8px;
                }
                
                .workspace-scroll-container::-webkit-scrollbar-track {
                    background: transparent;
                    border-radius: 4px;
                }
                
                .workspace-scroll-container::-webkit-scrollbar-thumb {
                    background-color: var(--border);
                    border-radius: 4px;
                    transition: background-color 0.2s ease;
                }
                
                .workspace-scroll-container::-webkit-scrollbar-thumb:hover {
                    background-color: var(--muted-foreground);
                }
            `}</style>
            <Dialog
                open={open}
                onOpenChange={handleOpenChange}
            >
                <DialogContent
                    className="sm:max-w-[min(48rem,calc(100dvw-24px))] max-h-[min(85dvh,var(--dialog-available-height))] flex flex-col [&>button]:hidden animate-in fade-in-0 zoom-in-95 duration-200 sm:w-auto rounded-none sm:rounded-lg"
                    onInteractOutside={handleInteractOutside}
                    onEscapeKeyDown={handleEscapeKeyDown}
                >
                    <DialogHeader className="flex-shrink-0">
                        <DialogTitle>Select a Workspace</DialogTitle>
                        <DialogDescription>
                            Workspaces help you organize your projects and collaborate with your team. Join an existing workspace or create your own to get started.
                        </DialogDescription>
                        {workspaces.length > 0 && (
                            <p className="text-xs text-muted-foreground mt-2">
                                {workspaces.length} {workspaces.length === 1 ? 'workspace' : 'workspaces'} available
                            </p>
                        )}
                    </DialogHeader>

                    {error && (
                        <div className="flex-shrink-0 px-4 py-2 text-sm text-destructive" role="alert">
                            {error}
                        </div>
                    )}

                    <div className="flex flex-col gap-3 py-4 flex-1 min-h-0 overflow-y-auto pr-2 workspace-scroll-container">
                        {workspaces.length === 0 ? (
                            <div className="flex flex-col items-center justify-center py-12 text-center">
                                <div className="w-16 h-16 rounded-full bg-muted flex items-center justify-center mb-4">
                                    <Inbox className="w-8 h-8 text-muted-foreground" />
                                </div>
                                <p className="text-sm font-medium text-foreground mb-1">
                                    No workspaces found
                                </p>
                                <p className="text-xs text-muted-foreground mb-6">
                                    Create your first workspace to get started!
                                </p>
                            </div>
                        ) : (
                            workspaces.map((workspace) => {
                                // Get first letter for avatar
                                const initial = workspace.name.charAt(0).toUpperCase();
                                // Generate a color based on workspace name for consistent avatar color
                                const colors = [
                                    'bg-primary/15 text-primary',
                                    'bg-success/15 text-success',
                                    'bg-warning/15 text-warning',
                                    'bg-accent text-accent-foreground',
                                ];
                                const colorIndex = workspace.name.charCodeAt(0) % colors.length;
                                const avatarColor = colors[colorIndex];

                                return (
                                    <div
                                        key={workspace.id}
                                        className="flex items-center justify-between p-4 sm:p-4 min-h-[60px] border border-border rounded-lg hover:bg-muted/50 hover:shadow-sm cursor-pointer transition-all duration-200 active:scale-[0.98] animate-in fade-in slide-in-from-bottom-2 touch-manipulation"
                                        style={{ animationDelay: `${workspaces.indexOf(workspace) * 50}ms` }}
                                        onClick={() => handleWorkspaceClick(workspace)}
                                        role="button"
                                        tabIndex={0}
                                        onKeyDown={(e) => {
                                            if (e.key === 'Enter' || e.key === ' ') {
                                                e.preventDefault();
                                                handleWorkspaceClick(workspace);
                                            }
                                        }}
                                        aria-label={`Join workspace ${workspace.name}`}
                                    >
                                        <div className="flex items-center gap-3 flex-1 min-w-0">
                                            <div className={`flex-shrink-0 w-10 h-10 sm:w-12 sm:h-12 rounded-lg ${avatarColor} flex items-center justify-center font-semibold text-sm sm:text-base`}>
                                                {initial}
                                            </div>
                                            <div className="flex flex-col min-w-0 flex-1">
                                                <span className="font-bold text-foreground truncate text-base sm:text-lg">{workspace.name}</span>
                                            </div>
                                        </div>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            disabled={joiningWorkspace || creatingWorkspace}
                                            loading={joiningWorkspace}
                                            onClick={(e) => {
                                                e.stopPropagation();
                                                handleWorkspaceClick(workspace);
                                            }}
                                            className="flex-shrink-0 ml-3 min-h-[44px] min-w-[80px]"
                                        >
                                            Join
                                        </Button>
                                    </div>
                                );
                            })
                        )}
                    </div>

                    {workspaces.length > 0 && <Separator className="my-2" />}

                    {workspaces.length > 0 && (
                        <div className="flex-shrink-0 px-4 py-3 bg-accent rounded-lg border border-primary/24">
                            <p className="text-sm text-primary">
                                <span className="font-semibold">Note:</span> You will join as a viewer. Workspace admins can update your role later.
                            </p>
                        </div>
                    )}

                    <DialogFooter className="flex-shrink-0 flex-col sm:flex-row gap-2 pt-2">
                        <Button
                            onClick={onCreateWorkspace}
                            className="w-full sm:w-auto min-h-[48px] touch-manipulation min-w-[200px]"
                            disabled={joiningWorkspace || creatingWorkspace}
                        >
                            {creatingWorkspace ? (
                                <>
                                    <Loader2 className="w-4 h-4 animate-spin" />
                                    Creating Workspace...
                                </>
                            ) : (
                                <>
                                    <PlusIcon className="w-4 h-4" />
                                    Create New Workspace
                                </>
                            )}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </>
    );
};
