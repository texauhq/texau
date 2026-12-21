'use client';

import { AccountFailureBanner } from '../../components/AccountFailureBanner';
import { AuthFrame, Banner } from '../../components/AuthFrame';
import { OwnWorkspaceButton } from '../../components/OwnWorkspaceButton';
import { DeclineInviteDialog } from '../../components/DeclineInviteDialog';
import { isHosted } from '@/lib/edition';
import { type AccountFailure, ensureAccount } from '@/lib/ensureAccount';
import { shortDate } from '@/lib/when';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { createApiClient } from '@/services/apiClient';
import {
  acceptInvite,
  getInviteByToken,
  type InvitedMembersResponse,
  type InviteLookup,
} from '@/services/membersApi';
import { setWorkspaceInStorage } from '@/utils/workspace';
import { useAuth, useAuthClient, useUser } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { toast } from '@repo/design-system/components/ui/sonner';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { useEffect, useState } from 'react';

type Lookup =
  | { state: 'loading' }
  | { state: 'missing' }
  | { state: 'error' }
  | { state: 'ready'; invite: InviteLookup };

const ROLE_TEXT: Record<InviteLookup['role'], string> = {
  member:
    'Member. You can build and run tables. You cannot manage keys or members.',
  admin: 'Admin. You can build and run tables, and manage keys and members.',
};

const initials = (name: string) =>
  name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase())
    .join('');

function Avatar({ name }: { name: string }) {
  return (
    <span
      aria-hidden="true"
      className="grid size-10 place-items-center rounded-full bg-muted font-medium text-sm"
    >
      {initials(name)}
    </span>
  );
}

