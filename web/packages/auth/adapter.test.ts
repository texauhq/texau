import { expect, test, vi } from 'vitest';
import { useAuthUser, useGetToken } from './adapter';
import { getAuthUser } from './server';

const clerk = vi.hoisted(() => ({
  useUser: vi.fn(),
  useAuth: vi.fn(),
  auth: vi.fn(),
  currentUser: vi.fn(),
  getToken: vi.fn(),
}));

vi.mock('server-only', () => ({}));

vi.mock('@clerk/nextjs', () => ({
  useUser: () => clerk.useUser(),
  useAuth: () => clerk.useAuth(),
  useClerk: () => ({ signOut: vi.fn() }),
}));

vi.mock('@clerk/nextjs/server', () => ({
  auth: () => clerk.auth(),
  currentUser: () => clerk.currentUser(),
  clerkClient: vi.fn(),
  clerkMiddleware: vi.fn(),
}));

test('useAuthUser maps a Clerk user and nulls missing fields', () => {
  clerk.useUser.mockReturnValue({
    isLoaded: true,
    user: {
      id: 'user_1',
      primaryEmailAddress: { emailAddress: 'ada@example.com' },
      firstName: 'Ada',
      lastName: null,
      imageUrl: undefined,
    },
  });

  expect(useAuthUser()).toEqual({
    user: {
      id: 'user_1',
      email: 'ada@example.com',
      firstName: 'Ada',
      lastName: null,
      imageUrl: null,
    },
    isLoaded: true,
  });

  clerk.useUser.mockReturnValue({
    isLoaded: true,
    user: {
      id: 'user_2',
      primaryEmailAddress: null,
      firstName: null,
      lastName: null,
      imageUrl: null,
    },
  });

  expect(useAuthUser()).toEqual({
    user: {
      id: 'user_2',
      email: null,
      firstName: null,
      lastName: null,
      imageUrl: null,
    },
    isLoaded: true,
  });
});

test('useAuthUser stays empty while Clerk is loading', () => {
  clerk.useUser.mockReturnValue({ isLoaded: false, user: null });

  expect(useAuthUser()).toEqual({ user: null, isLoaded: false });
});

test('signed-out useGetToken resolves null without calling Clerk', async () => {
  clerk.getToken.mockReset();
  clerk.useAuth.mockReturnValue({
    isSignedIn: false,
    getToken: clerk.getToken,
  });

  await expect(useGetToken()()).resolves.toBeNull();
  expect(clerk.getToken).not.toHaveBeenCalled();
});

test('getAuthUser returns null without a session', async () => {
  clerk.auth.mockResolvedValue({ userId: null });

  await expect(getAuthUser()).resolves.toBeNull();
});
