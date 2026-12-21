'use client';

import { authProvider } from '@/lib/edition';

import { env } from '@/env';
import { useAuth, useUser } from '@repo/auth/client';
import { TexAuLogo } from '@repo/design-system/components/ui/TexAuLogo';
import { Alert, AlertDescription } from '@repo/design-system/components/ui/alert';
import { Button } from '@repo/design-system/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Loader2, CheckCircle2 } from 'lucide-react';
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

const InviteDeclinePageContent = () => {
  const { isLoaded, isSignedIn, getToken } = useAuth();
  const { user } = useUser();
  const router = useRouter();
  const searchParams = useSearchParams();

  const inviteIdParam = searchParams.get('inviteId');

  const [loading, setLoading] = useState(true);
  const [declining, setDeclining] = useState(false);
  const [declined, setDeclined] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [accountFailure, setAccountFailure] = useState<AccountFailure | null>(null);
  const [inviteData, setInviteData] = useState<InviteData | null>(null);

  const fetchInviteData = useCallback(async () => {
    if (!isLoaded || !isSignedIn || !inviteIdParam) return;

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
      if (!token) throw new Error('No authentication token available');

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
      const invites = invitesData.data || [];

      const matched = invites.find((invite: any) => invite.id === inviteIdParam);

      if (!matched) {
        setError('Invitation not found. It may have expired, already been accepted, or already been declined.');
        setLoading(false);
        return;
      }

      setInviteData({
        inviteId: matched.id,
        workspaceId: matched.workspaceId,
        workspaceName: matched.workspace?.name || 'Unknown Workspace',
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
  }, [isLoaded, isSignedIn, inviteIdParam, user, getToken]);

  useEffect(() => {
    if (isLoaded && isSignedIn && inviteIdParam) {
      fetchInviteData();
    } else if (isLoaded && !isSignedIn) {
      router.push(`/sign-in`);
    }
  }, [isLoaded, isSignedIn, inviteIdParam, router, fetchInviteData]);

  const handleDecline = async () => {
    if (!inviteData) return;

    try {
      setDeclining(true);
      setError(null);

      const token = await getToken();
      if (!token) throw new Error('No authentication token available');

      const response = await fetch(
        `${env.NEXT_PUBLIC_API_URL}/workspaces/${inviteData.workspaceId}/invites/${inviteData.inviteId}/decline`,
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
        throw new Error(errorData.message || `Failed to decline invite: ${response.statusText}`);
      }

      setDeclined(true);
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to decline invitation';

      if (errorMessage.includes('expired')) {
        setError('This invitation has expired.');
      } else if (errorMessage.includes('already')) {
        setError('This invitation has already been processed.');
      } else {
        setError(errorMessage);
      }
    } finally {
      setDeclining(false);
    }
  };

  if (!isLoaded || (!isSignedIn && isLoaded)) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-primary" />
      </div>
    );
  }

  if (loading && inviteIdParam) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <div className="space-y-4 text-center">
          <Loader2 className="mx-auto h-8 w-8 animate-spin text-primary" />
          <p className="text-muted-foreground text-sm">Loading invitation details...</p>
        </div>
      </div>
    );
  }

  if (!inviteIdParam) {
    return (
      <div className="flex min-h-screen items-center justify-center p-4">
        <Card className="w-full max-w-md">
          <CardHeader>
            <CardTitle>Invalid Link</CardTitle>
          </CardHeader>
          <CardContent>
            <Alert variant="destructive">
              <AlertDescription>This decline link is missing the invitation ID.</AlertDescription>
            </Alert>
            <Button onClick={() => router.push('/')} className="mt-4 w-full">
              Go to Workbooks
            </Button>
          </CardContent>
        </Card>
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
      <div className="flex min-h-screen items-center justify-center p-4">
        <Card className="w-full max-w-md">
          <CardHeader>
            <CardTitle>Error</CardTitle>
          </CardHeader>
          <CardContent>
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
            <Button onClick={() => router.push('/')} className="mt-4 w-full">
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

  if (!inviteData) return null;

  if (declined) {
    return (
      <div className="mx-auto flex max-w-xl items-center justify-center rounded-xl border border-border bg-card p-4">
        <div className="w-full max-w-md space-y-8">
          <div className="mt-4 flex justify-center">
            <TexAuLogo size="md" className="mx-auto" />
          </div>

          <div className="space-y-4 text-center">
            <CheckCircle2 className="mx-auto h-12 w-12 text-success" />
            <h1 className="font-bold text-2xl text-foreground">Invitation Declined</h1>
            <p className="text-muted-foreground text-sm">
              You have declined the invitation to join <span className="font-medium text-foreground">{inviteData.workspaceName}</span>.
            </p>
          </div>

          <Button onClick={() => router.push('/')} className="w-full font-medium">
            Go to Workbooks
          </Button>
          <Button
            variant="outline"
            onClick={() => router.push('/select-workspace')}
            className="w-full font-medium"
          >
            Create your own workspace
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="mx-auto flex max-w-xl items-center justify-center rounded-xl border border-border bg-card p-4">
      <div className="w-full max-w-md space-y-8">
        <div className="mt-4 flex justify-center">
          <TexAuLogo size="md" className="mx-auto" />
        </div>

        <h1 className="text-center font-bold text-3xl text-foreground">
          Decline Invitation?
        </h1>

        <div className="space-y-5 rounded-lg border border-border bg-card p-6">
          <div className="space-y-2 text-center">
            <p className="text-muted-foreground text-sm">
              <span className="font-medium text-foreground">{inviteData.senderName}</span> invited you to join
            </p>
            <h2 className="font-semibold text-primary text-xl">
              {inviteData.workspaceName}
            </h2>
            <p className="text-muted-foreground text-xs capitalize">
              as {inviteData.role.toLowerCase()}
            </p>
          </div>
        </div>

        {error && (
          <Alert variant="destructive" className="text-sm">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}

        <div className="flex gap-3">
          <Button
            variant="outline"
            onClick={() => router.push('/')}
            disabled={declining}
            className="flex-1 border-border"
          >
            Cancel
          </Button>
          <Button
            onClick={handleDecline}
            disabled={declining}
            variant="destructive"
            className="flex-1 font-medium"
          >
            {declining ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Declining...
              </>
            ) : (
              'Decline Invitation'
            )}
          </Button>
        </div>
      </div>
    </div>
  );
};

const InviteDeclinePage = () => {
  const v3 = useV3();
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center">
          <div className="space-y-4 text-center">
            <Loader2 className="mx-auto h-8 w-8 animate-spin text-primary" />
            <p className="text-muted-foreground text-sm">Loading invitation details...</p>
          </div>
        </div>
      }
    >
      {v3 || authProvider() === 'local' ? <InviteResultV3 kind="decline" /> : <InviteDeclinePageContent />}
    </Suspense>
  );
};

export default InviteDeclinePage;
