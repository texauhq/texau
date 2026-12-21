'use client';

import type { InviteLookup } from '@/services/membersApi';
import { getInviteByToken } from '@/services/membersApi';
import { setWorkspaceInStorage } from '@/utils/workspace';
import { useAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { useEffect, useState } from 'react';
import { AuthFrame } from '../../components/AuthFrame';
import { OwnWorkspaceButton } from '../../components/OwnWorkspaceButton';

const initials = (name: string) =>
  name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]?.toUpperCase())
    .join('');

// The page after an invite was answered (auth.js /invite/accept, /invite/decline).
// Names come from ?workspace&sender, or from the invite lookup when there is a ?token.
export function InviteResultV3({ kind }: { kind: 'accept' | 'decline' }) {
  const params = useSearchParams();
  const router = useRouter();
  const { isSignedIn, getToken } = useAuth();
  // Email decline links carry ?inviteId; the lookup takes the invite id as the token.
  const token = params.get('token') ?? params.get('inviteId');
  const [invite, setInvite] = useState<InviteLookup | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    // This page claims a join or a decline only from a looked-up status.
    // Anything else goes to the invite page, which confirms the answer or shows the error.
    if (!token) {
      router.replace('/invite');
      return;
    }
    let live = true;
    void (async () => {
      const found = await getInviteByToken(token, await getToken()).catch(
        () => null
      );
      if (!live) {
        return;
      }
      const answered = kind === 'accept' ? 'accepted' : 'declined';
      if (found?.status !== answered) {
        router.replace(`/invite?token=${encodeURIComponent(token)}`);
        return;
      }
      setInvite(found);
      setLoading(false);
    })();
    return () => {
      live = false;
    };
  }, [token, kind, getToken, router]);

  if (loading) {
    return (
      <AuthFrame title="Loading the invite" solo>
        <span className="sr-only">Loading</span>
      </AuthFrame>
    );
  }

  const ws =
    invite?.workspaceName || params.get('workspace') || 'the workspace';
  const from =
    invite?.inviter || params.get('sender') || 'The person who invited you';

  if (kind === 'decline') {
    return (
      <AuthFrame
        title="You declined the invite"
        sub={`${ws} no longer shows in your invites. To join later, ask ${from} to invite you again.`}
        solo
      >
        <div className="flex flex-wrap items-center gap-3">
          <Button asChild>
            {isSignedIn ? (
              <Link href="/select-workspace">Go to your workspaces</Link>
            ) : (
              <Link href="/sign-in">Sign in</Link>
            )}
          </Button>
          <OwnWorkspaceButton />
        </div>
      </AuthFrame>
    );
  }

  return (
    <AuthFrame
      title={`You joined ${ws}`}
      sub={`${from} sees you in the member list now. Runs here use the keys of ${ws}, not yours.`}
      solo
    >
      <span
        aria-hidden="true"
        className="-order-1 grid size-10 place-items-center rounded-full bg-muted font-medium text-sm"
      >
        {initials(ws)}
      </span>
      <div className="flex items-center">
        <Button asChild variant="ghost">
          <Link href="/select-workspace">Choose another workspace</Link>
        </Button>
        <Button asChild className="ml-auto">
          <a
            href="/workbooks"
            onClick={() => {
              // Open the joined workspace, not the one that was active before.
              if (invite?.workspaceId) {
                setWorkspaceInStorage(invite.workspaceId);
              }
            }}
          >
            Open {ws}
          </a>
        </Button>
      </div>
    </AuthFrame>
  );
}
