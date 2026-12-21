"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { useRouter, usePathname } from "next/navigation";
import { useSelector } from "react-redux";
import { SignOutButton, useAuth } from "@repo/auth/client";
import { safeReturnUrl } from "@repo/auth/local/sameOriginPath";
import { PlusCircle, LogOut } from "lucide-react";
import { Button } from "@repo/design-system/components/ui/button";
import Image from 'next/image';
import BdayLoader from "./BdayLoader";
import {
  selectCurrentUser,
  selectIsAuthenticated,
  selectUserWorkspaces,
  selectAvailableWorkspaces,
  selectUserLoading,
} from "../../../store/selectors";
import TexAuLoader from "./TexAuLoader";
import { useV3 } from "@/providers/V3Provider";
import { useCapabilities } from "@/providers/CapabilitiesProvider";
import { authProvider } from "@/lib/edition";
import { withRetry } from "@/lib/ensureAccount";
import { ownWorkspaceHref } from "@/lib/ownWorkspace";
import { createApiClient } from "@/services/apiClient";

type AuthGuardProps = {
  readonly children: ReactNode;
};

/**
 * Loading screen with TexAuLoader component
 */
const AuthLoadingScreen = () => (
  <div className='fixed inset-0 flex items-center justify-center bg-background'>
    <div className='flex flex-col items-center'>
      <TexAuLoader size={100} />
    </div>
  </div>
);

/**
 * Unified Auth Guard - Single routing decision point
 *
 * Priority Order:
 * 1. No workspace + no available workspaces → v2: show error + sign out.
 *    v3: /select-workspace with an invite waiting, else /create-workspace
 * 2. Workspace Selection: No workspace + has available workspaces → /select-workspace
 *    (/create-workspace stays open: making an own workspace is a valid answer)
 * 3. Onboarding: Has workspace + not onboarded → /onboarding
 *
 * Shows logo + spinner until routing decision is made.
 * 
 * IMPORTANT: All hooks are called unconditionally to maintain consistent hook counts
 * and prevent "Rendered more hooks than during the previous render" error
 */
