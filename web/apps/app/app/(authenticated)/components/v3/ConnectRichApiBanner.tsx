'use client';

import { useConnectRichApi } from '@/components/v3/ConnectRichApiContext';
import { useRichApiConnected } from '@/hooks/useRichApiConnected';
import { RICHAPI_REFERRAL_URL } from '@/lib/richapi';
import { Button } from '@repo/design-system/components/ui/button';
import { usePathname } from 'next/navigation';

const PROMPT =
  'Connect RichAPI to enrich rows. You can still import a CSV or add rows.';

export function ConnectRichApiBanner() {
  const pathname = usePathname() ?? '';
  const status = useRichApiConnected();
  const { openConnectRichApi } = useConnectRichApi();
  if (pathname.startsWith('/settings/') || status !== 'missing') {
    return null;
  }

  return (
    <div
      className="flex shrink-0 items-center justify-between gap-4 border-warning border-b bg-warning/10 px-6 py-2 text-foreground text-sm max-sm:flex-col max-sm:items-start max-sm:gap-1.5 max-sm:px-4"
      // biome-ignore lint/a11y/useSemanticElements: the prompt bar must expose role="status"
      role="status"
    >
      <p>{PROMPT}</p>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <a
          className="text-muted-foreground underline hover:text-foreground"
          href={RICHAPI_REFERRAL_URL}
          target="_blank"
          rel="noreferrer"
        >
          Get a RichAPI key
        </a>
        <Button
          type="button"
          variant="link"
          className="h-auto shrink-0 p-0 font-medium text-foreground underline"
          onClick={() => openConnectRichApi()}
        >
          Connect RichAPI
        </Button>
      </div>
    </div>
  );
}
