'use client';

import * as React from 'react';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Loader2 } from 'lucide-react';
import { toast } from '@repo/design-system/lib/utils';

/**
 * Props for the EditWorkspaceDialog component
 */
export interface EditWorkspaceDialogProps {
    /** Whether the dialog is open */
    open: boolean;
    /** Callback when dialog open state changes */
    onOpenChange: (open: boolean) => void;
    /** Current workspace name */
    currentName: string;
    /** Callback when workspace name is successfully updated */
    onUpdate: (newName: string) => Promise<void>;
    /** Optional loading state from parent */
    isLoading?: boolean;
}

/**
 * EditWorkspaceDialog - A dialog component for editing workspace names
 *
 * This component provides a form for updating a workspace's name with:
 * - Input validation (non-empty, trimmed)
 * - Loading states during API calls
 * - Error handling with toast notifications
 * - Keyboard support (Enter to submit, Escape to cancel)
 *
 * @example
 * ```tsx
 * <EditWorkspaceDialog
 *   open={isOpen}
 *   onOpenChange={setIsOpen}
 *   currentName="My Workspace"
 *   onUpdate={handleUpdateWorkspace}
 * />
 * ```
 */
export const EditWorkspaceDialog: React.FC<EditWorkspaceDialogProps> = ({
    open,
    onOpenChange,
    currentName,
    onUpdate,
    isLoading: externalLoading = false,
}) => {
    const [name, setName] = React.useState(currentName);
    const [internalLoading, setInternalLoading] = React.useState(false);
    const inputRef = React.useRef<HTMLInputElement>(null);

    const isLoading = externalLoading || internalLoading;

    // Reset form when dialog opens
    React.useEffect(() => {
        if (open) {
            setName(currentName);
            // Focus input when dialog opens
            setTimeout(() => {
                inputRef.current?.focus();
                inputRef.current?.select();
            }, 0);
        }
    }, [open, currentName]);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();

        const trimmedName = name.trim();

        // Validation
        if (!trimmedName) {
            toast.error('Validation Error', {
                description: 'Workspace name cannot be empty',
            });
            return;
        }

        if (trimmedName === currentName) {
            toast.info('No Changes', {
                description: 'The workspace name is unchanged',
            });
            onOpenChange(false);
            return;
        }

        try {
            setInternalLoading(true);
            await onUpdate(trimmedName);
            onOpenChange(false);
            // Show success toast after dialog closes for better UX
            setTimeout(() => {
                toast.success('Success', {
                    description: 'Workspace name updated successfully',
                });
            }, 100);
        } catch (error) {
            console.error('Failed to update workspace:', error);
            const errorMessage = error instanceof Error ? error.message : 'Failed to update workspace name';
            toast.error('Update Failed', {
                description: errorMessage,
            });
        } finally {
            setInternalLoading(false);
        }
    };

    const handleCancel = () => {
        if (!isLoading) {
            onOpenChange(false);
        }
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-[425px]">
                <form onSubmit={handleSubmit}>
                    <DialogHeader>
                        <DialogTitle>Edit Workspace Name</DialogTitle>
                        <DialogDescription>
                            Update the name of your workspace. This change will be visible to all workspace members.
                        </DialogDescription>
                    </DialogHeader>
                    <div className="grid gap-4 py-4">
                        <div className="grid gap-2">
                            <Label htmlFor="workspace-name">
                                Workspace Name <span className="text-destructive">*</span>
                            </Label>
                            <Input
                                ref={inputRef}
                                id="workspace-name"
                                placeholder="Enter workspace name"
                                value={name}
                                onChange={(e) => setName(e.target.value)}
                                disabled={isLoading}
                                maxLength={100}
                                required
                            />
                            <p className="text-xs text-muted-foreground">
                                {name.length}/100 characters
                            </p>
                        </div>
                    </div>
                    <DialogFooter>
                        <Button
                            type="button"
                            variant="outline"
                            onClick={handleCancel}
                            disabled={isLoading}
                        >
                            Cancel
                        </Button>
                        <Button
                            type="submit"
                            disabled={isLoading || !name.trim() || name.trim() === currentName}
                        >
                            {isLoading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                            Save changes
                        </Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
};
