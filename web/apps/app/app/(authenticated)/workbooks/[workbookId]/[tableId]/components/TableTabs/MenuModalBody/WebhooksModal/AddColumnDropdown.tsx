'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@repo/design-system/components/ui/popover';
import { ChevronDown, } from 'lucide-react';
import { useState } from 'react';

interface AddColumnDropdownProps {
  jsonPath: string;
  keyName: string;
  onCreateColumn?: (jsonPath: string, columnName: string) => void;
  onMapToExisting?: (jsonPath: string, columnName: string) => void;
  existingColumns: Array<{ id: string; name: string; displayName?: string; columnName?: string }>;
  tableId?: string;
  onOpenChange?: (open: boolean) => void;
  showExistingMapping?: boolean;
}

export const AddColumnDropdown = ({
  jsonPath,
  keyName,
  onCreateColumn,
  onMapToExisting,
  existingColumns,
  tableId,
  onOpenChange,
  showExistingMapping = true
}: AddColumnDropdownProps) => {
  const [isOpen, setIsOpen] = useState(false);
  const [newColumnName, setNewColumnName] = useState(keyName);
  const [isCreating, setIsCreating] = useState(false);

  const handleOpenChange = (open: boolean) => {
    setIsOpen(open);
    onOpenChange?.(open);
  };

  const handleCreateColumn = async () => {
    if (!newColumnName.trim() || !onCreateColumn) return;

    setIsCreating(true);
    try {
      await onCreateColumn(jsonPath, newColumnName.trim());
      setIsOpen(false);
      setNewColumnName(keyName); // Reset to original
    } catch (error) {
      console.error('Failed to create column:', error);
    } finally {
      setIsCreating(false);
    }
  };

  const handleMapToColumn = (columnName: string) => {
    if (!onMapToExisting) return;

    // Find the column ID from the column name
    const column = existingColumns.find(
      (col) =>
        col.displayName === columnName ||
        col.columnName === columnName ||
        col.name === columnName
    );

    if (!column) {
      console.error('Column not found:', columnName);
      return;
    }

    // Convert JSON path to optional chaining syntax
    // e.g., "form_response.answers[0].email" -> "form_response?.answers?.[0]?.email"
    // Split by dots and process each segment
    const parts = jsonPath.split('.');
    const convertedParts = parts.map((part, index) => {
      // For the first part, don't add ?. prefix
      if (index === 0) {
        // If it contains array notation, convert it
        return part.replace(/\[/g, '?.[');
      }
      // For subsequent parts, add ?. prefix
      // If part starts with [, it's already an array access, so use ?.[
      if (part.startsWith('[')) {
        return `?.${part}`;
      }
      // Regular property access
      return `?.${part.replace(/\[/g, '?.[')}`;
    });

    const optionalChainingPath = convertedParts.join('');

    // Log the mapping in the requested format
    const mapping = {
      [optionalChainingPath]: column.id,
    };

    // Call the callback to update state
    onMapToExisting(jsonPath, columnName);
    setIsOpen(false);
  };

  return (
    <Popover open={isOpen} onOpenChange={handleOpenChange}>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          className='h-7 gap-1 px-2 font-normal text-xs'

        >

          <span>Add as column</span>
          <ChevronDown className='h-3 w-3' />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className="w-80 p-0 border-border"
        align="end"
        sideOffset={4}
      >
        <div className='flex flex-col gap-4 p-4'>
          <div className="flex flex-col gap-1">
            <h3 className='font-semibold text-sm text-foreground'>
              Add {keyName} as new column
            </h3>
            <div className="flex items-center gap-2">
              <Input
                type="text"
                value={newColumnName}
                onChange={(e) => setNewColumnName(e.target.value)}
                className="flex-1 text-sm border-border bg-background"
                placeholder="Column name"
              />
              <Button
                onClick={handleCreateColumn}
                disabled={!newColumnName.trim() || isCreating}
                size="sm"
                className='h-auto px-3 py-1.5 font-semibold text-sm'
              >
                {isCreating ? 'Creating...' : 'Create column'}
              </Button>
            </div>
          </div>
          {showExistingMapping && (
            <>
              <div className="flex items-center gap-2">
                <div className="flex-1 border-t border-border" />
                <span className='font-normal text-xs text-muted-foreground'>
                  or
                </span>
                <div className="flex-1 border-t border-border" />
              </div>

              <div className="flex flex-col gap-1">
                <p className='font-normal text-xs text-muted-foreground'>
                  Map to an existing column
                </p>
                <div className='flex max-h-48 flex-col gap-1 overflow-y-auto'>
                  {existingColumns.length === 0 ? (
                    <div className='px-2 py-2 text-muted-foreground text-xs'>
                      No existing columns available
                    </div>
                  ) : (
                    existingColumns.map((column) => {
                      const displayName =
                        column.displayName || column.columnName || column.name;
                      return (
                        <button
                          key={column.id}
                          onClick={() => handleMapToColumn(displayName)}
                          className='group flex items-center gap-2 rounded px-2 py-1.5 text-left hover:bg-muted'
                        >
                          <span className='font-medium text-xs text-muted-foreground'>
                            T
                          </span>
                          <span className='flex-1 font-normal text-xs text-foreground'>
                            {displayName}
                          </span>
                        </button>
                      );
                    })
                  )}
                </div>
              </div>
            </>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
};

