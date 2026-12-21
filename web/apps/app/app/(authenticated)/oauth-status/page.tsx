'use client';

import React, { useState, useEffect } from 'react';
import { useSearchParams } from 'next/navigation';
import { CheckCircle2Icon, XCircleIcon } from 'lucide-react';

function safeDecodeURIComponent(value: string): string {
    try {
        return decodeURIComponent(value);
    } catch {
        return value;
    }
}

/**
 * OAuth Status Page
 * 
 * This page is displayed after OAuth flow completion. It shows success or error messages,
 * sends a broadcast message to the parent window, and automatically closes after 5 seconds.
 */
export default function OAuthStatusPage() {
    const searchParams = useSearchParams();
    const [countdown, setCountdown] = useState(5);
    const [isClosing, setIsClosing] = useState(false);

    // Get success or error from query parameters
    const successParam = searchParams.get('success');
    const errorParam = searchParams.get('error');

    const isSuccess = !!successParam;
    const isError = !!errorParam;
    const integrationName = successParam ? safeDecodeURIComponent(successParam.replace(/"/g, '')) : null;
    const errorCode = errorParam;

    // Get error message based on error code
    const getErrorMessage = (code: string | null): string => {
        switch (code) {
            case 'provider_not_configured':
                return 'Provider not configured';
            case 'access_denied':
                return 'Authorization was declined. You can try connecting again.';
            case 'provider_error':
                return 'The provider could not start authorization.';
            case 'link_expired':
                return 'This connection link expired. Start a new connection.';
            default:
                return 'Failed to connect integration';
        }
    };

    useEffect(() => {
        // Send broadcast message
        const channel = new BroadcastChannel('oauth-status');

        if (isSuccess) {
            channel.postMessage('success');
        } else if (isError) {
            channel.postMessage(errorCode === 'access_denied' ? 'access_denied' : 'error');
        }

        // Close channel after sending
        setTimeout(() => {
            channel.close();
        }, 100);

        // Start countdown timer
        const interval = setInterval(() => {
            setCountdown((prev) => {
                if (prev <= 1) {
                    clearInterval(interval);
                    setIsClosing(true);
                    // Attempt to close the window
                    setTimeout(() => {
                        window.close();
                    }, 100);
                    return 0;
                }
                return prev - 1;
            });
        }, 1000);

        return () => {
            clearInterval(interval);
            channel.close();
        };
    }, [isSuccess, isError, errorCode]);

    return (
        <div className="min-h-screen flex items-center justify-center bg-muted px-4">
            <div className="max-w-md w-full bg-background rounded-lg shadow-lg p-8 text-center">
                {isSuccess ? (
                    <>
                        <div className="flex justify-center mb-4">
                            <div className="w-16 h-16 bg-success/10 rounded-full flex items-center justify-center">
                                <CheckCircle2Icon className="w-10 h-10 text-success" />
                            </div>
                        </div>
                        <h1 className="text-2xl font-semibold text-foreground mb-2">
                            {integrationName} connected successfully!
                        </h1>
                        <p className="text-muted-foreground mb-6">
                            Your integration has been connected and is ready to use.
                        </p>
                    </>
                ) : isError ? (
                    <>
                        <div className="flex justify-center mb-4">
                            <div className="w-16 h-16 bg-destructive/10 rounded-full flex items-center justify-center">
                                <XCircleIcon className="w-10 h-10 text-destructive" />
                            </div>
                        </div>
                        <h1 className="text-2xl font-semibold text-foreground mb-2">
                            Connection Failed
                        </h1>
                        <p className="text-muted-foreground mb-6">
                            {getErrorMessage(errorCode)}
                        </p>
                    </>
                ) : (
                    <>
                        <div className="flex justify-center mb-4">
                            <div className="w-16 h-16 bg-muted rounded-full flex items-center justify-center">
                                <div className="w-8 h-8 border-4 border-input border-t-transparent rounded-full animate-spin"></div>
                            </div>
                        </div>
                        <h1 className="text-2xl font-semibold text-foreground mb-2">
                            Processing...
                        </h1>
                    </>
                )}

                <div className="mt-6 pt-6 border-t border-border">
                    <p className="text-sm text-muted-foreground">
                        {isClosing ? (
                            'Closing...'
                        ) : (
                            `This page will close in ${countdown} second${countdown !== 1 ? 's' : ''}`
                        )}
                    </p>
                </div>
            </div>
        </div>
    );
}
