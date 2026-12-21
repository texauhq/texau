'use client';

import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';

// auth.js decline dialog, shared by select-workspace and the invite page.
export function DeclineInviteDialog({
  workspace,
  open,
  busy,
  onCancel,
  onConfirm,
}: {
  workspace: string;
  open: boolean;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return (
    <Dialog open={open} onOpenChange={(next) => (next ? null : onCancel())}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Decline the invite to {workspace}?</DialogTitle>
          <DialogDescription>
            The link stops working for you. To join later, someone there has to
            invite you again.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button type="button" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            onClick={onConfirm}
            disabled={busy}
            aria-busy={busy}
          >
            {busy ? 'Declining' : 'Decline invite'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
