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
import { Label } from '@repo/design-system/components/ui/label';
import { Check, Copy } from 'lucide-react';
import { useId, useState } from 'react';
import { McpSetupGuide } from './McpSetupGuide';

type TokenRevealDialogProps = {
  name: string;
  // The plaintext token. It lives in the parent's component state only and is
  // dropped when this dialog closes.
  token: string;
  onClose: () => void;
};

type CopyState = 'idle' | 'copied' | 'failed';

async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Nothing is logged: the error could carry the text.
  }
  return false;
}

// The token sits in a read-only input: Sentry and PostHog session replays mask
// every input, and the data attributes and ph-no-capture class keep it out of
// replays, autocapture and click breadcrumbs as well.
export function TokenRevealDialog({
  name,
  token,
  onClose,
}: TokenRevealDialogProps) {
  const ids = useId();
  const [copy, setCopy] = useState<CopyState>('idle');

  async function onCopy() {
    setCopy((await writeClipboard(token)) ? 'copied' : 'failed');
  }

  return (
    <Dialog open onOpenChange={(next) => (next ? null : onClose())}>
      {/* Escape and the close button work; a stray click outside does not
          throw the token away. */}
      <DialogContent
        outsideClose
        onPointerDownOutside={(event) => event.preventDefault()}
        className="ph-no-capture max-h-[min(85dvh,var(--dialog-available-height))] overflow-y-auto"
        data-sentry-block
      >
        <DialogHeader>
          <DialogTitle>Copy your token now</DialogTitle>
          <DialogDescription>
            This is the only time TexAu shows the token for {name}. TexAu keeps
            only a hash of it, so it cannot be shown again. If you lose it,
            revoke it and create a new one.
          </DialogDescription>
        </DialogHeader>

        <div className="flex flex-col gap-1.5">
          <Label htmlFor={`${ids}-token`}>Token</Label>
          <div className="flex gap-2">
            <input
              id={`${ids}-token`}
              readOnly
              value={token}
              autoComplete="off"
              spellCheck={false}
              data-sentry-mask
              data-ph-mask
              className="ph-no-capture h-9 w-full min-w-0 rounded-md border border-input bg-muted px-3 font-mono text-xs"
              onFocus={(event) => event.currentTarget.select()}
            />
            <Button type="button" variant="outline" onClick={onCopy}>
              {copy === 'copied' ? (
                <Check aria-hidden="true" className="size-4" />
              ) : (
                <Copy aria-hidden="true" className="size-4" />
              )}
              Copy token
            </Button>
          </div>
          <output aria-live="polite" className="block min-h-4 text-xs">
            {copy === 'copied' ? 'Token copied to the clipboard.' : null}
            {copy === 'failed'
              ? 'Could not copy. Select the token and copy it by hand.'
              : null}
          </output>
        </div>

        <p className="text-muted-foreground text-sm">
          Send it in the Authorization header as Bearer followed by the token.
          Anyone who has it can act as you in this workspace with the
          permissions you chose, until it expires or you revoke it.
        </p>

        <McpSetupGuide title="Use it with texau-mcp" />

        <DialogFooter>
          <Button type="button" onClick={onClose}>
            I have copied it
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
