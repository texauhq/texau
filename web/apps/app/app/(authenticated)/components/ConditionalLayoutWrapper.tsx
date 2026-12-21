'use client';

import { SidebarProvider } from '@repo/design-system/components/ui/sidebar';
import { usePathname } from 'next/navigation';
import type { ReactNode } from 'react';
import { ConnectRichApiProvider } from '@/components/v3/ConnectRichApiContext';
import { useWorkspace } from '@/hooks/useWorkspace';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { useV3 } from '@/providers/V3Provider';
import { useGlobalBillingData } from '@/store/hooks/useGlobalBillingData';
import { shouldSkipLayout } from '../config/layoutConfig';
import { ConditionalWorkspaceHeader } from './ConditionalWorkspaceHeader';
import { CreditsBanner } from '@/billing/components/CreditsBanner';
import { HeaderProvider } from './HeaderContext';
import { InvitationNotificationWrapper } from './InvitationNotificationWrapper';
import { NotificationSSEProvider } from './NotificationSSEContext';
import { NotificationFeedProvider } from './notifications/NotificationFeedProvider';
import { GlobalSidebar } from './sidebar';
import { Shell } from './v3/Shell';
import { UpdateBanner } from './v3/UpdateBanner';

type ConditionalLayoutWrapperProperties = {
  readonly children: ReactNode;
};

function GlobalBillingData() {
  useGlobalBillingData();
  return null;
}

/**
 * Wrapper component that conditionally renders sidebar and header
 * based on the current route pathname
 *
 * IMPORTANT: Always renders providers to maintain consistent hook counts
 * and prevent "Rendered more hooks than during the previous render" error
 */
export const ConditionalLayoutWrapper = ({
  children,
}: ConditionalLayoutWrapperProperties) => {
  const pathname = usePathname();
  const { currentWorkspace } = useWorkspace();
  const billing = useBillingEnabled();
  const v3 = useV3();
  // v3 setup screens use the full-page auth frame, not the app shell.
  const skipLayout =
    shouldSkipLayout(pathname || '') ||
    (v3 && (pathname || '').startsWith('/create-workspace'));

  // The hook builds a billing client. Mount it only when billing is on, so an
  // oss page does not send the session token to the billing URL.
  const billingData = billing ? <GlobalBillingData /> : null;

  // Always render providers to maintain consistent hook calls across all renders
  // Only conditionally render the layout UI inside to avoid React hooks violations
  return (
    <HeaderProvider>
      {billingData}
      <SidebarProvider defaultOpen>
        {skipLayout ? (
          // Render children directly without layout
          <main id="main-content" tabIndex={-1} className="w-full flex-1">
            {children}
          </main>
        ) : (
          <NotificationSSEProvider>
            <NotificationFeedProvider>
              {v3 ? (
                <Shell>
                  <main
                    id="main-content"
                    className="flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
                  >
                    {children}
                    <InvitationNotificationWrapper />
                  </main>
                </Shell>
              ) : (
                // Shell provides this for v3; legacy workbook pages need it for the in-place key dialog.
                <ConnectRichApiProvider>
                  <GlobalSidebar>
                    <main
                      id="main-content"
                      className="md:m-0 flex h-screen flex-col overflow-hidden"
                    >
                      <ConditionalWorkspaceHeader />
                      <UpdateBanner />
                      {currentWorkspace?.id && billing && (
                        <CreditsBanner workspaceId={currentWorkspace.id} />
                      )}
                      {children}
                      <InvitationNotificationWrapper />
                    </main>
                  </GlobalSidebar>
                </ConnectRichApiProvider>
              )}
            </NotificationFeedProvider>
          </NotificationSSEProvider>
        )}
      </SidebarProvider>
    </HeaderProvider>
  );
};
