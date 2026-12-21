'use client';

import React from 'react';
import { RenderElementProps, useSelected, useFocused, ReactEditor } from 'slate-react';
import { Transforms, Editor } from 'slate';
import { Switch } from '@repo/design-system/components/ui/switch';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { X } from 'lucide-react';
import { cn } from '@repo/design-system/lib/utils';
import type { ColumnBadgeElement } from './slate-types';
import type { TableColumn } from '@/services/types';
import type { CustomEditor } from './slate-types';

interface BadgeElementProps extends RenderElementProps {
  element: ColumnBadgeElement;
  columns: TableColumn[];
  editor: CustomEditor;
  /** Show the 'Required to run' toggle - only for AI columns */
  showRequiredToggle?: boolean;
}

export const BadgeElement: React.FC<BadgeElementProps> = ({
  attributes,
  children,
  element,
  columns,
  editor,
  showRequiredToggle = false,
}) => {
  const selected = useSelected();
  const focused = useFocused();

  // Get column name from ID
  const getColumnNameById = (columnId: string): string => {
    const col = columns.find((c) => c.id === columnId);
    return col?.displayName || col?.name || col?.columnName || columnId;
  };

  const columnName = getColumnNameById(element.columnId);
  const path = React.useMemo(() => {
    try {
      return Editor.path(editor, ReactEditor.findPath(editor, element));
    } catch {
      return null;
    }
  }, [editor, element]);

  // Handle toggle change
  const handleToggleChange = (checked: boolean) => {
    if (path) {
      Transforms.setNodes(
        editor,
        { required: checked },
        { at: path }
      );
    }
  };

  // Handle delete
  const handleDelete = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (path) {
      Transforms.removeNodes(editor, { at: path });
    }
  };

  return (
    <span
      {...attributes}
      contentEditable={false}
      className={cn(
        'inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs bg-accent text-primary border border-primary/24 cursor-default mx-0.5',
        'relative',
        selected && focused && 'ring-2 ring-primary ring-offset-1 z-10'
      )}
      style={{ backgroundColor: 'var(--accent)', opacity: 1 }}
    >
      {/* Close Button */}
      <button
        type="button"
        className="rounded-full p-0.5 hover:bg-primary/24 transition-colors"
        onMouseDown={handleDelete}
        aria-label={`Remove ${columnName}`}
      >
        <X className="h-3 w-3 text-primary" />
      </button>

      {/* Column Name */}
      <span className="max-w-[150px] truncate">{columnName}</span>

      {/* Toggle Switch - only show for AI columns */}
      {showRequiredToggle && (
        <TooltipProvider>
          <Tooltip>
            <TooltipTrigger asChild>
              <span className="inline-flex items-center" style={{ transform: 'scale(0.7)' }}>
                <Switch
                  checked={element.required !== false}
                  onCheckedChange={handleToggleChange}
                  className="data-[state=checked]:bg-primary"
                />
              </span>
            </TooltipTrigger>
            <TooltipContent>
              <p>Required to run</p>
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>
      )}

      {children}
    </span>
  );
};

