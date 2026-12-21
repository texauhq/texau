'use client';

import { EditWorkspaceDialog } from '@/app/(authenticated)/components/EditWorkspaceDialog';
import { getRoleInfo } from '@/constants/roles';
import { useWorkspaceApi } from '@/services/workspaceApi';
import { selectActiveWorkspace } from '@/store/selectors';
import { updateWorkspaceInState } from '@/store/slices/userSlice';
import { authProvider } from '@/lib/edition';
import { supportEmail } from '@/lib/publicUrls';
import { useUser as useClerkUser } from '@repo/auth/client';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { SectionHeading } from '@repo/design-system/components/ui/section-heading';
import { UserAvatar } from '@repo/design-system/components/ui/user-avatar';
import { Pencil, ShieldCheckIcon } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { ActiveDevices, AlertMessage, ChangePassword, TwoStepVerification } from './components';

function ProfilePage() {
    const { user, isLoaded } = useClerkUser();
    const localAuth = authProvider() === 'local';
    const support = supportEmail();
    const activeWorkspace = useSelector(selectActiveWorkspace);
    const dispatch = useDispatch();
    const { updateWorkspaceName } = useWorkspaceApi();

    // Memoize role info to avoid redundant computations
    const roleInfo = useMemo(() => {
        return activeWorkspace?.role ? getRoleInfo(activeWorkspace.role) : null;
    }, [activeWorkspace?.role]);


    const [isEditWorkspaceDialogOpen, setIsEditWorkspaceDialogOpen] = useState(false);
    const [isUpdatingProfile, setIsUpdatingProfile] = useState(false);
    const [profileError, setProfileError] = useState<string | null>(null);
    const [profileSuccess, setProfileSuccess] = useState<string | null>(null);

    // Check if user can edit workspace
    const canEditWorkspace = activeWorkspace?.role === 'ADMIN' || activeWorkspace?.role === 'OWNER';

    const [profileData, setProfileData] = useState({
        firstName: '',
        lastName: '',
        email: '',
    });

    // Initialize profile data when user loads
    useEffect(() => {
        if (user && isLoaded) {
            setProfileData({
                firstName: user.firstName || '',
                lastName: user.lastName || '',
                email: user.primaryEmailAddress?.emailAddress || '',
            });
        }
    }, [user, isLoaded]);

    const hasProfileChanges = useMemo(() => {
        if (!user || !isLoaded) return false;
        return (
            profileData.firstName !== (user.firstName || '') ||
            profileData.lastName !== (user.lastName || '')
        );
    }, [user, isLoaded, profileData.firstName, profileData.lastName]);

    const handleProfileChange = (field: string, value: string) => {
        setProfileData(prev => ({
            ...prev,
            [field]: value
        }));
    };

    const handleProfileUpdate = useCallback(async () => {
        if (!user || !isLoaded) {
            setProfileError('User data is not loaded. Please try again.');
            return;
        }

        try {
            setIsUpdatingProfile(true);
            setProfileError(null);
            setProfileSuccess(null);

            await user.update({
                firstName: profileData.firstName,
                lastName: profileData.lastName,
            });

            setProfileSuccess('Profile updated successfully!');

        } catch (err: unknown) {
            const error = err as { errors?: { longMessage?: string }[] };
            setProfileError(error.errors?.[0]?.longMessage || 'Failed to update profile. Please try again.');
        } finally {
            setIsUpdatingProfile(false);
        }
    }, [user, isLoaded, profileData.firstName, profileData.lastName]);

    const handleUpdateWorkspace = async (newName: string) => {
        if (!activeWorkspace) {
            throw new Error('No workspace selected');
        }

        const previousName = activeWorkspace.name;

        // Optimistically update workspace name in Redux store before the API call
        dispatch(updateWorkspaceInState({ workspaceId: activeWorkspace.id, name: newName }));

        try {
            await updateWorkspaceName(activeWorkspace.id, { name: newName });
        } catch (error) {
            // Revert optimistic update on failure
            dispatch(updateWorkspaceInState({ workspaceId: activeWorkspace.id, name: previousName }));
            throw error;
        }
    };

    return (
        <div className='space-y-8'>
            {/* General Information Section */}
            <div className="max-w-[560px] space-y-6">
                <SectionHeading title="General information" />

                {/* Success Message */}
                {profileSuccess && (
                    <AlertMessage
                        message={profileSuccess}
                        variant="success"
                        onDismiss={() => setProfileSuccess(null)}
                    />
                )}

                {/* Error Message */}
                {profileError && (
                    <AlertMessage
                        message={profileError}
                        variant="error"
                        onDismiss={() => setProfileError(null)}
                    />
                )}

                {/* First Name and Last Name Row */}
                <div className='flex flex-col gap-4 lg:flex-row lg:items-end'>
                    <UserAvatar
                        className="size-14 shrink-0"
                        fallbackClassName="text-lg"
                        imageUrl={user?.imageUrl}
                        hasImage={user?.hasImage}
                        firstName={user?.firstName}
                        lastName={user?.lastName}
                    />
                    <div className="flex min-w-0 flex-1 flex-col gap-4 sm:flex-row lg:gap-6">
                        <div className="min-w-0 flex-1 space-y-2">
                            <Label htmlFor="firstName">First name</Label>
                            <Input
                                id="firstName"
                                placeholder="Enter your first name"
                                value={profileData.firstName}
                                onChange={(e) => handleProfileChange('firstName', e.target.value)}
                                className="w-full"
                            />
                        </div>
                        <div className="min-w-0 flex-1 space-y-2">
                            <Label htmlFor="lastName">Last name</Label>
                            <Input
                                id="lastName"
                                placeholder="Enter your last name"
                                value={profileData.lastName}
                                onChange={(e) => handleProfileChange('lastName', e.target.value)}
                                className="w-full"
                            />
                        </div>
                    </div>
                </div>

                {/* Email Address */}
                <div className="space-y-2">
                    <Label htmlFor="email">Email address</Label>
                    <Input
                        id="email"
                        type="email"
                        placeholder="Enter your email address"
                        value={profileData.email}
                        disabled
                        className="bg-muted"
                    />
                    {support ? (
                        <p
                            className='font-light text-muted-foreground text-xs leading-[145%]'
                        >
                            Please contact <a href={`mailto:${support}`} className="font-medium text-primary hover:underline">support</a> to update your email address
                        </p>
                    ) : null}
                </div>

                <div className="flex justify-end">
                    <Button
                        onClick={handleProfileUpdate}
                        disabled={isUpdatingProfile || !isLoaded || !hasProfileChanges}
                        className="px-6"
                    >
                        {isUpdatingProfile ? (
                            <>
                                <div className='h-4 w-4 animate-spin rounded-full border-current border-b-2' />
                                <span>Saving...</span>
                            </>
                        ) : (
                            'Save changes'
                        )}
                    </Button>
                </div>
            </div>

            {/* Workspace Access Section */}
            {activeWorkspace && roleInfo && (
                <div className="space-y-6">
                    <SectionHeading title="Workspace" />

                    <div className="flex items-start gap-4 rounded-lg border p-4">
                        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-muted">
                            <ShieldCheckIcon className="h-5 w-5 text-muted-foreground" strokeWidth={2} />
                        </div>
                        <div className="flex-1 space-y-1">
                            <div className="flex flex-wrap items-center gap-2.5">
                                <h3 className="font-semibold text-base text-foreground">
                                    {activeWorkspace.name}
                                </h3>
                                <Badge variant={roleInfo.badgeVariant}>{roleInfo.label}</Badge>
                            </div>
                            <p className="text-muted-foreground text-sm leading-relaxed">
                                {roleInfo.description}
                            </p>
                        </div>
                        {canEditWorkspace && (
                            <Button
                                variant="ghost"
                                size="icon"
                                className="h-8 w-8 shrink-0"
                                onClick={() => setIsEditWorkspaceDialogOpen(true)}
                                title="Edit workspace name"
                            >
                                <Pencil className="h-4 w-4 text-muted-foreground" />
                            </Button>
                        )}
                    </div>
                </div>
            )}

            {localAuth ? (
                <div className="space-y-4">
                    <SectionHeading title="Password" />
                    <ChangePassword />
                </div>
            ) : (
                <>
                    <div className="space-y-4">
                        <SectionHeading title="Two-step verification" />
                        <TwoStepVerification />
                    </div>
                    <div className="space-y-4">
                        <SectionHeading title="Active devices" />
                        <ActiveDevices />
                    </div>
                </>
            )}

            {/* Edit Workspace Dialog */}
            {activeWorkspace && (
                <EditWorkspaceDialog
                    open={isEditWorkspaceDialogOpen}
                    onOpenChange={setIsEditWorkspaceDialogOpen}
                    currentName={activeWorkspace.name}
                    onUpdate={handleUpdateWorkspace}
                />
            )}
        </div>
    );
}

export default function ProfileSettingsPage() {
    return <ProfilePage />;
}