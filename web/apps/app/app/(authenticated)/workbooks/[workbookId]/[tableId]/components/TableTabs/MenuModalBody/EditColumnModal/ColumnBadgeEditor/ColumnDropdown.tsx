'use client';

import type { TableColumn } from '@/services/types';
import { cn } from '@repo/design-system/lib/utils';
import type React from 'react';
import { useEffect, useMemo, useRef } from 'react';
import { ReactEditor } from 'slate-react';
import { insertColumnBadge, removeSlashCharacter } from './plugins';
import type { CustomEditor } from './slate-types';
import { getAvailableTableColumns } from '@/utils/tableUtils';

interface ColumnDropdownProps {
  editor: CustomEditor;
  columns: TableColumn[];
  selectedIndex: number;
  onSelectIndex: (index: number) => void;
  onClose: () => void;
  position: { top: number; left: number };
  searchQuery?: string;
}

export const ColumnDropdown: React.FC<ColumnDropdownProps> = ({
  editor,
  columns,
  selectedIndex,
  onSelectIndex,
  onClose,
  position,
  searchQuery = '',
}) => {
  const dropdownRef = useRef<HTMLDivElement>(null);

  // Filter columns by search query, remove empty IDs, and exclude processor and datasource columns
  const filteredColumns = useMemo(() => {

    const availableColumns = getAvailableTableColumns(columns);
    return availableColumns.filter((col) => {
      // Exclude columns with empty ID 
      if (col.id === '') return false;
      if (!searchQuery) {
        return true;
      }
      const columnName = (col.displayName || col.name || col.columnName || col.id).toLowerCase();
      return columnName.includes(searchQuery.toLowerCase());
    });
  }, [columns, searchQuery]);

  // Handle column selection
  const handleSelectColumn = (columnId: string) => {
    removeSlashCharacter(editor);
    insertColumnBadge(editor, columnId);
    ReactEditor.focus(editor);
    onClose();
  };

  // Scroll selected item into view
  useEffect(() => {
    if (dropdownRef.current) {
      const selectedElement = dropdownRef.current.querySelector(
        `[data-index="${selectedIndex}"]`
      );
      if (selectedElement) {
        selectedElement.scrollIntoView({ block: 'nearest' });
      }
    }
  }, [selectedIndex]);

  // Click outside to close
  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        onClose();
      }
    };

    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, [onClose]);

  if (filteredColumns.length === 0) {
    // Show "no results" message if searching, otherwise hide
    if (searchQuery) {
      return (
        <div
          ref={dropdownRef}
          className='absolute z-[99999] w-64 rounded-md border bg-popover p-2 text-popover-foreground shadow-md'
          style={{
            top: `${position.top}px`,
            left: `${position.left}px`,
          }}
        >
          <p className='py-2 text-center text-muted-foreground text-sm'>No columns found</p>
        </div>
      );
    }
    return null;
  }

  return (
    <div
      ref={dropdownRef}
      className='absolute z-[99999] max-h-60 w-64 overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-md'
      style={{
        top: `${position.top}px`,
        left: `${position.left}px`,
      }}
    >
      <div className="space-y-1">
        {filteredColumns.map((column, index) => {
          const columnName =
            column.displayName || column.name || column.columnName || column.id;
          return (
            <div
              key={column.id}
              data-index={index}
              className={cn(
                'flex cursor-pointer items-center rounded-sm px-2 py-1.5 text-sm hover:bg-accent hover:text-accent-foreground',
                index === selectedIndex && 'bg-accent text-accent-foreground'
              )}
              onClick={() => handleSelectColumn(column.id)}
              onMouseEnter={() => onSelectIndex(index)}
            >
              {columnName}
            </div>
          );
        })}
      </div>
    </div>
  );
};