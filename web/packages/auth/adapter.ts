'use client';

import { useAuth, useClerk, useUser } from '@clerk/nextjs';

export type AuthUser = {
  id: string;
  email: string | null;
  firstName: string | null;
  lastName: string | null;
  imageUrl: string | null;
};

type ClerkUserFields = {
  id: string;
  primaryEmailAddress?: { emailAddress?: string | null } | null;
  firstName?: string | null;
  lastName?: string | null;
  imageUrl?: string | null;
};

export function toAuthUser(
  user: ClerkUserFields | null | undefined
): AuthUser | null {
  if (!user) {
    return null;
  }
  return {
    id: user.id,
    email: user.primaryEmailAddress?.emailAddress ?? null,
    firstName: user.firstName ?? null,
    lastName: user.lastName ?? null,
    imageUrl: user.imageUrl ?? null,
  };
}

export function useAuthUser(): { user: AuthUser | null; isLoaded: boolean } {
  const { user, isLoaded } = useUser();
  if (!isLoaded) {
    return { user: null, isLoaded: false };
  }
  return { user: toAuthUser(user), isLoaded: true };
}

export function useGetToken(): () => Promise<string | null> {
  const { getToken, isSignedIn } = useAuth();
  return async () => {
    if (!isSignedIn) {
      return null;
    }
    const token = await getToken();
    return token ?? null;
  };
}

export function useSignOut(): () => Promise<void> {
  const { signOut } = useClerk();
  return async () => {
    await signOut();
  };
}

export function useAuthClient(): ReturnType<typeof useClerk> {
  return useClerk();
}
