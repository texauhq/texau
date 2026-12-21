'use client';

import { showBacklog } from '@/lib/backlog';
import { useV3 } from '@/providers/V3Provider';
import { notFound } from 'next/navigation';
import React, { useState, useMemo, useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { MOCK_API_KEYS } from '../data/mockData';
import { ARIA_LABELS } from '../constants';
import { ApiKeyCard } from '../components/ApiKeyCard';
import { ErrorBoundary } from '../components/ErrorBoundary';
import { ApiKeyCardSkeleton } from '../components/LoadingSkeleton';
import { GenerateApiKeyDialog } from './components/GenerateApiKeyDialog';

/**
 * ApiPage Component
 * 
 * A comprehensive page for managing API keys within the workspace.
 * This component provides functionality to:
 * - View existing API keys with their details and status
 * - Generate new API keys with customizable names and descriptions
 * - Toggle visibility of API key values for security
 * - Copy API keys to clipboard
 * - Revoke existing API keys
 * 
 * The page displays API keys in a card-based layout with proper security
 * measures for sensitive information display.
 * 
 * @returns JSX element representing the API keys management page
 */
function ApiPage() {
    // State for managing key visibility
    /** Object tracking which API keys are currently visible */
    const [showKeys, setShowKeys] = useState<{ [key: string]: boolean }>({});
    /** Whether the generate key modal is open */
    const [isModalOpen, setIsModalOpen] = useState(false);
    /** Loading state for operations */
    const [isLoading, setIsLoading] = useState(false);

    // Memoize API keys to prevent unnecessary re-renders
    /** List of API keys from mock data */
    const apiKeys = useMemo(() => MOCK_API_KEYS, []);

    /**
     * Toggle the visibility of an API key value
     * @param keyId - The ID of the API key to toggle
     */
    const toggleKeyVisibility = useCallback((keyId: string) => {
        setShowKeys(prev => ({
            ...prev,
            [keyId]: !prev[keyId]
        }));
    }, []);

    /**
     * Copy text to clipboard
     * @param text - The text to copy
     */
    const copyToClipboard = useCallback(async (text: string) => {
        try {
            await navigator.clipboard.writeText(text);
            // Could add toast notification here
        } catch (err) {
            console.error('Failed to copy text: ', err);
        }
    }, []);

    /**
     * Open the generate new key modal
     */
    const handleGenerateKey = useCallback(() => {
        setIsModalOpen(true);
    }, []);

    /**
     * Close the generate key modal
     */
    const handleCloseModal = useCallback(() => {
        setIsModalOpen(false);
    }, []);

    /**
     * Handle successful API key generation
     */
    const handleKeyGenerated = useCallback(() => {
        // Could refresh API keys list here
        console.log('API key generated successfully');
    }, []);

    /**
     * Handle revoking an API key
     * @param keyId - The ID of the API key to revoke
     */
    const handleRevokeKey = useCallback((keyId: string) => {
        console.log('Revoking key:', keyId);
        // Handle revoke logic here
    }, []);

    return (
        <ErrorBoundary>
            <div className="space-y-6">
                {/* API Header */}
                <div className="flex items-center">
                    <div className="flex gap-3">
                        <Button variant="outline">
                            View Documentation
                        </Button>
                        <Button
                            onClick={handleGenerateKey}
                            aria-label={ARIA_LABELS.GENERATE_NEW_KEY}
                        >
                            Generate Key
                        </Button>
                    </div>
                </div>

                <div className="grid gap-6">
                    {/* API Keys List */}
                    <div className="space-y-4">
                        {isLoading ? (
                            // Show skeleton loading state
                            Array.from({ length: 3 }).map((_, index) => (
                                <ApiKeyCardSkeleton key={index} />
                            ))
                        ) : (
                            apiKeys.map((apiKey) => (
                                <ApiKeyCard
                                    key={apiKey.id}
                                    apiKey={apiKey}
                                    isVisible={showKeys[apiKey.id] || false}
                                    onToggleVisibility={toggleKeyVisibility}
                                    onCopy={copyToClipboard}
                                    onRevoke={handleRevokeKey}
                                />
                            ))
                        )}
                    </div>
                </div>

                {/* Generate New Key Dialog */}
                <GenerateApiKeyDialog
                    isOpen={isModalOpen}
                    onClose={handleCloseModal}
                    onSuccess={handleKeyGenerated}
                />
            </div>
        </ErrorBoundary>
    );
}

export default function ApiSettingsPage() {
    const v3 = useV3();
    if (!v3 || !showBacklog) {
        notFound();
    }
    return <ApiPage />;
}
