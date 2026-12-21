import { env } from '@/env';
import { getCapabilities } from '@/lib/capabilities.server';
import { isHosted } from '@/lib/edition';
import { apiPrefetchOrigin } from '@/lib/publicUrls';
import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { V3Provider } from '@/providers/V3Provider';
import './styles.css';
import { DesignSystemProvider } from '@repo/design-system';
import { fonts } from '@repo/design-system/lib/fonts';
import { Toolbar } from '@repo/feature-flags/components/toolbar';
import type { Metadata, Viewport } from 'next';
import { cookies } from 'next/headers';
import type { ReactNode } from 'react';
import { TexauConsoleBranding } from './components/TexauConsoleBranding';

export const metadata: Metadata = {
  title: {
    template: '%s | TexAu',
    default: 'TexAu - The Managed-GTM Platform',
  },
  description:
    'TexAu is the leading GTM platform for agencies and growth teams. Automate lead generation, data enrichment, and outbound campaigns with our powerful spreadsheet-like interface.',
  keywords: [
    'lead generation',
    'data enrichment',
    'automation',
    'GTM platform',
    'sales automation',
    'prospecting',
  ],
  authors: [{ name: 'TexAu' }],
  creator: 'TexAu',
  publisher: 'TexAu',
  robots: {
    index: true,
    follow: true,
  },
  openGraph: {
    type: 'website',
    locale: 'en_US',
    siteName: 'TexAu',
    title: 'TexAu - The Managed-GTM Platform',
    description:
      'Automate lead generation, data enrichment, and outbound campaigns with TexAu.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'TexAu - The Managed-GTM Platform',
    description:
      'Automate lead generation, data enrichment, and outbound campaigns with TexAu.',
  },
};

export const viewport: Viewport = {
  width: 'device-width',
  initialScale: 1,
  maximumScale: 5,
  themeColor: 'white',
};

type RootLayoutProperties = {
  readonly children: ReactNode;
};

const legalUrl = (path: string | undefined) =>
  path && env.NEXT_PUBLIC_WEB_URL
    ? new URL(path, env.NEXT_PUBLIC_WEB_URL).toString()
    : undefined;

const RootLayout = async ({ children }: RootLayoutProperties) => {
  const cookieStore = await cookies();
  const v3 = isV3({
    flag: cookieStore.get(V3_COOKIE)?.value,
    force: cookieStore.get(V3_FORCE_COOKIE)?.value,
  });
  const { capabilities, source } = await getCapabilities();
  const htmlClassName = v3 ? `${fonts} v3` : fonts;
  const hosted = isHosted();
  const apiOrigin = apiPrefetchOrigin(
    process.env.NEXT_PUBLIC_API_URL,
    process.env.NEXT_PUBLIC_APP_URL
  );

  return (
    <html
      lang="en"
      className={htmlClassName}
      suppressHydrationWarning
    >
      <head>
        {/* Preconnect to critical third-party origins for performance.
            Compare the public env directly so the oss build can drop the
            Clerk URL. isHosted() is not constant-folded across modules. */}
        {process.env.NEXT_PUBLIC_TEXAU_EDITION === "oss" ? null : (
          <link rel="preconnect" href="https://clerk.com" />
        )}
        {apiOrigin ? <link rel="dns-prefetch" href={apiOrigin} /> : null}
        {hosted ? (
          <link rel="dns-prefetch" href="https://www.googletagmanager.com" />
        ) : null}
      </head>
      <body>
        <TexauConsoleBranding />
        {/* Skip to main content link for keyboard accessibility */}
        <a
          href="#main-content"
          className="sr-only focus:not-sr-only focus:absolute focus:top-4 focus:left-4 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-primary-foreground focus:outline-none focus:ring-2 focus:ring-ring"
        >
          Skip to main content
        </a>
        <DesignSystemProvider
          privacyUrl={legalUrl(env.NEXT_PUBLIC_PRIVACY_PATH)}
          termsUrl={legalUrl(env.NEXT_PUBLIC_TERMS_PATH)}
          helpUrl={legalUrl(env.NEXT_PUBLIC_HELP_PATH)}
          v3={v3}
          // Removed theme props and logic
        >
          <CapabilitiesProvider initial={capabilities} source={source}>
            <V3Provider initial={v3}>{children}</V3Provider>
          </CapabilitiesProvider>
        </DesignSystemProvider>
        <Toolbar />
      </body>
    </html>
  );
};

export default RootLayout;
