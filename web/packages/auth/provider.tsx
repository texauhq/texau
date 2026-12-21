'use client';

import { ClerkProvider } from '@clerk/nextjs';
import { dark } from '@clerk/themes';
import type { Theme } from '@clerk/types';
import { useTheme } from 'next-themes';
import { useState, useEffect, type ComponentProps } from 'react';
import { StableAuthProvider } from './stable-auth-provider';

type AuthProviderProperties = ComponentProps<typeof ClerkProvider> & {
  privacyUrl?: string;
  termsUrl?: string;
  helpUrl?: string;
  // Design 2.0 flag. The app reads it from the tx-v3 cookies and passes it down.
  v3?: boolean;
};

export const AuthProvider = ({
  privacyUrl,
  termsUrl,
  helpUrl,
  v3 = false,
  ...properties
}: AuthProviderProperties) => {
  const { resolvedTheme } = useTheme();
  // Track mounted state to avoid hydration mismatch with useTheme
  // useTheme returns undefined on server/first render, then actual theme after hydration
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  // Only use theme after component is mounted to prevent hydration mismatch
  const isDark = mounted && resolvedTheme === 'dark';
  const baseTheme = isDark ? dark : undefined;

  const variables: Theme['variables'] = {
    fontFamily: 'var(--font-sans)',
    fontFamilyButtons: 'var(--font-sans)',
    fontWeight: {
      bold: 'var(--font-weight-bold)',
      normal: 'var(--font-weight-normal)',
      medium: 'var(--font-weight-medium)',
    },
    colorPrimary: 'var(--primary)',
    ...(v3 ? { colorText: 'var(--foreground)' } : {}),
    colorPrimaryForeground: 'var(--primary-foreground)',
    colorBackground: 'var(--background)',
    colorForeground: 'var(--foreground)',
    colorMuted: 'var(--muted)',
    colorMutedForeground: 'var(--muted-foreground)',
    colorInput: 'var(--background)',
    colorInputForeground: 'var(--foreground)',
    colorNeutral: 'var(--foreground)',
    colorDanger: 'var(--destructive)',
    borderRadius: v3 ? 'var(--radius)' : 'var(--radius-md)',
  };

  const elements: Theme['elements'] = {
    dividerLine: 'bg-border',
    socialButtonsIconButton: 'bg-card',
    navbarButton: 'text-foreground',
    organizationSwitcherTrigger__open: 'bg-background',
    organizationPreviewMainIdentifier: 'text-foreground',
    organizationSwitcherTriggerIcon: 'text-muted-foreground',
    organizationPreview__organizationSwitcherTrigger: 'gap-2',
    organizationPreviewAvatarContainer: 'shrink-0',
    card: 'shadow-none',
    formButtonPrimary:
      'bg-primary hover:bg-primary/90 text-primary-foreground text-sm normal-case shadow-none',
    formFieldInput: 'border-border focus:ring-1 focus:ring-primary',
    badge: 'bg-muted text-muted-foreground',
    profileSectionPrimaryButton: 'text-primary hover:text-primary/90',
  };

  const layout: Theme['layout'] = {
    privacyPageUrl: privacyUrl,
    termsPageUrl: termsUrl,
    helpPageUrl: helpUrl,
  };

  return (
    <ClerkProvider
      afterSignOutUrl="/sign-in"
      {...properties}
      appearance={{ layout, baseTheme, elements, variables }}
    >
      <StableAuthProvider>{properties.children}</StableAuthProvider>
    </ClerkProvider>
  );
};
