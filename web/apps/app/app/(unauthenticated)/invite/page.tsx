'use client';

import { authProvider } from '@/lib/edition';

import { useV3 } from '@/providers/V3Provider';
import { useAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@repo/design-system/components/ui/card';
import { useRouter, useSearchParams } from 'next/navigation';
import { Suspense, useEffect } from 'react';
import { InviteLanding } from './components/InviteLanding';
import { InviteV3 } from './v3/InviteV3';

const InvitePageContent = () => {
  const { isLoaded, isSignedIn } = useAuth();
  const router = useRouter();
  const searchParams = useSearchParams();

  const sender = searchParams.get('sender');
  const workspace = searchParams.get('workspace');
  const inviteId = searchParams.get('inviteId');
  // Without an id, Choose a workspace lists every open invite.
  const acceptUrl = inviteId
    ? `/invite/accept?inviteId=${encodeURIComponent(inviteId)}`
    : '/select-workspace';

  useEffect(() => {
    if (isLoaded && isSignedIn) {
      router.replace(acceptUrl);
    }
  }, [isLoaded, isSignedIn, acceptUrl, router]);

  // Show loading state while checking auth
  if (!isLoaded) {
    return (
      <div className="flex items-center justify-center min-h-screen">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
      </div>
    );
  }

  // If authenticated, the useEffect will redirect, but show loading in the meantime
  if (isSignedIn) {
    return (
      <div className="flex items-center justify-center min-h-screen">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
      </div>
    );
  }

  // If no sender or workspace params, show error
  if (!sender || !workspace) {
    return (
      <div className="flex items-center justify-center min-h-screen p-4">
        <Card className="w-full max-w-md">
          <CardHeader className="text-center">
            <CardTitle className="text-2xl font-semibold mb-2">Invalid Invite Link</CardTitle>
            <CardDescription>
              This invite link is missing required information. Please check the link and try again.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Button onClick={() => router.push('/sign-in')} className="w-full">
              Go to Sign In
            </Button>
          </CardContent>
        </Card>
      </div>
    );
  }

  // Show C1 landing page for unauthenticated users
  return <InviteLanding sender={sender} workspace={workspace} redirectUrl={acceptUrl} />;
};

const InvitePage = () => {
  const v3 = useV3();
  return (
    <Suspense
      fallback={
        <div className="flex items-center justify-center min-h-screen">
          <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
        </div>
      }
    >
      {v3 || authProvider() === 'local' ? <InviteV3 /> : <InvitePageContent />}
    </Suspense>
  );
};

export default InvitePage;
