'use client';

import { useEnsureSubscriptionStatus } from '@/hooks/useEnsureSubscriptionStatus';
import { useWorkspace } from '@/hooks/useWorkspace';
import type { Workspace } from '@/store/types';
import { Badge } from '@repo/design-system/components/ui/badge';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import {
    Tooltip,
    TooltipContent,
    TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { cn, toast } from '@repo/design-system/lib/utils';
import { Check, Loader2, Plus, RefreshCw } from 'lucide-react';
import { useRouter } from 'next/navigation';
import React from 'react';

type SidebarWorkspaceSwitcherProps = {
    /** Whether the sidebar is expanded (shows name) or collapsed (icon only) */
    sidebarOpen?: boolean;
};

const getWorkspaceInitial = (name?: string) => {
    const trimmed = name?.trim();
    return trimmed ? trimmed[0]!.toUpperCase() : 'W';
};

export const SidebarWorkspaceSwitcher = ({
    sidebarOpen = true,
}: SidebarWorkspaceSwitcherProps) => {
    const router = useRouter();
    const {
        currentWorkspace,
        workspaces,
        switchWorkspace,
        isSwitching,
        isInitialized,
        error,
    } = useWorkspace();

    // Only owners can add a new workspace.
    const isOwner = currentWorkspace?.role === 'OWNER';

    const handleWorkspaceSelect = async (workspace: Workspace) => {
        // Skip if already on this workspace or currently switching.
        if (workspace.id === currentWorkspace?.id || isSwitching) {
            return;
        }
        await switchWorkspace(workspace.id);
    };

    const handleCreateWorkspace = () => {
        router.push('/create-workspace');
    };

    // Surface workspace errors as a toast.
    React.useEffect(() => {
        if (error) {
            toast.error('Workspace Error', {
                description: error.message,
            });
        }
    }, [error]);

    const subscription = useEnsureSubscriptionStatus(currentWorkspace?.id);
    const isOnTrial = subscription?.status === 'trialing';
    const isPastDue = subscription?.status === 'past_due';
    const planLabel = isPastDue
        ? 'Past Due'
        : isOnTrial
            ? 'Free Trial'
            : subscription?.plan?.title;
    const planBadgeVariant: React.ComponentProps<typeof Badge>['variant'] = isPastDue
        ? 'destructive'
        : isOnTrial
            ? 'warning-subtle'
            : 'secondary';

    const isBusy = !isInitialized || isSwitching;
    const workspaceLabel = isInitialized
        ? currentWorkspace?.name ?? 'Select workspace'
        : 'Loading...';
    const workspaceInitial = getWorkspaceInitial(currentWorkspace?.name);

    const trigger = sidebarOpen ? (
        <button
            type="button"
            disabled={isBusy}
            className={cn(
                'flex w-full items-center gap-3 rounded-xl border border-border bg-card px-4 py-2.5 text-left transition-colors',
                isBusy
                    ? 'cursor-default opacity-80'
                    : 'cursor-pointer hover:bg-muted'
            )}
            aria-label="Switch workspace"
        >
            <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-sm bg-gradient-to-br from-primary to-primary font-semibold text-white text-xs">
                {workspaceInitial}
            </span>
            <span
                className={cn(
                    'min-w-0 flex-1 truncate font-semibold text-foreground text-sm leading-tight',
                    !currentWorkspace && isInitialized && 'font-normal text-muted-foreground'
                )}
            >
                {workspaceLabel}
            </span>
            {planLabel && !isBusy ? (
                <Badge variant={planBadgeVariant} className="shrink-0 text-xs">
                    {planLabel}
                </Badge>
            ) : null}
            {isBusy ? (
                <Loader2 className="h-4 w-4 shrink-0 animate-spin text-muted-foreground" />
            ) : null}
        </button>
    ) : (
        <button
            type="button"
            disabled={isBusy}
            className={cn(
                'group flex w-full flex-col items-center overflow-hidden rounded-lg border border-border bg-card shadow-sm transition-colors',
                isBusy ? 'cursor-default opacity-80' : 'cursor-pointer hover:border-border'
            )}
            aria-label="Switch workspace"
        >
            <span className="flex items-center justify-center p-1">
                <span
                    className={cn(
                        'flex h-7 w-7 items-center justify-center rounded-md font-semibold text-white text-xs',
                        'bg-gradient-to-br from-primary to-primary'
                    )}
                >
                    {isBusy ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                        workspaceInitial
                    )}
                </span>
            </span>
            <span className="flex w-full items-center justify-center border-border border-t py-1 text-muted-foreground transition-colors group-hover:text-foreground">
                <RefreshCw className="h-3 w-3 shrink-0" aria-hidden="true" />
            </span>
        </button>
    );

    return (
        <DropdownMenu>
            {sidebarOpen ? (
                <DropdownMenuTrigger asChild disabled={isBusy}>
                    {trigger}
                </DropdownMenuTrigger>
            ) : (
                <Tooltip>
                    <TooltipTrigger asChild>
                        <DropdownMenuTrigger asChild disabled={isBusy}>
                            {trigger}
                        </DropdownMenuTrigger>
                    </TooltipTrigger>
                    <TooltipContent side="right">
                        {planLabel ? `${workspaceLabel} · ${planLabel}` : workspaceLabel}
                    </TooltipContent>
                </Tooltip>
            )}
            <DropdownMenuContent
                align="start"
                side={sidebarOpen ? 'bottom' : 'right'}
                className="w-64"
            >
                <div className="max-h-64 overflow-y-auto">
                    {workspaces.length > 0 ? (
                        workspaces.map((workspace: Workspace) => {
                            const isCurrentWorkspace =
                                workspace.id === currentWorkspace?.id;

                            return (
                                <DropdownMenuItem
                                    key={workspace.id}
                                    className={cn(
                                        'flex cursor-pointer items-center justify-between',
                                        isCurrentWorkspace && 'bg-accent text-primary'
                                    )}
                                    onClick={() => handleWorkspaceSelect(workspace)}
                                    disabled={isSwitching}
                                >
                                    <div className="flex flex-1 flex-col">
                                        <div className="font-medium">{workspace.name}</div>
                                        {isCurrentWorkspace && (
                                            <div className="text-primary text-xs">
                                                Current workspace
                                            </div>
                                        )}
                                    </div>
                                    {isCurrentWorkspace && (
                                        <Check className="ml-2 h-4 w-4 shrink-0 text-primary" />
                                    )}
                                </DropdownMenuItem>
                            );
                        })
                    ) : (
                        <DropdownMenuItem disabled>
                            <div className="text-muted-foreground">No workspaces available</div>
                        </DropdownMenuItem>
                    )}
                </div>

                {isOwner && (
                    <>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                            className="flex cursor-pointer items-center gap-2 text-primary hover:bg-accent hover:text-primary/80"
                            onClick={handleCreateWorkspace}
                        >
                            <Plus className="h-4 w-4" />
                            <span className="font-medium">Add Workspace</span>
                        </DropdownMenuItem>
                    </>
                )}
            </DropdownMenuContent>
        </DropdownMenu>
    );
};
