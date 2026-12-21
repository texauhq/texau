'use client';

import { AssetIcon } from '@/components/AssetIcon';
import {
    type IntegrationProvider,
    isOAuthFlowAuthType,
    OAUTH_TAB,
    submitOAuthStart,
    useIntegrationsApi,
} from '@/services/integrationsApi';
import { selectActiveWorkspace } from '@/store/selectors';
import { env } from '@/env';
import { useStableAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import { cn } from '@repo/design-system/lib/utils';
import { CheckCircle2, Loader2, X, XIcon } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useSelector } from 'react-redux';
import { TexAuLogo } from '@repo/design-system/components/ui/TexAuLogo';

/**
 * Props for the IntegrationConnectPanel component
 */
interface IntegrationConnectPanelProps {
    /** Whether the panel is open */
    isOpen: boolean;
    /** Function to call when the panel should be closed */
    onClose: () => void;
    /** The integration being connected/managed */
    integration: IntegrationProvider | null;
    /** The mode of the panel - 'connect' or 'manage' */
    mode: 'connect' | 'manage';
    /** Function to call when the integration is successfully connected */
    onSuccess?: () => void;
}

/**
 * Form data structure for the integration connection form
 */
interface ConnectFormData {
    [key: string]: string;
}

/**
 * Test result structure for connection testing
 */
interface TestResult {
    success: boolean;
    message: string;
}

/**
 * Integration logo with a fallback initial when there's no icon (or it fails to load)
 */
function IntegrationIcon({
    integration,
    boxClassName,
    fallbackClassName,
    imgClassName = 'h-full w-full object-contain',
}: {
    integration: IntegrationProvider;
    boxClassName: string;
    fallbackClassName: string;
    imgClassName?: string;
}) {
    return (
        <div className={boxClassName}>
            <AssetIcon
                src={integration.iconUrl}
                alt={integration.displayName}
                className={imgClassName}
                fallback={
                    <div className={fallbackClassName}>
                        {integration.displayName?.charAt(0) || '?'}
                    </div>
                }
            />
        </div>
    );
}

/**
 * Side panel for connecting or managing integrations
 *
 * This component provides a form for users to configure and connect integrations,
 * test connections, and manage existing integrations. It supports both 'connect'
 * mode for new integrations and 'manage' mode for existing ones.
 *
 * @param props - The component props
 * @returns JSX element representing the integration connect side panel
 */
