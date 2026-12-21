import { env } from '@/env';
import { isHosted } from '@/lib/edition';
import { auth, currentUser } from '@repo/auth/server';
import { NotificationsProvider } from '@repo/notifications/components/provider';
import { secure } from '@repo/security';
import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import { ReduxProvider } from '../../providers/ReduxProvider';
import { AuthGuard } from './components/AuthGuard';
import { ConditionalLayoutWrapper } from './components/ConditionalLayoutWrapper';
import { PostHogIdentifier } from './components/posthog-identifier';
import { SentryIdentifier } from './components/sentry-identifier';
import ChatwootWidget from './components/ChatwootWidget';
import { GrowthBookProvider } from '../../providers/GrowthBookProvider';
import { V3FlagSync } from './components/V3FlagSync';
import { CreditsProvider } from './providers/CreditsProvider';
import { MaintenanceGate } from './components/MaintenanceGate';


export const metadata: Metadata = {
  robots: {
    index: false, // Don't index authenticated pages
    follow: false,
  },
};

type AppLayoutProperties = {
  readonly children: ReactNode;
};

const AppLayout = async ({ children }: AppLayoutProperties) => {
  if (env.ARCJET_KEY) {
    await secure(['CATEGORY:PREVIEW']);
  }

  const user = await currentUser();
  const { redirectToSignIn } = await auth();

  if (!user) {
    return redirectToSignIn();
  }

  return (
    <ReduxProvider>
      <GrowthBookProvider>
        <V3FlagSync />
        <CreditsProvider>
          {isHosted() ? <ChatwootWidget /> : null}
          <NotificationsProvider userId={user.id}>
            <AuthGuard>
              <ConditionalLayoutWrapper>
                <MaintenanceGate>{children}</MaintenanceGate>
              </ConditionalLayoutWrapper>
            </AuthGuard>
            <SentryIdentifier />
            <PostHogIdentifier />
          </NotificationsProvider>
        </CreditsProvider>
      </GrowthBookProvider>
    </ReduxProvider>
  );
};

export default AppLayout;