// auth.js /invite (solo frame). Accept routes to /invite/accept, decline to /invite/decline.
export function InviteV3() {
  const searchParams = useSearchParams();
  const router = useRouter();
  // Email links carry ?inviteId; the lookup takes the invite id as the token.
  const token = searchParams.get('token') ?? searchParams.get('inviteId');
  // No Redux store on unauthenticated routes, so no useApiClient here.
  const { isLoaded, isSignedIn, getToken } = useAuth();
  const { user } = useUser();
  const { signOut } = useAuthClient();
  const { allowSignup } = useCapabilities();
  const [lookup, setLookup] = useState<Lookup>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [busy, setBusy] = useState<'accept' | 'decline' | null>(null);
  const [acceptFailed, setAcceptFailed] = useState(false);
  const [declineFailed, setDeclineFailed] = useState(false);
  const [emailMismatch, setEmailMismatch] = useState(false);
  const [full, setFull] = useState(false);
  const [accountFailure, setAccountFailure] = useState<{
    reason: AccountFailure;
    action: 'accept' | 'decline';
  } | null>(null);
  const [confirming, setConfirming] = useState(false);

  useEffect(() => {
    if (!token || !isLoaded) {
      return;
    }
    let live = true;
    setLookup({ state: 'loading' });
    getToken()
      .then((session) => getInviteByToken(token, session))
      .then(
        (invite) => {
          if (live) {
            setLookup(
              invite ? { state: 'ready', invite } : { state: 'missing' }
            );
          }
        },
        () => {
          if (live) {
            setLookup({ state: 'error' });
          }
        }
      );
    return () => {
      live = false;
    };
    // biome-ignore lint/correctness/useExhaustiveDependencies: attempt re-runs the lookup
  }, [token, isLoaded, attempt]);

  const recovery = (
    <div className="flex flex-wrap items-center gap-3">
      <Button asChild>
        {isSignedIn ? (
          <Link href="/select-workspace">Go to your workspaces</Link>
        ) : (
          <Link href="/sign-in">Sign in</Link>
        )}
      </Button>
      <OwnWorkspaceButton />
      {!isSignedIn && allowSignup ? (
        <Link className="text-sm underline" href="/sign-up">
          Create an account without this invitation
        </Link>
      ) : null}
    </div>
  );

  if (!token || lookup.state === 'missing') {
    return (
      <AuthFrame
        title="This invite link is not valid"
        sub="Check the link in the email, or ask the person who invited you to send a new one."
        solo
      >
        {recovery}
      </AuthFrame>
    );
  }

  if (!isLoaded || lookup.state === 'loading') {
    return (
      <AuthFrame title="Loading the invite" solo>
        <div aria-busy="true" className="flex flex-col gap-3">
          <Skeleton className="size-10 rounded-full" />
          <Skeleton className="h-4 w-3/4" />
          <Skeleton className="h-4 w-1/2" />
        </div>
      </AuthFrame>
    );
  }

  if (lookup.state === 'error') {
    return (
      <AuthFrame title="Invite" solo>
        <Banner
          title="The invite did not load"
          action={
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => setAttempt((count) => count + 1)}
            >
              Try again
            </Button>
          }
        >
          The server did not answer. Nothing was accepted or declined.
        </Banner>
      </AuthFrame>
    );
  }

  const invite = lookup.invite;
  const ws = invite.workspaceName;
  const from = invite.inviter;
  const role = invite.role === 'admin' ? 'Admin' : 'Member';
  const back = `/invite?token=${encodeURIComponent(token)}`;
  const signIn = `/sign-in?redirect_url=${encodeURIComponent(back)}`;
  const home = isSignedIn ? (
    <Link href="/select-workspace">Go to your workspaces</Link>
  ) : (
    <Link href={signIn}>
      Sign in
    </Link>
  );

  if (invite.status === 'expired') {
    return (
      <AuthFrame
        top={<Avatar name={ws} />}
        title="This invite expired"
        sub={`The invite to ${ws} ran out on ${shortDate(invite.expiresAt)}. Invites last 7 days. Ask ${from} for a new one.`}
        solo
      >
        {recovery}
      </AuthFrame>
    );
  }

  if (invite.status === 'accepted') {
    const workspaceId = invite.workspaceId;
    return (
      <AuthFrame
        top={<Avatar name={ws} />}
        title={`You already joined ${ws}`}
        sub="Nothing more to do here."
        solo
      >
        <div className="flex">
          {isSignedIn && workspaceId ? (
            <Button
              type="button"
              onClick={() => {
                setWorkspaceInStorage(workspaceId);
                router.push('/workbooks');
              }}
            >
              Open {ws}
            </Button>
          ) : (
            <Button asChild>{home}</Button>
          )}
        </div>
      </AuthFrame>
    );
  }

  if (invite.status === 'declined') {
    return (
      <AuthFrame
        top={<Avatar name={ws} />}
        title="You declined this invite"
        sub={`You declined the invite to ${ws}. To join later, ask ${from} to invite you again.`}
        solo
      >
        {recovery}
      </AuthFrame>
    );
  }

  if (!isSignedIn) {
    return (
      <AuthFrame
        top={<Avatar name={ws} />}
        title={`Join ${ws}`}
        sub={`${from} invited you as ${role}.`}
        solo
      >
        <p className="text-sm">
          {allowSignup
            ? 'Sign in or make an account with the email the invite went to. You come back here after.'
            : 'Sign in with the email the invite went to. You come back here after.'}
        </p>
        <div className="flex">
          <Button asChild variant="outline">
            <Link href={signIn}>
              Sign in
            </Link>
          </Button>
          {allowSignup ? (
            <Button asChild className="ml-auto">
              <Link href={`/sign-up?redirect_url=${encodeURIComponent(back)}`}>
                Create account
              </Link>
            </Button>
          ) : null}
        </div>
      </AuthFrame>
    );
  }

  // The token is the invite id; the lookup does not always send the workspace id.
  async function target(action: 'accept' | 'decline') {
    // A person who signed up from this link has no backend account yet.
    const account = await ensureAccount(getToken, {
      firstName: user?.firstName,
      lastName: user?.lastName,
    });
    if (!account.ok) {
      setAccountFailure({ reason: account.reason, action });
      return null;
    }
    const api = createApiClient((await getToken()) ?? '');
    const workspaceId =
      invite.workspaceId ??
      (await api.get<InvitedMembersResponse>('/users/invites')).data.data.find(
        (item) => item.id === invite.token
      )?.workspaceId;
    if (!workspaceId) {
      throw new Error('invite not in the pending list');
    }
    return { api, workspaceId };
  }

  function handleError(error: unknown, action: 'accept' | 'decline') {
    const code = error && typeof error === 'object' && 'code' in error ? error.code : undefined;
    if (code === 'EMAIL_MISMATCH') {
      setEmailMismatch(true);
    } else if (code === 'INVITE_EXPIRED') {
      setLookup({ state: 'ready', invite: { ...invite, status: 'expired' } });
    } else if (code === 'INVITE_ALREADY_USED') {
      setLookup({ state: 'ready', invite: { ...invite, status: 'accepted' } });
    } else if (code === 'MEMBER_LIMIT_REACHED' && isHosted()) {
      setFull(true);
    } else if (action === 'accept') {
      setAcceptFailed(true);
    } else {
      setDeclineFailed(true);
    }
    stopAnswer();
  }

  function startAnswer(action: 'accept' | 'decline') {
    setBusy(action);
    setAccountFailure(null);
    setAcceptFailed(false);
    setDeclineFailed(false);
    setFull(false);
  }

  function stopAnswer() {
    setConfirming(false);
    setBusy(null);
  }

  async function accept() {
    startAnswer('accept');
    try {
      const found = await target('accept');
      if (!found) {
        stopAnswer();
        return;
      }
      const { api, workspaceId } = found;
      await acceptInvite(api, workspaceId, invite.token);
      setWorkspaceInStorage(workspaceId);
      router.push(`/invite/accept?token=${encodeURIComponent(invite.token)}`);
    } catch (error) {
      handleError(error, 'accept');
    }
  }

  async function decline() {
    startAnswer('decline');
    try {
      const found = await target('decline');
      if (!found) {
        stopAnswer();
        return;
      }
      const { api, workspaceId } = found;
      const response = await api.post<{ ok: true; undoToken: string | null }>(
        `/workspaces/${workspaceId}/invites/${invite.token}/decline`
      );
      const undoToken = response.data.undoToken;
      // A null token means the decline worked but Undo is not available.
      toast(`Declined the ${ws} invite`, {
        action: undoToken
          ? {
              label: 'Undo',
              onClick: () => {
                api
                  .post('/invites/undo', { undoToken })
                  .then(() => router.push(back))
                  .catch(() =>
                    toast('Could not undo. The invite stays declined.')
                  );
              },
            }
          : undefined,
      });
      router.push(`/invite/decline?token=${encodeURIComponent(invite.token)}`);
    } catch (error) {
      handleError(error, 'decline');
    }
  }

  return (
    <AuthFrame
      top={<Avatar name={ws} />}
      title={`Join ${ws}`}
      sub={`${from} invited you as ${role}.`}
      solo
    >
      {emailMismatch ? (
        <Banner
          title="Sign in with the account that received this invitation."
          action={
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => void signOut({ redirectUrl: signIn }).catch(() => {
                toast.error('Could not sign out. Try again.');
              })}
            >
              Switch account
            </Button>
          }
        />
      ) : null}
      {emailMismatch ? (
        <div className="flex">
          <OwnWorkspaceButton />
        </div>
      ) : null}
      {accountFailure ? (
        <AccountFailureBanner
          reason={accountFailure.reason}
          onRetry={() =>
            void (accountFailure.action === 'accept' ? accept() : decline())
          }
        />
      ) : null}
      {full ? (
        <Banner title={`${ws} is full`} action={<OwnWorkspaceButton />}>
          Ask {from} to free a seat, or create your own workspace.
        </Banner>
      ) : null}
      {!emailMismatch && acceptFailed ? (
        <Banner title="You did not join yet">
          The server did not answer while adding you. The invite is still valid.
        </Banner>
      ) : null}
      {!emailMismatch && declineFailed ? (
        <Banner title={`Could not decline the ${ws} invite`}>
          The server did not answer. The invite is still open.
        </Banner>
      ) : null}
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
        <dt className="text-muted-foreground">Workspace</dt>
        <dd>
          {ws},{' '}
          {invite.memberCount === 1
            ? '1 member'
            : `${invite.memberCount} members`}
        </dd>
        <dt className="text-muted-foreground">Your role</dt>
        <dd>{ROLE_TEXT[invite.role]}</dd>
        {!emailMismatch && user?.primaryEmailAddress ? (
          <>
            <dt className="text-muted-foreground">Signed in as</dt>
            <dd>{user.primaryEmailAddress.emailAddress}</dd>
          </>
        ) : null}
        <dt className="text-muted-foreground">Expires</dt>
        <dd>{shortDate(invite.expiresAt)}</dd>
      </dl>
      <p className="text-muted-foreground text-xs">
        Runs in this workspace use its keys, not yours.
      </p>
      <div className="flex">
        <Button
          type="button"
          variant="ghost"
          disabled={busy !== null || emailMismatch}
          onClick={() => setConfirming(true)}
        >
          Decline
        </Button>
        <Button
          type="button"
          className="ml-auto"
          disabled={busy !== null || emailMismatch}
          aria-busy={busy === 'accept'}
          onClick={accept}
        >
          {busy === 'accept'
            ? 'Joining'
            : acceptFailed
              ? 'Try again'
              : 'Accept and open'}
        </Button>
      </div>
      <DeclineInviteDialog
        workspace={ws}
        open={confirming}
        busy={busy === 'decline'}
        onCancel={() => setConfirming(false)}
        onConfirm={decline}
      />
    </AuthFrame>
  );
}
