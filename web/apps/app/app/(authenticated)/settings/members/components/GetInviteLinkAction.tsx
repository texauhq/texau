'use client';

import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { useMembersApi } from '@/services/membersApi';
import { toast } from '@repo/design-system/components/ui/sonner';
import { LinkIcon } from 'lucide-react';
import { ActionButton } from './ActionButton';

function statusOf(error: unknown): number | undefined {
  const status = (error as { status?: unknown } | null)?.status;
  return typeof status === 'number' ? status : undefined;
}

/**
 * Only the local auth provider issues invite links; with Clerk the action does
 * not render.
 *
 * Row action for a pending invite. Asks the server for a fresh link, which
 * retires the earlier ones. When the invite is gone or already answered it
 * says so and asks the list to refresh.
 */
export function GetInviteLinkAction({
  inviteId,
  onLink,
  onUnavailable,
}: {
  inviteId: string;
  onLink: (link: string) => void;
  onUnavailable: () => void;
}) {
  const { getInviteLink } = useMembersApi();
  const { auth } = useCapabilities();

  const handleClick = async () => {
    try {
      const { inviteLink } = await getInviteLink(inviteId);
      onLink(inviteLink);
    } catch (error) {
      const status = statusOf(error);
      if (status === 404) {
        toast.error('This invitation no longer exists.');
        onUnavailable();
      } else if (status === 409) {
        toast.error('This invitation was already answered, so it has no link.');
        onUnavailable();
      } else {
        toast.error('Could not get the invite link. Try again.');
      }
    }
  };

  if (auth.provider !== 'local') {
    return null;
  }

  return (
    <ActionButton label="Get invite link" onClick={() => void handleClick()}>
      <LinkIcon className="h-4 w-4 text-muted-foreground" />
    </ActionButton>
  );
}
