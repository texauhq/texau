'use client';

import { authProvider } from '@/lib/edition';

import { env } from '@/env';
import { useAuth, useUser } from '@repo/auth/client';
import { TexAuLogo } from '@repo/design-system/components/ui/TexAuLogo';
import { Alert, AlertDescription } from '@repo/design-system/components/ui/alert';
import { Button } from '@repo/design-system/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Loader2 } from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import { Suspense, useCallback, useEffect, useState } from 'react';
import { useV3 } from '@/providers/V3Provider';
import { InviteResultV3 } from '../components/InviteResultV3';
import { AccountFailureBanner } from '../../components/AccountFailureBanner';
import { type AccountFailure, ensureAccount } from '@/lib/ensureAccount';

interface InviteData {
  inviteId: string;
  workspaceId: string;
  workspaceName: string;
  role: string;
  senderName: string;
}

const InviteAcceptPageContent = () => {
  const { isLoaded, isSignedIn, getToken } = useAuth();
  const { user } = useUser();
  const router = useRouter();
  const searchParams = useSearchParams();

  const inviteId = searchParams.get('inviteId');

  const [loading, setLoading] = useState(true);
  const [accepting, setAccepting] = useState(false);
  const [declining, setDeclining] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [accountFailure, setAccountFailure] = useState<AccountFailure | null>(null);
  const [inviteData, setInviteData] = useState<InviteData | null>(null);

  const fetchInviteData = useCallback(async () => {
    if (!isLoaded || !isSignedIn || !inviteId) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      setAccountFailure(null);

      // A person who signed up from the invite has no backend account yet.
      const account = await ensureAccount(getToken, {
        firstName: user?.firstName,
        lastName: user?.lastName,
      });
      if (!account.ok) {
        setAccountFailure(account.reason);
        return;
      }

      const token = await getToken();
      if (!token) {
        throw new Error('No authentication token available');
      }

      // Get pending invites (vanilla fetch)
      const invitesResponse = await fetch(`${env.NEXT_PUBLIC_API_URL}/users/invites`, {
        method: 'GET',
        headers: {
          'Content-Type': 'application/json',
          'Authorization': `Bearer ${token}`,
        },
      });

      if (!invitesResponse.ok) {
        const errorData = await invitesResponse.json().catch(() => ({}));
        throw new Error(errorData.message || `Failed to get invites: ${invitesResponse.statusText}`);
      }

      const invitesData = await invitesResponse.json();
      const matched = (invitesData.data || []).find((invite: any) => invite.id === inviteId);

      if (!matched) {
        setError('Invitation not found. It may have expired, already been accepted, or been sent to another email address.');
        return;
      }

      setInviteData({
        inviteId: matched.id,
        workspaceId: matched.workspaceId,
        workspaceName: matched.workspace?.name || 'the workspace',
        role: matched.role || 'VIEWER',
        senderName: matched.inviter
          ? `${matched.inviter.firstName} ${matched.inviter.lastName}`.trim() || 'Someone'
          : 'Someone',
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load invitation details');
    } finally {
      setLoading(false);
    }
  }, [isLoaded, isSignedIn, inviteId, user, getToken]);

  useEffect(() => {
    if (!isLoaded) {
      return;
    }
    if (!inviteId) {
      // Choose a workspace lists every open invite.
      router.replace('/select-workspace');
    } else if (isSignedIn) {
      fetchInviteData();
    } else {
      const back = `/invite/accept?inviteId=${encodeURIComponent(inviteId)}`;
      router.push(`/sign-in?redirect_url=${encodeURIComponent(back)}`);
    }
  }, [isLoaded, isSignedIn, inviteId, router, fetchInviteData]);

  const handleAccept = async () => {
    if (!inviteData) {
      return;
    }

    try {
      setAccepting(true);
      setError(null);

      const token = await getToken();
      if (!token) {
        throw new Error('No authentication token available');
      }

      // Accept invitation (vanilla fetch)
      const response = await fetch(
        `${env.NEXT_PUBLIC_API_URL}/workspaces/${inviteData.workspaceId}/invites/${inviteData.inviteId}/accept`,
        {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${token}`,
          },
        }
      );

      if (!response.ok) {
        const errorData = await response.json().catch(() => ({}));
        throw new Error(errorData.message || `Failed to accept invite: ${response.statusText}`);
      }

      // Redirect to dashboard
      router.push(`/`);
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to accept invitation';

      // Provide more specific error messages
      if (errorMessage.includes('expired')) {
        setError('This invitation has expired. Please request a new invitation.');
      } else if (errorMessage.includes('already accepted')) {
        setError('This invitation has already been accepted.');
      } else if (errorMessage.includes('already a member')) {
        setError('You are already a member of this workspace.');
      } else {
        setError(errorMessage);
      }
    } finally {
      setAccepting(false);
    }
  };

  const handleDecline = async () => {
    setDeclining(true);
    // Redirect to workspace chooser
    router.push('/select-workspace');
  };

  if (!isLoaded) {
    return (
      <div className='flex min-h-screen items-center justify-center'>
        <Loader2 className="h-8 w-8 animate-spin text-primary" />
      </div>
    );
  }

  if (!isSignedIn) {
    return (
      <div className='flex min-h-screen items-center justify-center'>
        <Loader2 className="h-8 w-8 animate-spin text-primary" />
      </div>
    );
  }

  if (loading) {
    return (
      <div className='flex min-h-screen items-center justify-center'>
        <div className='space-y-4 text-center'>
          <Loader2 className='mx-auto h-8 w-8 animate-spin text-primary' />
          <p className='text-muted-foreground text-sm'>Loading invitation details...</p>
        </div>
      </div>
    );
  }

  if (accountFailure) {
    return (
      <div className='mx-auto flex min-h-screen w-full max-w-md items-center p-4'>
        <AccountFailureBanner reason={accountFailure} onRetry={fetchInviteData} />
      </div>
    );
  }

  if (error && !inviteData) {
    return (
      <div className='flex min-h-screen items-center justify-center p-4'>
        <Card className="w-full max-w-md">
          <CardHeader>
            <CardTitle>Error</CardTitle>
          </CardHeader>
          <CardContent>
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
            <Button
              onClick={() => router.push('/')}
              className="mt-4 w-full"
            >
              Go to Workbooks
            </Button>
            <Button
              variant="outline"
              onClick={() => router.push('/select-workspace')}
              className="mt-2 w-full"
            >
              Create your own workspace
            </Button>
          </CardContent>
        </Card>
      </div>
    );
  }

  if (!inviteData) {
    return null;
  }

  return (
    <div className='mx-auto flex max-w-xl items-center justify-center rounded-xl border border-border bg-card p-4'>
      <div className="w-full max-w-md space-y-8">
        {/* TexAu Logo */}
        <div className='mt-4 flex justify-center'>
          <TexAuLogo size="md" className="mx-auto" />
        </div>
        {/* Main Heading */}
        <h1 className='text-center font-bold text-3xl text-foreground'>
          Join Workspace ?
        </h1>

        {/* Invitation Information Box */}
        <div className='space-y-5 rounded-lg border border-border bg-card p-6'>
          {/* Invitation Details */}
          <div className='space-y-2 text-center'>
            <p className='text-muted-foreground text-sm'>
              <span className="font-medium text-foreground">{inviteData.senderName}</span> invited you to join
            </p>
            <h2 className='font-semibold text-primary text-xl '>
              {inviteData.workspaceName}
            </h2>
            <p className='text-muted-foreground text-xs capitalize'>
              as {inviteData.role.toLowerCase()}
            </p>
          </div>
        </div>

        {/* Error Alert */}
        {error && (
          <Alert variant="destructive" className="text-sm">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        {/* Action Buttons */}
        <div className="flex gap-3">
          <Button
            variant="outline"
            onClick={handleDecline}
            disabled={accepting || declining}
            className='flex-1 border-border'
          >
            {declining ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Redirecting...
              </>
            ) : (
              'Decline'
            )}
          </Button>
          <Button
            onClick={handleAccept}
            disabled={accepting || declining}
            className='flex-1 font-medium'
          >
            {accepting ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Accepting...
              </>
            ) : (
              'Accept & Join'
            )}
          </Button>
        </div>
      </div>
    </div>
  );
};

const InviteAcceptPage = () => {
  const v3 = useV3();
  return (
    <Suspense
      fallback={
        <div className='flex min-h-screen items-center justify-center'>
          <div className='space-y-4 text-center'>
            <Loader2 className='mx-auto h-8 w-8 animate-spin text-primary' />
            <p className='text-muted-foreground text-sm'>Loading invitation details...</p>
          </div>
        </div>
      }
    >
      {v3 || authProvider() === 'local' ? <InviteResultV3 kind="accept" /> : <InviteAcceptPageContent />}
    </Suspense>
  );
};

export default InviteAcceptPage;