export const IntegrationConnectPanel: React.FC<IntegrationConnectPanelProps> = ({
    isOpen,
    onClose,
    integration,
    mode,
    onSuccess
}) => {
    const [connectFormData, setConnectFormData] = useState<ConnectFormData>({});
    const [isTestingConnection, setIsTestingConnection] = useState(false);
    const [testResult, setTestResult] = useState<TestResult | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [showSuccessAnimation, setShowSuccessAnimation] = useState(false);
    const [isConnectingOAuth, setIsConnectingOAuth] = useState(false);

    // Get active workspace from Redux
    const activeWorkspace = useSelector(selectActiveWorkspace);
    const { addApiKey, testIntegration, initiateOauth, isAuthReady } = useIntegrationsApi();
    const { getToken } = useStableAuth();

    // BroadcastChannel for OAuth status communication
    const broadcastChannelRef = useRef<BroadcastChannel | null>(null);

    // Keeps the last integration mounted so a close from the parent (success path
    // nulls the prop) still has a title while the sheet plays out.
    const lastIntegrationRef = useRef<IntegrationProvider | null>(integration);
    if (integration) {
        lastIntegrationRef.current = integration;
    }
    const displayIntegration = integration ?? lastIntegrationRef.current;

    /**
     * Check if the integration uses OAuth2 or Composio Connect Link authentication
     */
    const isOAuth2 = isOAuthFlowAuthType(displayIntegration?.authConfig?.type);

    /**
     * Whether every required API key field currently has a value, used to
     * gate the submit button instead of relying on a required-field marker
     */
    const areRequiredFieldsFilled = (displayIntegration?.authConfig?.fields ?? []).every(
        (field) => !field.required || Boolean(connectFormData[field.name]?.trim())
    );

    /**
     * Handle OAuth2 connection by calling initiateOauth API and redirecting to OAuth provider
     */
    const handleOAuth2Connect = useCallback(async () => {
        if (!integration || !isAuthReady || !activeWorkspace) {
            setError('OAuth2 configuration is incomplete');
            return;
        }

        let oauthTab: Window | null = null;
        try {
            setIsConnectingOAuth(true);
            setError(null);

            // Open the tab now, inside the click, so the popup blocker allows it.
            oauthTab = window.open('', OAUTH_TAB);

            const result = await initiateOauth({
                packageId: integration.id
            });
            const token = await getToken();
            if (!token) {
                throw new Error('You are signed out. Sign in and try again.');
            }
            submitOAuthStart(env.NEXT_PUBLIC_API_URL ?? '', result.state, token);
        } catch (err: any) {
            oauthTab?.close();
            console.error('Failed to initiate OAuth:', err);
            setError(err.message || 'Failed to initiate OAuth connection');
            setIsConnectingOAuth(false);
        }
    }, [integration, isAuthReady, activeWorkspace, initiateOauth, getToken]);

    /**
     * Reset form state when panel is closed
     */
    const handleClose = useCallback(() => {
        setConnectFormData({});
        setTestResult(null);
        setError(null);
        setIsSubmitting(false);
        setIsTestingConnection(false);
        setShowSuccessAnimation(false);
        setIsConnectingOAuth(false);

        // Clean up BroadcastChannel
        if (broadcastChannelRef.current) {
            broadcastChannelRef.current.close();
            broadcastChannelRef.current = null;
        }

        onClose();
    }, [onClose]);

    /**
     * Set up BroadcastChannel listener for OAuth status messages
     */
    useEffect(() => {
        if (!isOpen || !isOAuth2) return;

        // Create BroadcastChannel for OAuth status communication
        const channel = new BroadcastChannel('oauth-status');
        broadcastChannelRef.current = channel;

        const handleMessage = (event: MessageEvent) => {
            if (event.data === 'success') {
                // Show success animation
                setShowSuccessAnimation(true);

                // Close panel and call onSuccess after animation
                setTimeout(() => {
                    // Clean up before closing
                    if (broadcastChannelRef.current) {
                        broadcastChannelRef.current.close();
                        broadcastChannelRef.current = null;
                    }
                    setConnectFormData({});
                    setTestResult(null);
                    setError(null);
                    setIsSubmitting(false);
                    setIsTestingConnection(false);
                    setShowSuccessAnimation(false);
                    onClose();
                    onSuccess?.();
                }, 2000);
            } else if (event.data === 'access_denied') {
                setIsConnectingOAuth(false);
                setError('Authorization was declined. You can try connecting again.');
            } else if (event.data === 'error') {
                setIsConnectingOAuth(false);
                // Show error message
                setError('Failed to connect integration. Please try again.');
            }
        };

        channel.addEventListener('message', handleMessage);

        // Cleanup on unmount or when panel closes
        return () => {
            channel.removeEventListener('message', handleMessage);
            channel.close();
            broadcastChannelRef.current = null;
        };
    }, [isOpen, isOAuth2, onClose, onSuccess]);

    /**
     * Handle form submission for connecting the integration
     */
    const handleConnectFormSubmit = useCallback(async (e: React.FormEvent) => {
        e.preventDefault();

        if (!integration || !isAuthReady) return;

        try {
            setIsSubmitting(true);
            setError(null);

            // Validate required fields
            if (integration.authConfig?.fields) {
                const missingFields = integration.authConfig.fields
                    .filter(field => field.required && !connectFormData[field.name])
                    .map(field => field.label);

                if (missingFields.length > 0) {
                    setError(missingFields.length === 1
                        ? `Please fill in the required field: ${missingFields[0]}`
                        : `Please fill in the required fields: ${missingFields.join(', ')}`);
                    return;
                }
            }

            // Prepare credentials from form data
            const credentials: Record<string, string> = {};

            // Map form data to credentials based on auth config fields
            if (integration.authConfig?.fields) {
                for (const field of integration.authConfig.fields) {
                    const value = connectFormData[field.name];
                    if (value) {
                        // Map to api_key if field name suggests it's an API key
                        // Otherwise keep the original field name
                        if (field.name.toLowerCase().includes('api') && field.name.toLowerCase().includes('key')) {
                            credentials.api_key = value;
                        } else {
                            credentials[field.name] = value;
                        }
                    }
                }
            }

            // Ensure api_key exists in credentials (use first credential value if not found)
            if (!credentials.api_key && Object.keys(credentials).length > 0) {
                const firstKey = Object.keys(credentials)[0];
                credentials.api_key = credentials[firstKey];
            }

            // Validate that we have at least one credential
            if (Object.keys(credentials).length === 0) {
                setError('Please provide API credentials');
                return;
            }

            // Ensure api_key is present (required by API)
            // If api_key doesn't exist, use the first credential value
            const apiKeyValue = credentials.api_key || Object.values(credentials)[0] || '';
            if (!apiKeyValue) {
                setError('Please provide API credentials');
                return;
            }

            const apiKeyCredentials: { api_key: string;[key: string]: string } = {
                api_key: apiKeyValue,
                ...credentials
            };

            // Call the addApiKey API
            const result = await addApiKey({
                packageId: integration.id,
                credentials: apiKeyCredentials,
                keyName: 'test'
            });

            if (result.message) {
                // Show success animation before closing
                setShowSuccessAnimation(true);
                setIsSubmitting(false);

                // Close panel after animation (2 seconds)
                setTimeout(() => {
                    handleClose();
                    onSuccess?.();
                }, 2000);
            } else {
                setError('Failed to connect integration');
            }

        } catch (err: any) {
            console.error('Failed to connect integration:', err);
            setError(err.message || 'Failed to connect integration');
        } finally {
            setIsSubmitting(false);
        }
    }, [integration, connectFormData, isAuthReady, addApiKey, handleClose, onSuccess]);

    /**
     * Test the integration connection with current form data
     */
    const handleTestConnection = useCallback(async () => {
        if (!integration || !isAuthReady) {
            setTestResult({ success: false, message: 'No integration selected or authentication not ready' });
            return;
        }

        try {
            setIsTestingConnection(true);
            setTestResult(null);

            // Validate required fields for testing
            if (integration.authConfig?.fields) {
                const missingFields = integration.authConfig.fields
                    .filter(field => field.required && !connectFormData[field.name])
                    .map(field => field.label);

                if (missingFields.length > 0) {
                    setTestResult({
                        success: false,
                        message: `Please fill in the following required fields: ${missingFields.join(', ')}`
                    });
                    return;
                }
            }

            // Prepare credentials from form data
            const credentials: Record<string, string> = {};

            // Map form data to credentials based on auth config fields
            if (integration.authConfig?.fields) {
                for (const field of integration.authConfig.fields) {
                    const value = connectFormData[field.name];
                    if (value) {
                        credentials[field.name] = value;
                    }
                }
            }

            const data = {
                workspaceId: activeWorkspace?.id || '',
                integrationCatalogId: integration.packageKey || integration.id,
                credentials: credentials
            };

            const result = await testIntegration(data);
            setTestResult({ success: result.success, message: result.message });

        } catch (err: any) {
            console.error('Failed to test connection:', err);
            setTestResult({ success: false, message: err.message || 'Failed to test connection' });
        } finally {
            setIsTestingConnection(false);
        }
    }, [integration, connectFormData, isAuthReady, testIntegration, activeWorkspace]);

    if (!displayIntegration) return null;

    return (
        <Sheet
            open={isOpen}
            onOpenChange={(next) => {
                if (!next) {
                    handleClose();
                }
            }}
        >
            <SheetContent
                side="right"
                className="w-[420px] overflow-y-auto bg-background shadow-2xl sm:max-w-[420px] [&>button]:hidden"
            >
                <div className="flex flex-col items-start gap-4 p-6">
                    <div className="flex w-full items-center justify-between pb-2">
                        <div className="flex items-center gap-2">
                            <IntegrationIcon
                                integration={displayIntegration}
                                boxClassName="flex h-8 w-8 items-center justify-center rounded-lg bg-muted"
                                fallbackClassName="flex h-6 w-6 items-center justify-center rounded-full bg-input text-center font-bold text-sm text-muted-foreground"
                            />
                            <SheetTitle className="font-semibold text-lg text-foreground">
                                {isOAuth2
                                    ? `Connect ${displayIntegration.displayName}`
                                    : `${mode === 'connect' ? 'Connect' : 'Manage'} ${displayIntegration.displayName}`}
                            </SheetTitle>
                        </div>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            onClick={handleClose}
                            className="h-8 w-8"
                            aria-label="Close panel"
                        >
                            <X className="h-5 w-5" strokeWidth={1.5} />
                        </Button>
                    </div>
                    <SheetDescription className="sr-only">
                        {mode === 'connect' ? 'Connect this integration' : 'Manage this integration'}
                    </SheetDescription>

                    {isOAuth2 && !showSuccessAnimation && (
                        <div className="flex w-full items-center justify-center gap-4 py-4">
                            {/* Texau Logo */}
                            <div className="flex h-16 w-16 items-center justify-center rounded-lg border border-border bg-card p-2">
                                <TexAuLogo className="h-10 w-10" iconOnly />
                            </div>

                            {/* Connection Dots */}
                            <div className="flex items-center gap-1">
                                <div className="h-2 w-2 rounded-full bg-primary/60" />
                                <div className="h-2 w-2 rounded-full bg-primary/60" />
                                <div className="h-2 w-2 rounded-full bg-primary/60" />
                            </div>

                            {/* Integration Logo */}
                            <IntegrationIcon
                                integration={displayIntegration}
                                boxClassName="flex h-16 w-16 items-center justify-center overflow-hidden rounded-lg border border-border bg-muted"
                                fallbackClassName="flex h-12 w-12 items-center justify-center rounded-full bg-muted text-center font-bold text-lg text-muted-foreground"
                                imgClassName="h-full w-full object-contain p-2"
                            />
                        </div>
                    )}

                    <div className="flex w-full flex-col gap-4 pt-2">
                        {/* Test Result Message */}
                        {testResult && (
                            <div className={cn(
                                'flex items-center gap-2 rounded-lg border p-3',
                                testResult.success ? 'border-success/20 bg-success/5' : 'border-destructive/20 bg-destructive/5'
                            )}>
                                <div className={cn(
                                    'flex h-4 w-4 items-center justify-center rounded-full',
                                    testResult.success ? 'bg-success' : 'bg-destructive'
                                )}>
                                    <div className="h-2 w-2 rounded-full bg-background" />
                                </div>
                                <span className={cn('text-sm', testResult.success ? 'text-success' : 'text-destructive')}>
                                    {testResult.message}
                                </span>
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    onClick={() => setTestResult(null)}
                                    className="ml-auto"
                                >
                                    <XIcon className="h-3 w-3" />
                                </Button>
                            </div>
                        )}

                        {/* Error Message */}
                        {error && (
                            <div className="flex items-center gap-2 rounded-lg border border-destructive/25 bg-destructive/10 p-3">
                                <XIcon className="h-4 w-4 shrink-0 text-destructive" />
                                <span className="flex-1 text-destructive text-sm">{error}</span>
                            </div>
                        )}

                        {/* Success Animation */}
                        {showSuccessAnimation && (
                            <div className="flex flex-col items-center justify-center space-y-4 py-8">
                                <div className="relative flex h-20 w-20 animate-in items-center justify-center rounded-full bg-success/15 zoom-in-50 duration-500">
                                    <CheckCircle2 className="h-12 w-12 animate-in text-success zoom-in-50 delay-200 duration-300 fill-mode-both" />
                                    <div className="absolute inset-0 animate-ping rounded-full bg-success/25 opacity-20" />
                                </div>
                                <p className="animate-in font-semibold text-foreground text-lg slide-in-from-bottom-2 fade-in-0 delay-300 duration-500 fill-mode-both">
                                    Integration connected successfully!
                                </p>
                            </div>
                        )}

                        {!showSuccessAnimation && (
                            isOAuth2 ? (
                                /* OAuth2 Connection Flow */
                                <div className="flex flex-col items-center justify-center space-y-6 pt-4">
                                    <div className="flex justify-start gap-3">
                                        <Button
                                            type="button"
                                            onClick={handleOAuth2Connect}
                                            disabled={isConnectingOAuth}
                                            className="px-6 py-2 font-medium disabled:cursor-not-allowed disabled:opacity-50"
                                        >
                                            {isConnectingOAuth ? (
                                                <>
                                                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                                                    Connecting {displayIntegration.displayName}...
                                                </>
                                            ) : (
                                                `Connect ${displayIntegration.displayName}`
                                            )}
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            onClick={handleClose}
                                            disabled={isConnectingOAuth}
                                            className="px-6 py-2 disabled:cursor-not-allowed disabled:opacity-50"
                                        >
                                            Cancel
                                        </Button>
                                    </div>
                                </div>
                            ) : (
                                /* API Key Connection Flow */
                                <form onSubmit={handleConnectFormSubmit} className="space-y-4">
                                    {displayIntegration.authConfig?.fields?.map((field) => (
                                        <div key={field.name} className="space-y-2">
                                            <Label htmlFor={field.name} className="pl-0.5">
                                                {field.label}
                                            </Label>
                                            <Input
                                                id={field.name}
                                                type={field.type === 'password' ? 'password' : 'text'}
                                                placeholder={field.placeholder || `Enter ${field.label.toLowerCase()}`}
                                                value={connectFormData[field.name] || ''}
                                                onChange={(e) => setConnectFormData(prev => ({
                                                    ...prev,
                                                    [field.name]: e.target.value
                                                }))}
                                            />
                                            {field.description && (
                                                <p className="pl-0.5 text-muted-foreground text-xs">{field.description}</p>
                                            )}
                                        </div>
                                    ))}

                                    <div className="flex justify-end gap-3 pt-4">
                                        <Button
                                            type="submit"
                                            disabled={isSubmitting || !isAuthReady || !areRequiredFieldsFilled}
                                        >
                                            {isSubmitting ? (
                                                <>
                                                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                                                    Connecting...
                                                </>
                                            ) : (
                                                mode === 'connect' ? 'Test & connect' : 'Save changes'
                                            )}
                                        </Button>
                                    </div>
                                </form>
                            )
                        )}
                    </div>
                </div>
            </SheetContent>
        </Sheet>
    );
};
