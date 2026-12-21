'use client';

import { ReactNode, useEffect, useMemo } from 'react';
import { GrowthBook, GrowthBookProvider as GBProvider } from '@growthbook/growthbook-react';
import { useUser } from '@repo/auth/client';
import { useSelector } from 'react-redux';
import {
    selectActiveWorkspaceId,
    selectActiveWorkspaceOrganizationId,
    selectCurrentUser,
} from '@/store/selectors';
import type { RootState } from '@/store/types';

interface Props {
    children: ReactNode;
}

/**
 * Client-side GrowthBook provider for authenticated area.
 * Initializes a singleton-ish GrowthBook instance for the browser tab.
 */
export function GrowthBookProvider({ children }: Props) {
    const { user: clerkUser } = useUser();
    const currentUser = useSelector((state: RootState) => selectCurrentUser(state));
    // Separate selectors: an inline object selector returns a new reference every call
    const workspaceId = useSelector(selectActiveWorkspaceId);
    const organizationId = useSelector(selectActiveWorkspaceOrganizationId);

    const { growthbook, isGrowthBookEnabled } = useMemo(() => {
        const apiHost = process.env.NEXT_PUBLIC_GROWTHBOOK_API_HOST;
        const clientKey = process.env.NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY;

        const enabled = Boolean(apiHost && clientKey);

        if (!enabled && process.env.NODE_ENV !== 'production') {
            console.warn(
                'GrowthBook disabled: NEXT_PUBLIC_GROWTHBOOK_API_HOST or NEXT_PUBLIC_GROWTHBOOK_CLIENT_KEY missing. ' +
                'Serving all-control variants with no remote feature fetch.',
            );
        }

        const instance = new GrowthBook({
            // Only pass remote config when fully enabled
            ...(enabled && {
                apiHost,
                clientKey,
                // Optional: encrypted SDK keys
                // decryptionKey: process.env.NEXT_PUBLIC_GROWTHBOOK_DECRYPTION_KEY,
            }),
            enableDevMode: process.env.NODE_ENV !== 'production',
        });

        return {
            growthbook: instance,
            isGrowthBookEnabled: enabled,
        };
    }, []);

    // Keep attributes up-to-date (user, org, etc.).
    useEffect(() => {
        growthbook.setAttributes({
            id: currentUser?.id ?? clerkUser?.id ?? undefined,
            email: currentUser?.email ?? clerkUser?.primaryEmailAddress?.emailAddress ?? undefined,
            workspaceId: workspaceId ?? undefined,
            organizationId: organizationId ?? undefined,
            // Add other segments as needed:
            // plan: currentUser?.plan,
            // role: currentUser?.role,
            // country: currentUser?.countryCode,
        });
    }, [growthbook, currentUser, clerkUser, workspaceId, organizationId]);

    // Load features once when GrowthBook is enabled and clean up on unmount.
    useEffect(() => {
        let cancelled = false;

        if (!isGrowthBookEnabled) {
            return () => {
                cancelled = true;
                growthbook.destroy();
            };
        }

        (async () => {
            try {
                await growthbook.loadFeatures();
                if (!cancelled) {
                    // Optionally: growthbook.setRenderer() or growthbook.setURL() if needed
                }
            } catch (err) {
                console.error('Failed to load GrowthBook features', err);
            }
        })();

        return () => {
            cancelled = true;
            growthbook.destroy();
        };
    }, [growthbook, isGrowthBookEnabled]);

    return <GBProvider growthbook={growthbook}>{children}</GBProvider>;
}