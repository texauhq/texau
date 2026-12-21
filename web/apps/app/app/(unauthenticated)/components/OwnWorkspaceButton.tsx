'use client';

import { isHosted } from '@/lib/edition';
import { withRetry } from '@/lib/ensureAccount';
import { hasOnlyUntouchedWorkspace, ownWorkspaceHref } from '@/lib/ownWorkspace';
import { createApiClient } from '@/services/apiClient';
import type { UserResponse } from '@/store/types';
import { useAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { useRouter } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';

/**
 * For the invite pages, which do not know the user's workspaces. It asks on click, so the right
 * form opens. Self-host and signed-out visitors do not see it.
 */
export function OwnWorkspaceButton() {
  const router = useRouter();
  const { isSignedIn, getToken } = useAuth();
  const [busy, setBusy] = useState(false);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  if (!isSignedIn || !isHosted()) {
    return null;
  }

  async function find(): Promise<string> {
    try {
      const me = await withRetry(async (signal) =>
        createApiClient((await getToken()) ?? '').get<UserResponse>(
          '/users/me',
          { signal }
        )
      );
      const user = me.data.data;
      // The automatic workspace is theirs to name. A second one would have no credits.
      return ownWorkspaceHref(
        hasOnlyUntouchedWorkspace(user) ? 0 : (user.Workspace?.length ?? 0)
      );
    } catch (error) {
      // No account yet, so no workspace either. The create screen sets up both.
      return (error as { message?: string } | null)?.message ===
        'User not found'
        ? ownWorkspaceHref(0)
        : '/select-workspace';
    }
  }

  return (
    <Button
      type="button"
      variant="outline"
      disabled={busy}
      aria-busy={busy}
      onClick={async () => {
        setBusy(true);
        const href = await find();
        if (mounted.current) {
          router.push(href);
        }
      }}
    >
      Create your own workspace
    </Button>
  );
}
