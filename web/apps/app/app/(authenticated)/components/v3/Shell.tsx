'use client';

import { ConnectRichApiProvider } from '@/components/v3/ConnectRichApiContext';
import { useWorkspace } from '@/hooks/useWorkspace';
import { takeFlashToast } from '@/lib/flashToast';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { CREDITS_POLL_MS } from '@/billing/components/CreditsPill';
import { useGetCreditsQuery } from '@/store/api/creditsApi';
import { toast } from '@repo/design-system/components/ui/sonner';
import { cn } from '@repo/design-system/lib/utils';
import { usePathname } from 'next/navigation';
import { useEffect, useState, type ReactNode } from 'react';
import { ConnectRichApiBanner } from './ConnectRichApiBanner';
import { Sidebar } from './Sidebar';
import { Topbar } from './Topbar';
import { UpdateBanner } from './UpdateBanner';
import { UsageMeter } from '@/billing/components/UsageMeter';

const SIDEBAR_WIDTH = 224;
const RAIL_WIDTH = 48;
const NARROW_QUERY = '(max-width: 640px)';

// --sidebar in globals.css is a colour. Widths stay on the shell.
const SHELL_STYLE = `
.v3-shell{display:grid;grid-template-columns:${SIDEBAR_WIDTH}px minmax(0,1fr);width:100%;max-width:100%;height:100vh;height:100dvh;min-height:0;overflow:hidden;transition:grid-template-columns 200ms ease}
@media (prefers-reduced-motion: reduce){.v3-shell{transition:none}}
.v3-shell.rail{grid-template-columns:${RAIL_WIDTH}px minmax(0,1fr)}
.v3-side{min-width:0}
.v3-main{min-width:0;min-height:0;overflow:hidden}
.v3-shell.rail .v3-label{display:none}
.v3-shell.rail .v3-meter{display:none}
@media ${NARROW_QUERY}{
  .v3-shell{grid-template-columns:${RAIL_WIDTH}px minmax(0,1fr)}
  .v3-shell .v3-label{display:none}
  .v3-shell .v3-meter{display:none}
}
`;

function insideWorkbook(pathname: string): boolean {
  return /^\/workbooks\/[^/]+/.test(pathname);
}

function useNarrow(): boolean {
  // Server and the first client render stay wide. The effect applies the rail.
  const [rail, setRail] = useState(false);
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') {
      return;
    }
    const media = window.matchMedia(NARROW_QUERY);
    const apply = () => setRail(media.matches);
    apply();
    if (typeof media.addEventListener !== 'function') {
      return;
    }
    media.addEventListener('change', apply);
    return () => media.removeEventListener('change', apply);
  }, []);
  return rail;
}

export function Shell({ children }: { children: ReactNode }) {
  const narrow = useNarrow();
  const pathname = usePathname() ?? '';
  // null = default (rail inside a workbook). The toggle sets an explicit choice for the session.
  const [open, setOpen] = useState<boolean | null>(null);
  const collapsed = open === null ? insideWorkbook(pathname) : !open;
  const rail = narrow || collapsed;
  const { currentWorkspace } = useWorkspace();
  const workspaceId = currentWorkspace?.id ?? '';
  // Show a toast that a page stored before a full reload, such as "You joined X".
  useEffect(() => {
    const message = takeFlashToast();
    if (message) {
      toast(message);
    }
  }, []);
  // [ collapses or expands the sidebar, unless the user is typing.
  useEffect(() => {
    if (narrow) {
      return;
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== '[' || e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented) {
        return;
      }
      const t = e.target as HTMLElement | null;
      if (t?.closest?.('input, textarea, select, [contenteditable="true"], .ag-cell, [role="textbox"], [role="combobox"]')) {
        return;
      }
      e.preventDefault();
      setOpen(collapsed);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [narrow, collapsed]);
  const billing = useBillingEnabled();
  const credits = useGetCreditsQuery(workspaceId, {
    skip: workspaceId === '' || !billing,
    pollingInterval: CREDITS_POLL_MS,
    skipPollingIfUnfocused: true,
  });
  const data =
    credits.data && !credits.isError && !credits.isLoading ? credits.data : null;
  // Runs spend credits. Actions (push, webhooks, schedules, API) have no meter here.
  const meter =
    !rail && billing ? (
      <UsageMeter
        total={data ? data.totalCredits : null}
        left={data ? data.availableCredits : null}
      />
    ) : null;

  return (
    <>
      <style id="v3-shell-style">{SHELL_STYLE}</style>
      <ConnectRichApiProvider>
        <div
          className={cn('v3-shell', rail && 'rail')}
          data-sidebar-width={rail ? RAIL_WIDTH : SIDEBAR_WIDTH}
        >
          <Sidebar
            pathname={pathname}
            rail={rail}
            meter={meter}
            onToggle={narrow ? undefined : () => setOpen(collapsed)}
          />
          <div className="v3-main flex min-h-0 min-w-0 flex-col bg-background">
            <Topbar />
            <ConnectRichApiBanner />
            <UpdateBanner />
            {children}
          </div>
        </div>
      </ConnectRichApiProvider>
    </>
  );
}