export const AuthGuard = ({ children }: AuthGuardProps) => {
  const router = useRouter();
  const pathname = usePathname();
  const v3 = useV3();
  const { getToken } = useAuth();

  // User state
  const currentUser = useSelector(selectCurrentUser);
  const isAuthenticated = useSelector(selectIsAuthenticated);
  const isLoading = useSelector(selectUserLoading);
  const { emailEnabled } = useCapabilities();
  // Local sign-in with email set up: nothing works until the address is verified (the backend enforces it too).
  const mustVerify =
    authProvider() === "local" && emailEnabled && currentUser?.emailVerified === false;

  // Workspace state
  const workspaces = useSelector(selectUserWorkspaces);
  const availableWorkspaces = useSelector(selectAvailableWorkspaces);

  // Prevent duplicate redirects
  const redirectInProgressRef = useRef(false);

  // Computed values
  const hasWorkspaces = workspaces.length > 0;
  const hasAvailableWorkspaces = availableWorkspaces.length > 0;

  // Pages that bypass certain checks
  const isOnSelectWorkspacePage = pathname === "/select-workspace";
  const isOnCreateWorkspacePage = pathname === "/create-workspace" || pathname.startsWith("/create-workspace/");
  const noWorkspaceAtAll =
    !hasWorkspaces && !hasAvailableWorkspaces && !isOnSelectWorkspacePage && !isOnCreateWorkspacePage;
  const mustSelectWorkspace =
    !hasWorkspaces && hasAvailableWorkspaces && !isOnSelectWorkspacePage && !isOnCreateWorkspacePage;

  useEffect(() => {
    // Don't redirect while loading or if redirect already in progress
    if (!isAuthenticated || !currentUser || isLoading || redirectInProgressRef.current) {
      return;
    }

    // PRIORITY 0: Unverified email
    if (mustVerify) {
      redirectInProgressRef.current = true;
      const { pathname, search, hash } = window.location;
      const requestedPath = pathname === "/landing"
        ? new URLSearchParams(search).get("next")
        : pathname + search + hash;
      const next = safeReturnUrl(requestedPath);
      router.replace(next ? `/verify-email?next=${encodeURIComponent(next)}` : "/verify-email");
      return;
    }

    // PRIORITY 1: No workspace + no available workspaces. v2 shows the recovery screen.
    if (v3 && noWorkspaceAtAll) {
      redirectInProgressRef.current = true;
      if (authProvider() === "local") {
        router.push("/create-workspace");
        return;
      }
      // /users/me makes no workspace while an invite waits, and it does not say so.
      let live = true;
      withRetry(async (signal) =>
        createApiClient((await getToken()) ?? "").get<{ data?: unknown[] }>("/users/invites", { signal })
      )
        .then(
          (response) => (response.data.data ?? []).length > 0,
          // Choose a workspace loads the invites again and also offers a new workspace.
          () => true
        )
        .then((invited) => {
          if (live) {
            router.push(invited ? "/select-workspace" : ownWorkspaceHref(0));
          }
        });
      return () => {
        live = false;
        redirectInProgressRef.current = false;
      };
    }

    // PRIORITY 2: Workspace Selection
    // User has no workspace but has available workspaces to join/create
    if (mustSelectWorkspace) {
      redirectInProgressRef.current = true;

      // Store available workspaces for select-workspace page
      try {
        sessionStorage.setItem("pendingWorkspaces", JSON.stringify(availableWorkspaces));
        if (availableWorkspaces[0]?.orgId) {
          sessionStorage.setItem("pendingOrgId", availableWorkspaces[0].orgId);
        }
      } catch (e) {
        console.error("Failed to store workspaces in sessionStorage:", e);
      }

      router.push("/select-workspace");
      return;
    }

    // biome-ignore lint/correctness/useExhaustiveDependencies: getToken changes on each token refresh
  }, [
    isAuthenticated,
    currentUser,
    isLoading,
    mustSelectWorkspace,
    availableWorkspaces,
    router,
    v3,
    noWorkspaceAtAll,
    mustVerify,
  ]);

  // Reset redirect flag when pathname changes (redirect completed)
  useEffect(() => {
    redirectInProgressRef.current = false;
  }, [pathname]);

  // Determine what content to render AFTER all hooks have been called
  // This ensures consistent hook counts across all renders
  let content: ReactNode;

  // STATE 1: Loading - show logo + spinner
  if (!currentUser || !isAuthenticated || isLoading || mustVerify) {
    content = <AuthLoadingScreen />;
  }
  // STATE 2a: v3 with no workspace at all - spinner while redirecting to /create-workspace
  else if (v3 && noWorkspaceAtAll) {
    content = <AuthLoadingScreen />;
  }
  // STATE 2: No workspace AND no available workspaces - show recovery screen
  else if (noWorkspaceAtAll) {
    content = (
      <div className='fixed inset-0 flex items-center justify-center bg-background'>
        <div className='flex flex-col items-center gap-6 max-w-md text-center px-4'>
          <Image
            src="/texau_v3_logo.png"
            alt="TexAu Logo"
            width={140}
            height={35}
            priority
            className="object-contain"
          />
          <div className='space-y-2'>
            <h1 className='text-2xl font-semibold text-foreground'>No Workspace Available</h1>
            <p className='text-muted-foreground'>
              You don&apos;t have access to any workspace. Create a new workspace to get started, or
              sign out and try with a different account.
            </p>
          </div>
          <div className='flex flex-col gap-3 w-full'>
            <Button
              variant='default'
              size='lg'
              className='w-full gap-2'
              onClick={() => router.push("/create-workspace")}
            >
              <PlusCircle className='h-5 w-5' />
              Create a Workspace
            </Button>
            <SignOutButton redirectUrl='/sign-in'>
              <Button variant='outline' size='lg' className='w-full gap-2'>
                <LogOut className='h-5 w-5' />
                Sign Out
              </Button>
            </SignOutButton>
          </div>
        </div>
      </div>
    );
  }
  // STATE 3: Needs workspace selection - show logo + spinner while redirecting
  else if (mustSelectWorkspace) {
    content = <AuthLoadingScreen />;
  }
  // STATE 4: All good - render children (About You modal handled inside dashboard)
  else {
    content = children;
  }

  // Single return statement with consistent structure
  return <>{content}</>;
};
