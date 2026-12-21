'use client';

import React, { useState, useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { TrashIcon } from 'lucide-react';
import { useUser } from '@/store/hooks/useUser';
import { useIntegrationsApi, type IntegrationProvider } from '@/services/integrationsApi';

/**
 * Props for the IntegrationRemoveDialog component
 */
interface IntegrationRemoveDialogProps {
    /** Whether the dialog is open */
    isOpen: boolean;
    /** Function to call when the dialog should be closed */
    onClose: () => void;
    /** The integration being removed */
    integration: IntegrationProvider | null;
    /** Function to call when the integration is successfully removed */
    onSuccess?: () => void;
}

/**
 * Confirmation dialog component for removing integrations
 * 
 * This component provides a confirmation dialog with detailed warnings about
 * the consequences of removing an integration. It includes information about
 * what data will be permanently deleted and requires explicit user confirmation.
 * 
 * @param props - The component props
 * @returns JSX element representing the integration removal confirmation dialog
 */
export const IntegrationRemoveDialog: React.FC<IntegrationRemoveDialogProps> = ({
    isOpen,
    onClose,
    integration,
    onSuccess
}) => {
    const [isRemoving, setIsRemoving] = useState(false);
    const [error, setError] = useState<string | null>(null);

    // Get user data and API hooks
    const { workspaces } = useUser();
    const { removeIntegration, isAuthReady } = useIntegrationsApi();

    /**
     * Reset state when dialog is closed
     */
    const handleClose = useCallback(() => {
        setIsRemoving(false);
        setError(null);
        onClose();
    }, [onClose]);

    /**
     * Handle the removal of the integration
     */
    const handleRemoveIntegration = useCallback(async () => {
        if (!integration || !isAuthReady || workspaces.length === 0) return;

        // Check if connectionId exists
        if (!integration.connectionId) {
            setError('Connection ID is missing. Cannot remove integration.');
            return;
        }

        try {
            setIsRemoving(true);
            setError(null);

            const result = await removeIntegration(integration.connectionId);

            if (result.message) {
                handleClose();
                onSuccess?.();
            } else {
                setError('Failed to remove integration');
            }

        } catch (err: any) {
            console.error('Failed to remove integration:', err);
            setError(err.message || 'Failed to remove integration');
        } finally {
            setIsRemoving(false);
        }
    }, [integration, isAuthReady, workspaces, removeIntegration, handleClose, onSuccess]);

    if (!integration) return null;

    return (
        <Dialog open={isOpen} onOpenChange={handleClose}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle className="text-lg font-semibold text-destructive">
                        Remove Integration
                    </DialogTitle>
                </DialogHeader>

                <div className="space-y-4">
                    <div className="flex items-center gap-3">

                        <div>
                            <p className="font-medium text-foreground">
                                Are you sure you want to remove {integration.displayName}?
                            </p>
                            <p className="text-sm text-muted-foreground mt-1">
                                This action cannot be undone. All data associated with this integration will be permanently deleted.
                            </p>
                        </div>
                    </div>

                    <div className="bg-destructive/10 border border-destructive/24 rounded-lg p-3">
                        <p className="text-sm text-destructive">
                            <strong>Warning:</strong> This will permanently remove the integration and all its associated data, including:
                        </p>
                        <ul className="text-sm text-destructive mt-2 ml-4 list-disc">
                            <li>Connection credentials</li>
                            <li>Sync settings</li>
                            <li>Historical data</li>
                            <li>Webhook configurations</li>
                        </ul>
                    </div>

                    {/* Error Message */}
                    {error && (
                        <div className="bg-destructive/10 border border-destructive/24 rounded-lg p-3 flex items-center gap-2">
                            <div className="h-4 w-4 rounded-full bg-destructive flex items-center justify-center">
                                <div className="h-2 w-2 rounded-full bg-background"></div>
                            </div>
                            <span className="text-sm text-destructive">{error}</span>
                        </div>
                    )}

                    <div className="flex justify-end gap-3 pt-4">
                        <Button
                            variant="outline"
                            onClick={handleClose}
                            disabled={isRemoving}
                        >
                            Cancel
                        </Button>
                        <Button
                            variant="destructive"
                            onClick={handleRemoveIntegration}
                            disabled={isRemoving}
                        >
                            {isRemoving ? (
                                <>
                                    <div className="animate-spin rounded-full h-4 w-4 border-b-2 border-current mr-2"></div>
                                    Removing...
                                </>
                            ) : (
                                <>
                                    <TrashIcon className="h-4 w-4 mr-2" />
                                    Yes, Remove Integration
                                </>
                            )}
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};
