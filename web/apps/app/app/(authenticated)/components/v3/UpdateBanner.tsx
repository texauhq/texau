'use client';

import { useUpdateStatus } from '@/hooks/useUpdateStatus';
import {
  bareVersion,
  releaseLinks,
  UPDATE_DISMISSED_KEY,
  type UpdateStatus,
  updateMessage,
} from '@/lib/updates';
import { useState } from 'react';

function readDismissed(): string | null {
  try {
    return window.localStorage.getItem(UPDATE_DISMISSED_KEY);
  } catch {
    return null;
  }
}

function writeDismissed(version: string) {
  try {
    window.localStorage.setItem(UPDATE_DISMISSED_KEY, version);
  } catch {
    // Storage can be blocked; the banner then returns on the next load.
  }
}

// The message and its two links. Also used on the server setup page.
export function UpdateNotice({ status }: { readonly status: UpdateStatus }) {
  const links = releaseLinks(status.releaseUrl);
  return (
    <>
      <p className="min-w-0 wrap-anywhere">{updateMessage(status)}</p>
      {links ? (
        <span className="flex min-w-0 flex-wrap items-baseline gap-x-4 gap-y-1">
          <a className="font-medium underline" href={links.notes} rel="noopener noreferrer" target="_blank">
            Release notes
          </a>
          <a className="font-medium underline" href={links.upgrade} rel="noopener noreferrer" target="_blank">
            How to upgrade
          </a>
        </span>
      ) : (
        <span className="wrap-anywhere">See Upgrading in docs/public/self-hosting.md.</span>
      )}
    </>
  );
}

export function UpdateBanner() {
  const { status } = useUpdateStatus();
  // Read lazily: localStorage does not exist during server render.
  const [dismissed, setDismissed] = useState<string | null | undefined>(
    undefined
  );

  if (!status?.updateAvailable) {
    return null;
  }
  const latest = bareVersion(status.latest);
  const stored = dismissed === undefined ? readDismissed() : dismissed;
  if (!status.security && stored === latest) {
    return null;
  }

  return (
    <div
      className={`flex shrink-0 flex-wrap items-baseline gap-x-4 gap-y-1 border-b px-6 py-2 text-foreground text-sm max-sm:px-4 ${
        status.security ? 'border-warning bg-warning/10' : 'border-border bg-muted'
      }`}
      // biome-ignore lint/a11y/useSemanticElements: the update bar must expose role="status"
      role="status"
    >
      <UpdateNotice status={status} />
      {status.security ? null : (
        <button
          className="ml-auto shrink-0 font-medium underline"
          onClick={() => {
            writeDismissed(latest);
            setDismissed(latest);
          }}
          type="button"
        >
          Dismiss
        </button>
      )}
    </div>
  );
}
