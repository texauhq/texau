import React from 'react';
import {
    Dialog,
    DialogContent,
} from '@repo/design-system/components/ui/dialog';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Loader2 } from 'lucide-react';
import type { ActionInputParameter } from '@/services/types';

interface CreateColumnDialogProps {
    isOpen: boolean;
    onClose: () => void;
    createColumnInput: ActionInputParameter | null;
    computedDisplayName: string;
    newColumnName: string;
    onNameChange: (baseName: string) => void;
    isCreatingColumn: boolean;
    error: string | null;
    onConfirm: () => void;
}

/**
 * A dialog for creating a new static column inline, used when a user needs to map
 * an action input to a column that doesn't exist yet.
 */
export const CreateColumnDialog: React.FC<CreateColumnDialogProps> = ({
    isOpen,
    onClose,
    createColumnInput,
    computedDisplayName,
    newColumnName,
    onNameChange,
    isCreatingColumn,
    error,
    onConfirm,
}) => {
    return (
        <Dialog open={isOpen} onOpenChange={(open) => !open && onClose()}>
            <DialogContent className="sm:max-w-[500px]">
                <div className="space-y-4">
                    <div>
                        <h3 className="text-lg font-semibold text-foreground mb-1">
                            Create new column
                        </h3>
                        <p className="text-sm text-muted-foreground">
                            Enter a name for the new column
                        </p>
                    </div>

                    <div className="space-y-2">
                        <label className="block text-sm font-medium text-foreground">
                            Column Name
                        </label>
                        <Input
                            value={computedDisplayName}
                            onChange={(e) => {
                                const inputValue = e.target.value;
                                const baseName = inputValue.replace(/\s\d+$/, '');
                                onNameChange(baseName);
                            }}
                            placeholder={createColumnInput?.displayName || 'Enter column name'}
                            className="w-full"
                            disabled={isCreatingColumn}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter' && !isCreatingColumn && computedDisplayName.trim()) {
                                    onConfirm();
                                }
                            }}
                        />
                        {computedDisplayName !== (newColumnName.trim() || createColumnInput?.displayName || '') && (
                            <p className="text-xs text-muted-foreground">
                                This name will be used to create the column
                            </p>
                        )}
                    </div>

                    {error && (
                        <div className="text-sm text-destructive">
                            {error}
                        </div>
                    )}

                    <div className="flex justify-end gap-2 pt-2">
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={onClose}
                            disabled={isCreatingColumn}
                        >
                            Cancel
                        </Button>
                        <Button
                            size="sm"
                            onClick={onConfirm}
                            disabled={isCreatingColumn || !computedDisplayName.trim()}
                        >
                            {isCreatingColumn ? (
                                <>
                                    <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                                    Creating...
                                </>
                            ) : (
                                'Create'
                            )}
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};
