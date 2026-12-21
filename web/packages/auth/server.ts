import 'server-only';

import {
  auth as readAuth,
  currentUser as readCurrentUser,
} from '@clerk/nextjs/server';
import type { AuthUser } from './adapter';

export type { AuthUser } from './adapter';
export { authProxy } from './middleware';
export {
  auth,
  clerkClient,
  clerkClient as authAdmin,
  currentUser,
} from '@clerk/nextjs/server';

export async function getAuthUser(): Promise<AuthUser | null> {
  const session = await readAuth();
  if (!session.userId) {
    return null;
  }
  const user = await readCurrentUser();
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

export async function getServerToken(): Promise<string | null> {
  const session = await readAuth();
  if (!session.userId) {
    return null;
  }
  const token = await session.getToken();
  return token ?? null;
}

export type {
  DeletedObjectJSON,
  OrganizationJSON,
  OrganizationMembership,
  OrganizationMembershipJSON,
  UserJSON,
  WebhookEvent,
} from '@clerk/nextjs/server';
