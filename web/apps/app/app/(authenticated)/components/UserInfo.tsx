'use client';

import { useUser, useUserComputed } from '@/store/hooks/useUser';
import { Button } from '@repo/design-system/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { AlertCircleIcon, RefreshCwIcon, UserIcon, Pencil } from 'lucide-react';
import { EditWorkspaceDialog } from './EditWorkspaceDialog';
import { useWorkspaceApi } from '@/services/workspaceApi';
import React from 'react';
import { useDispatch } from 'react-redux';
import { updateWorkspaceInState } from '@/store/slices/userSlice';

export const UserInfo = () => {
    const { user, isLoading, error, refetchUser, isAuthenticated } = useUser();
    const { fullName, initials, email, userId } = useUserComputed();
    const { updateWorkspaceName } = useWorkspaceApi();
    const dispatch = useDispatch();

    // State for edit dialog
    const [isEditDialogOpen, setIsEditDialogOpen] = React.useState(false);
    const [selectedWorkspace, setSelectedWorkspace] = React.useState<{ id: string; name: string } | null>(null);

    const handleEditClick = (workspace: { id: string; name: string }) => {
        setSelectedWorkspace(workspace);
        setIsEditDialogOpen(true);
    };

    const handleUpdateWorkspace = async (newName: string) => {
        if (!selectedWorkspace) {
            throw new Error('No workspace selected');
        }

        const previousName = selectedWorkspace.name;

        // Optimistically update workspace name in Redux store before the API call
        dispatch(updateWorkspaceInState({ workspaceId: selectedWorkspace.id, name: newName }));

        try {
            await updateWorkspaceName(selectedWorkspace.id, { name: newName });
        } catch (error) {
            // Revert optimistic update on failure
            dispatch(updateWorkspaceInState({ workspaceId: selectedWorkspace.id, name: previousName }));
            throw error;
        }
    };

    if (isLoading) {
        return (
            <Card className="w-full max-w-md mx-auto">
                <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                        <UserIcon className="h-5 w-5" />
                        Loading User Data...
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    <div className="animate-pulse space-y-3">
                        <div className="h-4 bg-border rounded w-3/4"></div>
                        <div className="h-4 bg-border rounded w-1/2"></div>
                        <div className="h-4 bg-border rounded w-2/3"></div>
                    </div>
                </CardContent>
            </Card>
        );
    }

    if (error) {
        return (
            <Card className="w-full max-w-md mx-auto">
                <CardHeader>
                    <CardTitle className="flex items-center gap-2 text-destructive">
                        <AlertCircleIcon className="h-5 w-5" />
                        Error Loading User
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    <p className="text-destructive mb-4">{error}</p>
                    <Button onClick={refetchUser} variant="outline" size="sm">
                        <RefreshCwIcon className="h-4 w-4 mr-2" />
                        Retry
                    </Button>
                </CardContent>
            </Card>
        );
    }

    if (!user) {
        return (
            <Card className="w-full max-w-md mx-auto">
                <CardHeader>
                    <CardTitle>No User Data</CardTitle>
                </CardHeader>
                <CardContent>
                    <p className="text-muted-foreground">Unable to load user information.</p>
                </CardContent>
            </Card>
        );
    }

    return (
        <Card className="w-full max-w-md mx-auto">
            <CardHeader>
                <CardTitle className="flex items-center gap-2">
                    <UserIcon className="h-5 w-5" />
                    User Information
                </CardTitle>
                <CardDescription>
                    Data loaded from /users/me API
                </CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
                <div>
                    <label className="text-sm font-medium text-muted-foreground">Name</label>
                    <p className="text-sm">{fullName}</p>
                </div>
                <div>
                    <label className="text-sm font-medium text-muted-foreground">Email</label>
                    <p className="text-sm">{email}</p>
                </div>
                <div>
                    <label className="text-sm font-medium text-muted-foreground">Initials</label>
                    <p className="text-sm font-mono">{initials}</p>
                </div>
                <div>
                    <label className="text-sm font-medium text-muted-foreground">Workspaces</label>
                    <div className="space-y-1">
                        {user.Workspace.map((workspace) => {
                            const canEdit = workspace.role === 'ADMIN' || workspace.role === 'OWNER';
                            return (
                                <div key={workspace.id} className="flex items-center justify-between bg-muted px-2 py-1 rounded">
                                    <p className="text-sm">{workspace.name}</p>
                                    {canEdit && (
                                        <button
                                            type="button"
                                            onClick={() => handleEditClick({ id: workspace.id, name: workspace.name })}
                                            className="p-1 text-muted-foreground hover:text-muted-foreground/80 transition-colors"
                                            title="Edit workspace name"
                                        >
                                            <Pencil className="w-3.5 h-3.5" />
                                        </button>
                                    )}
                                </div>
                            );
                        })}
                    </div>
                </div>
                {/* TODO: WILL ADD ORGANIZATIONS BACK IN SOON */}
                {/* <div>
                    <label className="text-sm font-medium text-muted-foreground">Organizations</label>
                    <div className="space-y-1">
                        {user.organization.map((org) => (
                            <p key={org.id} className="text-sm bg-accent px-2 py-1 rounded">
                                {org.name} ({org.slug})
                            </p>
                        ))}
                    </div>
                </div> */}
                <div>
                    <label className="text-sm font-medium text-muted-foreground">User ID</label>
                    <p className="text-sm font-mono text-xs">{userId}</p>
                </div>
                <div>
                    <label className="text-sm font-medium text-muted-foreground">Status</label>
                    <p className="text-sm text-success">✓ {isAuthenticated ? 'Authenticated' : 'Not Authenticated'}</p>
                </div>
                <Button onClick={refetchUser} variant="outline" size="sm" className="w-full">
                    <RefreshCwIcon className="h-4 w-4 mr-2" />
                    Refresh User Data
                </Button>
            </CardContent>

            {/* Edit Workspace Dialog */}
            {selectedWorkspace && (
                <EditWorkspaceDialog
                    open={isEditDialogOpen}
                    onOpenChange={setIsEditDialogOpen}
                    currentName={selectedWorkspace.name}
                    onUpdate={handleUpdateWorkspace}
                />
            )}
        </Card>
    );
};
