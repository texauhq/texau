'use client';

import {
  type AgentToken,
  errorMessage,
  useAgentTokensApi,
} from '@/services/agentTokensApi';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { useState } from 'react';

type RevokeTokenDialogProps = {
  token: AgentToken;
  // Set when an admin revokes someone else's token.
  ownerName?: string;
  onClose: () => void;
  onRevoked: (id: string) => void;
};

export function RevokeTokenDialog({
  token,
  ownerName,
  onClose,
  onRevoked,
}: RevokeTokenDialogProps) {
  const { revoke } = useAgentTokensApi();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);

  async function confirm() {
    setBusy(true);
    setFailure(null);
    try {
      await revoke(token.id);
    } catch (error) {
      setFailure(errorMessage(error, 'The server did not answer. Try again.'));
      setBusy(false);
      return;
    }
    onRevoked(token.id);
    onClose();
  }

  return (
    <Dialog open onOpenChange={(next) => (next ? null : onClose())}>
      <DialogContent outsideClose>
        <DialogHeader>
          <DialogTitle>Revoke {token.name}?</DialogTitle>
          <DialogDescription>
            {ownerName ? `This token belongs to ${ownerName}. ` : ''}
            Anything using {token.tokenPrefix}... stops working at once. This
            cannot be undone.
          </DialogDescription>
        </DialogHeader>
        {failure ? (
          <div
            role="alert"
            className="rounded-[var(--radius)] border border-destructive bg-destructive/10 px-4 py-3 text-sm"
          >
            <strong className="font-medium">The token was not revoked.</strong>{' '}
            {failure}
          </div>
        ) : null}
        <DialogFooter>
          <Button type="button" variant="ghost" onClick={onClose} autoFocus>
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={busy}
            aria-busy={busy}
            onClick={confirm}
          >
            {busy ? 'Revoking' : 'Revoke token'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
