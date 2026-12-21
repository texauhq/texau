'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { useRouter, useSearchParams } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';
import { useSelector } from 'react-redux';
import { landing } from '@/lib/landing';
import { safeNext } from '@/lib/safeNext';
import { Banner } from '../../(unauthenticated)/components/AuthFrame';
import { useMembersApi } from '@/services/membersApi';
import { selectUserWorkspaces } from '@/store/selectors';
import TexAuLoader from '../components/TexAuLoader';

// Sign-in sends v3 users here. AuthGuard has loaded the user before this renders.
export default function LandingPage() {
  const router = useRouter();
  const next = useSearchParams().get('next');
  const workspaces = useSelector(selectUserWorkspaces).length;
  const { getUserPendingInvites, isAuthReady } = useMembersApi();
  const sent = useRef(false);
  const [failed, setFailed] = useState(false);

  function checkInvites() {
    setFailed(false);
    getUserPendingInvites()
      .then(({ data }) =>
        router.replace(
          landing({ workspaces, pendingInvites: data.length, next })
        )
      )
      .catch(() => setFailed(true));
  }

  useEffect(() => {
    if (!isAuthReady || sent.current) {
      return;
    }
    sent.current = true;
    const destination = safeNext(next, '');
    if (destination) {
      router.replace(destination);
      return;
    }
    checkInvites();
  }, [isAuthReady, next, router, checkInvites]);

  return (
    <div className="fixed inset-0 flex items-center justify-center bg-background">
      {failed ? (
        <div className="flex w-full max-w-sm flex-col gap-4 px-4">
          <Banner title="Could not load your invitations">
            Try again to check for workspace invitations.
          </Banner>
          <Button autoFocus onClick={checkInvites}>
            Try again
          </Button>
        </div>
      ) : (
        <TexAuLoader size={100} />
      )}
    </div>
  );
}
