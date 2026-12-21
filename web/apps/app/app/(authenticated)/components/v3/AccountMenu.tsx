'use client';

import { useSignOut } from '@/hooks/useSignOut';
import { useUser } from '@repo/auth/client';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import { LogOut, User } from 'lucide-react';
import Link from 'next/link';
import { useEffect, useState } from 'react';

function initialsOf(first: string, last: string, email: string): string {
  const pair = `${first.charAt(0)}${last.charAt(0)}`.toUpperCase();
  return pair || email.charAt(0).toUpperCase() || 'U';
}

// Prototype core.js:199 button and core.js:204-207 menu, without the prototype-only items.
export function AccountMenu() {
  const { user } = useUser();
  const [imgError, setImgError] = useState(false);
  useEffect(() => setImgError(false), [user?.imageUrl]);
  const { handleSignOut, isSigningOut } = useSignOut();
  const first = user?.firstName ?? '';
  const last = user?.lastName ?? '';
  const email = user?.primaryEmailAddress?.emailAddress ?? '';
  const name = `${first} ${last}`.trim() || email.split('@')[0] || 'User';

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className="flex size-8 shrink-0 items-center justify-center rounded-full text-left hover:bg-accent"
          aria-haspopup="menu"
          aria-label={`Account menu: ${name}`}
          title={name}
        >
          <span
            aria-hidden="true"
            className="grid size-8 shrink-0 place-items-center overflow-hidden rounded-full bg-muted text-xs font-medium text-foreground"
          >
            {user?.imageUrl && !imgError ? (
              <img
                src={user.imageUrl}
                alt=""
                className="size-full object-cover"
                onError={() => setImgError(true)}
              />
            ) : (
              initialsOf(first, last, email)
            )}
          </span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="bottom" align="end" className="w-[260px]">
        <DropdownMenuLabel className="truncate text-xs font-normal text-muted-foreground">
          {email}
        </DropdownMenuLabel>
        <DropdownMenuItem asChild>
          <Link href="/settings/profile">
            <User className="size-4" aria-hidden="true" />
            Profile
          </Link>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          disabled={isSigningOut}
          onSelect={() => {
            void handleSignOut();
          }}
        >
          <LogOut className="size-4" aria-hidden="true" />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
