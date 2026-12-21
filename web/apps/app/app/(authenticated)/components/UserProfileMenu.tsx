'use client';

import { useUser } from '@repo/auth/client';
import { UserAvatar } from '@repo/design-system/components/ui/user-avatar';
import {
    Popover,
    PopoverContent,
    PopoverTrigger,
} from '@repo/design-system/components/ui/popover';
import { cn } from '@repo/design-system/lib/utils';
import { LogOut } from 'lucide-react';
import { useState } from 'react';
import { useSignOut } from '@/hooks/useSignOut';

type UserProfileMenuProps = {
    /** Whether the sidebar is expanded (shows name) or collapsed (avatar only) */
    sidebarOpen?: boolean;
};

export const UserProfileMenu = ({ sidebarOpen = true }: UserProfileMenuProps) => {
    const { user, isLoaded } = useUser();
    const [isOpen, setIsOpen] = useState(false);
    const { handleSignOut, isSigningOut } = useSignOut();

    // Derive display values from Clerk user
    const fullName = user?.fullName || '';
    const email = user?.primaryEmailAddress?.emailAddress || '';
    const imageUrl = user?.imageUrl || '';
    const initials = (() => {
        if (user?.firstName && user?.lastName) {
            return `${user.firstName[0]}${user.lastName[0]}`.toUpperCase();
        }
        if (user?.firstName) return user.firstName[0]?.toUpperCase() || '';
        if (email) return email[0]?.toUpperCase() || '';
        return 'U';
    })();

    const displayName =
        fullName ||
        user?.firstName ||
        email?.split('@')[0] ||
        'User';

    return (
        <Popover open={isOpen} onOpenChange={setIsOpen}>
            <PopoverTrigger asChild>
                <button
                    type="button"
                    className={cn(
                        'flex items-center gap-3 rounded-xl bg-transparent border-0 p-0 cursor-pointer transition-colors hover:bg-accent',
                        sidebarOpen ? 'w-full px-3 py-2.5' : 'p-1.5'
                    )}
                    aria-label="User profile menu"
                >
                    <UserAvatar
                        className="h-9 w-9 shrink-0"
                        fallbackClassName="text-xs"
                        imageUrl={imageUrl}
                        hasImage={user?.hasImage}
                        initials={initials}
                        alt={displayName}
                    />
                    {sidebarOpen && (
                        <span className="truncate font-medium text-sm text-foreground">
                            {displayName}
                        </span>
                    )}
                </button>
            </PopoverTrigger>

            <PopoverContent
                side="top"
                align="start"
                sideOffset={8}
                className="w-[260px] rounded-xl border border-border bg-card p-0 shadow-lg"
            >
                {/* User Info Section */}
                <div className="flex items-center gap-3 border-b border-border px-4 py-3">
                    <UserAvatar
                        className="h-10 w-10 shrink-0"
                        fallbackClassName="text-xs"
                        imageUrl={imageUrl}
                        hasImage={user?.hasImage}
                        initials={initials}
                        alt={displayName}
                    />
                    <div className="flex min-w-0 flex-col">
                        <span className="truncate font-semibold text-sm text-foreground">
                            {displayName}
                        </span>
                        {email && (
                            <span className="truncate text-xs text-muted-foreground">
                                {email}
                            </span>
                        )}
                    </div>
                </div>

                {/* Sign Out Button */}
                <div className="p-1.5">
                    <button
                        type="button"
                        disabled={isSigningOut}
                        onClick={handleSignOut}
                        className={cn(
                            'flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm transition-colors',
                            isSigningOut
                                ? 'cursor-not-allowed text-muted-foreground'
                                : 'cursor-pointer text-foreground hover:bg-accent'
                        )}
                    >
                        <LogOut className="h-4 w-4 shrink-0" strokeWidth={1.5} />
                        <span>{isSigningOut ? 'Signing out...' : 'Sign out'}</span>
                    </button>
                </div>
            </PopoverContent>
        </Popover>
    );
};
