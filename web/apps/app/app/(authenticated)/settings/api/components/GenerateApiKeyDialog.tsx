'use client';

import React, { useState, useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { XIcon } from 'lucide-react';
import { WORKSPACE_OPTIONS, ARIA_LABELS } from '../../constants';

/**
 * Props for the GenerateApiKeyDialog component
 */
interface GenerateApiKeyDialogProps {
    /** Whether the dialog is open */
    isOpen: boolean;
    /** Function to call when the dialog should be closed */
    onClose: () => void;
    /** Function to call when the API key is successfully generated */
    onSuccess?: () => void;
}

/**
 * Form data structure for the API key generation form
 */
interface ApiKeyFormData {
    keyName: string;
    description: string;
    workspace: string;
}

/**
 * Dialog component for generating new API keys
 * 
 * This component provides a form for users to generate new API keys with
 * customizable names, descriptions, and workspace assignments. It includes
 * proper validation and loading states during the generation process.
 * 
 * @param props - The component props
 * @returns JSX element representing the API key generation dialog
 */
export const GenerateApiKeyDialog: React.FC<GenerateApiKeyDialogProps> = ({
    isOpen,
    onClose,
    onSuccess
}) => {
    const [isLoading, setIsLoading] = useState(false);
    const [formData, setFormData] = useState<ApiKeyFormData>({
        keyName: '',
        description: '',
        workspace: ''
    });
    const [error, setError] = useState<string | null>(null);

    /**
     * Reset form state when dialog is closed
     */
    const handleClose = useCallback(() => {
        setIsLoading(false);
        setFormData({
            keyName: '',
            description: '',
            workspace: ''
        });
        setError(null);
        onClose();
    }, [onClose]);

    /**
     * Handle form submission for generating the API key
     */
    const handleFormSubmit = useCallback(async (e: React.FormEvent) => {
        e.preventDefault();

        // Validate required fields
        if (!formData.keyName.trim()) {
            setError('Key name is required');
            return;
        }

        if (!formData.workspace) {
            setError('Workspace selection is required');
            return;
        }

        setIsLoading(true);
        setError(null);

        try {
            // Simulate API call
            await new Promise(resolve => setTimeout(resolve, 1000));
            console.log('Form submitted:', formData);

            // Success - close modal and trigger callback
            handleClose();
            onSuccess?.();
        } catch (error) {
            console.error('Error submitting form:', error);
            setError('Failed to generate API key. Please try again.');
        } finally {
            setIsLoading(false);
        }
    }, [formData, handleClose, onSuccess]);

    /**
     * Handle input changes for form fields
     */
    const handleInputChange = useCallback((field: keyof ApiKeyFormData, value: string) => {
        setFormData(prev => ({ ...prev, [field]: value }));
        // Clear error when user starts typing
        if (error) setError(null);
    }, [error]);

    return (
        <Dialog open={isOpen} onOpenChange={handleClose}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader className="flex flex-row items-center justify-between">
                    <DialogTitle className="text-lg font-semibold">Generate New Key</DialogTitle>
                    <Button
                        variant="ghost"
                        size="sm"
                        className="h-6 w-6 p-0"
                        onClick={handleClose}
                        aria-label={ARIA_LABELS.CLOSE_MODAL}
                    >
                        <XIcon className="h-4 w-4" />
                    </Button>
                </DialogHeader>

                {/* Error Message */}
                {error && (
                    <div className="bg-destructive/5 border border-destructive/20 rounded-lg p-3 flex items-center gap-2">
                        <XIcon className="h-4 w-4 text-destructive" />
                        <span className="text-destructive text-sm">{error}</span>
                        <Button
                            variant="destructive-outline"
                            size="sm"
                            onClick={() => setError(null)}
                            className="ml-auto"
                        >
                            <XIcon className="h-3 w-3" />
                        </Button>
                    </div>
                )}

                <form onSubmit={handleFormSubmit} className="space-y-4">
                    <div className="space-y-2">
                        <Label htmlFor="keyName">Key Name</Label>
                        <Input
                            id="keyName"
                            placeholder="Enter key name"
                            value={formData.keyName}
                            onChange={(e) => handleInputChange('keyName', e.target.value)}
                            required
                            disabled={isLoading}
                        />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="description">Description</Label>
                        <Textarea
                            id="description"
                            placeholder="Enter description"
                            value={formData.description}
                            onChange={(e) => handleInputChange('description', e.target.value)}
                            rows={3}
                            disabled={isLoading}
                        />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="workspace">Workspace</Label>
                        <Select
                            value={formData.workspace}
                            onValueChange={(value) => handleInputChange('workspace', value)}
                            disabled={isLoading}
                        >
                            <SelectTrigger>
                                <SelectValue placeholder="Select workspace" />
                            </SelectTrigger>
                            <SelectContent>
                                {WORKSPACE_OPTIONS.map((option) => (
                                    <SelectItem key={option.value} value={option.value}>
                                        {option.label}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </div>

                    <div className="flex w-fit justify-end pt-4">
                        <Button
                            type="submit"
                            className="w-full"
                            disabled={isLoading}
                        >
                            {isLoading ? 'Generating...' : 'Generate Key'}
                        </Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
};
