'use client';

import { crmCapabilityKey } from '@/lib/crmCapability';
import { runsOnTexauCredits } from '@/lib/texauServices';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import type { IntegrationProvider } from '@/services/integrationsApi';
import { Button } from '@repo/design-system/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import { CheckCircle2, Loader2, MoreHorizontal, Trash2 } from 'lucide-react';

/** Integrations grid context for action cell renderers */
export type IntegrationsGridContext = {
    onConnect: (integration: IntegrationProvider) => void;
    onRemove?: (integration: IntegrationProvider) => void;
    onReplace?: () => void;
    onTest?: (integration: IntegrationProvider) => void;
    testingId?: string | null;
};

/** Actions cell renderer (Connect / Manage dropdown) */
export function ActionsCell({
    integration,
    context,
}: {
    integration: IntegrationProvider;
    context: IntegrationsGridContext;
}) {
    const { integrations, richApiRequired } = useCapabilities();
    // TexAu Cloud does not use this key. A saved one can only be removed.
    const unused = runsOnTexauCredits(integration.packageKey, richApiRequired);
    if (unused && !integration.isConnected) return null;
    const crm = crmCapabilityKey(integration.packageKey, integration.authConfig?.type);

    if (crm && !integrations[crm] && !integration.isConnected) {
        return (
            <div className="flex flex-col items-start gap-1">
                <Button variant="outline" size="sm" className="h-8" disabled>
                    Connect
                </Button>
                <span className="text-muted-foreground text-xs">
                    Not set up on this server. Ask your admin to follow{' '}
                    <code className="wrap-anywhere">docs/public/self-hosting-crm-oauth.md</code>.
                </span>
            </div>
        );
    }

    if (integration.isConnected) {
        const isTesting = Boolean(context.testingId && context.testingId === integration.id);
        // The saved-key test probes an API key (or a Composio account); an OAuth connection has
        // neither, so the test would always report a failure.
        const canTest =
            !unused &&
            Boolean(context.onTest && integration.connectionId) &&
            integration.authConfig?.type?.toLowerCase() !== 'oauth2';
        if (!context.onRemove && !canTest) return null;
        return (
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button variant="outline" size="sm" className="h-8" disabled={isTesting}>
                        {isTesting ? (
                            <>
                                <Loader2 className="mr-1 h-4 w-4 animate-spin" />
                                Testing
                            </>
                        ) : (
                            <>
                                Manage
                                <MoreHorizontal className="ml-1 h-4 w-4" />
                            </>
                        )}
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-44">
                    {canTest ? (
                        <DropdownMenuItem
                            onClick={() => context.onTest?.(integration)}
                            disabled={isTesting}
                            className='cursor-pointer'
                        >
                            <CheckCircle2 className='mr-2 h-4 w-4' />
                            Test connection
                        </DropdownMenuItem>
                    ) : null}
                    {context.onReplace && !unused && (
                        <DropdownMenuItem onClick={context.onReplace}>Replace</DropdownMenuItem>
                    )}
                    {context.onRemove && (
                        <DropdownMenuItem
                            onClick={() => context.onRemove?.(integration)}
                            className='cursor-pointer text-destructive focus:bg-destructive/10 focus:text-destructive'
                        >
                            <Trash2 className='mr-2 h-4 w-4' />
                            {context.onReplace || unused ? 'Remove' : 'Disconnect'}
                        </DropdownMenuItem>
                    )}
                </DropdownMenuContent>
            </DropdownMenu>
        );
    }

    return (
        <Button
            variant="outline"
            size="sm"
            className="h-8"
            onClick={() => context.onConnect(integration)}
        >
            Connect
        </Button>
    );
}
