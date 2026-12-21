'use client';

import type { TableColumn } from '@/services/types';
import { cn } from '@repo/design-system/lib/utils';
import React, { useEffect } from 'react';
import { useCallback, useMemo, useRef, useState } from 'react';
import { type Descendant, Editor, Element, Range, Transforms, createEditor } from 'slate';
import { withHistory } from 'slate-history';
import { Editable, ReactEditor, type RenderElementProps, Slate, withReact } from 'slate-react';
import { BadgeElement } from './BadgeElement';
import { ColumnDropdown } from './ColumnDropdown';
import { withColumnBadges, withSlashCommand } from './plugins';
import { deserialize, serialize } from './serialization';
import type { CustomEditor } from './slate-types';

interface SlateColumnBadgeEditorProps {
  value: string;
  onChange: (value: string) => void;
  columns: TableColumn[];
  placeholder?: string;
  className?: string;
  /**
   * Optional ref to access the underlying Slate editor instance
   * (useful for imperative insertions like clicking external "Available columns").
   */
  editorRef?: React.MutableRefObject<CustomEditor | null>;
  /** Maximum character limit for the editor content */
  maxLength?: number;
  /** Show the 'Required to run' toggle on column badges (AI columns and direct action inputs) */
  showRequiredToggle?: boolean;
  /** id for the editable element, so a <Label htmlFor> can name it */
  id?: string;
  /** Accessible name for the editable element */
  ariaLabel?: string;
}

export const SlateColumnBadgeEditor: React.FC<SlateColumnBadgeEditorProps> = ({
  value,
  onChange,
  columns,
  placeholder = '',
  className,
  editorRef,
  maxLength,
  showRequiredToggle = false,
  id,
  ariaLabel,
}) => {
  // Container ref for calculating relative positions
  const containerRef = useRef<HTMLDivElement>(null);

  // Initialize Slate editor with plugins
  const editor = useMemo(
    () => withSlashCommand(withColumnBadges(withHistory(withReact(createEditor())))),
    []
  );

  // Expose editor instance if requested
  useEffect(() => {
    if (editorRef) {
      editorRef.current = editor as unknown as CustomEditor;
      return () => {
        editorRef.current = null;
      };
    }
    return;
  }, [editor, editorRef]);

  // Dropdown state
  const [showDropdown, setShowDropdown] = useState(false);
  const [dropdownPosition, setDropdownPosition] = useState({ top: 0, left: 0 });
  const [selectedIndex, setSelectedIndex] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');

  // Track whether the change came from user input
  const isInternalChangeRef = useRef(false);
  const hadColumnsRef = useRef(columns.length > 0);
  // Store the last valid serialized value to revert when exceeding maxLength
  const lastValidValueRef = useRef<string>(value);
  // Track the position of the "/" when user types it (to check if it's removed)
  const slashPositionRef = useRef<number>(-1);

  // Initialize editor value once
  const initialValue = useMemo((): Descendant[] => {
    try {
      const deserialized = deserialize(value, columns);
      if (Array.isArray(deserialized) && deserialized.length > 0) {
        return deserialized;
      }
      return [{ type: 'paragraph', children: [{ text: '' }] }];
    } catch {
      return [{ type: 'paragraph', children: [{ text: '' }] }];
    }
  }, [value, columns]); // Recompute when value or columns change

  // Sync lastValidValueRef when value changes externally
  useEffect(() => {
    lastValidValueRef.current = value;
  }, [value]);

  // Update editor content when value prop changes externally (not from user input)
  React.useEffect(() => {
    // Resolve badges once when columns arrive after the editor has mounted.
    const hasColumns = columns.length > 0;
    const columnsJustLoaded = hasColumns && !hadColumnsRef.current;
    hadColumnsRef.current = hasColumns;

    if (isInternalChangeRef.current) {
      isInternalChangeRef.current = false;
      if (!columnsJustLoaded) return;
    }

    // External change detected - update editor content
    const currentSerialized = serialize(editor.children);
    const shouldUpdate = currentSerialized !== value || columnsJustLoaded;

    if (shouldUpdate) {
      // Update last valid value ref
      lastValidValueRef.current = value;

      try {
        const newContent = deserialize(value, columns);

        // Use Slate's batch operation to avoid multiple re-renders
        Editor.withoutNormalizing(editor, () => {
          // Deselect to avoid selection errors during content replacement
          ReactEditor.deselect(editor);

          // Delete all existing content by removing nodes from the end backwards
          while (editor.children.length > 0) {
            Transforms.removeNodes(editor, { at: [editor.children.length - 1] });
          }

          // Insert new content
          Transforms.insertNodes(editor, newContent, { at: [0] });
        });

        // Normalize after all operations
        Editor.normalize(editor, { force: true });
      } catch (error) {
        console.error('Error updating editor content:', error);
      }
    }
  }, [value, columns, editor]);

  // Get current character count
  const getCurrentCharCount = useCallback(() => {
    return serialize(editor.children).length;
  }, [editor]);

  // Handle Slate changes
  const handleChange = useCallback(
    (newValue: Descendant[]) => {
      // Serialize and call onChange
      let serialized = serialize(newValue);

      // Enforce maxLength if provided - truncate the serialized string
      if (maxLength !== undefined && serialized.length > maxLength) {
        serialized = serialized.slice(0, maxLength);

        // Revert editor to truncated content
        const truncatedContent = deserialize(serialized, columns);
        Editor.withoutNormalizing(editor, () => {
          ReactEditor.deselect(editor);
          while (editor.children.length > 0) {
            Transforms.removeNodes(editor, { at: [editor.children.length - 1] });
          }
          Transforms.insertNodes(editor, truncatedContent, { at: [0] });
        });
        Editor.normalize(editor, { force: true });
      }

      // Update the last valid value
      lastValidValueRef.current = serialized;

      onChange(serialized);

      // Mark this as an internal change
      isInternalChangeRef.current = true;

      // Update search query only if dropdown is already open (user typed "/" manually)
      // The selection can land before the slash is inserted.
      if (showDropdown && editor.operations.some((op) => op.type !== 'set_selection')) {
        // Check if the specific "/" that triggered the dropdown still exists
        const slashStillExists =
          slashPositionRef.current >= 0 &&
          slashPositionRef.current < serialized.length &&
          serialized[slashPositionRef.current] === '/';

        if (slashStillExists) {
          // Update search query based on text after the slash
          const textAfterSlash = serialized.substring(slashPositionRef.current + 1);
          const firstPart = textAfterSlash.split(/\s/)[0];
          const query = firstPart.split('}}')[0].trim();
          setSearchQuery(query);
          setSelectedIndex(0);
        } else {
          // User removed the "/" character, close dropdown
          setSearchQuery('');
          setShowDropdown(false);
          slashPositionRef.current = -1;
        }
      }
    },
    [onChange, maxLength, columns, editor, showDropdown]
  );

  // Render element (paragraph or badge)
  const renderElement = useCallback(
    (props: RenderElementProps) => {
      switch (props.element.type) {
        case 'column-badge':
          return <BadgeElement {...props} element={props.element as any} columns={columns} editor={editor} showRequiredToggle={showRequiredToggle} />;
        case 'paragraph':
          return <p {...props.attributes}>{props.children}</p>;
        default:
          return <p {...props.attributes}>{props.children}</p>;
      }
    },
    [columns, editor, showRequiredToggle]
  );

  // Handle keydown events
  const handleKeyDown = useCallback(
    (event: React.KeyboardEvent) => {
      if (event.key === '/' && !event.shiftKey && !event.ctrlKey && !event.metaKey && !showDropdown) {
        // A slash typed immediately after focus can precede Slate's selection change.
        const domSelection = window.getSelection();
        const selection = editor.selection ?? (domSelection?.rangeCount
          ? ReactEditor.toSlateRange(editor, domSelection, { exactMatch: false, suppressThrow: true })
          : null);

        if (selection && Range.isCollapsed(selection)) {
          try {
            if (domSelection && domSelection.rangeCount > 0 && containerRef.current) {
              const domRange = domSelection.getRangeAt(0);
              const cursorRect = domRange.getBoundingClientRect();
              const containerRect = containerRef.current.getBoundingClientRect();

              const dropdownWidth = 256;
              const dropdownMaxHeight = 240;
              const padding = 8;

              const cursorLeft = cursorRect.left - containerRect.left;
              const containerWidth = containerRect.width;

              let left = cursorLeft;

              if (cursorLeft + dropdownWidth > containerWidth - padding) {
                left = Math.max(padding, cursorLeft - dropdownWidth);
                if (left < padding) {
                  left = containerWidth - dropdownWidth - padding;
                }
              }

              let top = cursorRect.bottom - containerRect.top + 4;

              const spaceBelowViewport = window.innerHeight - cursorRect.bottom;
              const spaceAboveViewport = cursorRect.top;

              const showAbove = spaceBelowViewport < dropdownMaxHeight && spaceAboveViewport > spaceBelowViewport;

              if (showAbove) {
                top = cursorRect.top - containerRect.top - 4;
                if (top < 4) {
                  top = 4;
                }
              }

              setDropdownPosition({ top, left });
              setShowDropdown(true);
              setSelectedIndex(0);
              setSearchQuery('');

              // Store the position of this "/" to track if it gets removed
              // Calculate cursor position in serialized string with validation
              try {
                const nodePath = selection.anchor.path;

                // Validate path structure - should have at least 2 elements [paragraphIndex, childIndex]
                if (nodePath.length < 2) {
                  // Fallback: use total length as approximation
                  slashPositionRef.current = serialize(editor.children).length;
                } else {
                  let cursorOffset = 0;

                  // Add length of all previous paragraphs
                  for (let i = 0; i < nodePath[0]; i++) {
                    cursorOffset += serialize([editor.children[i]]).length + 1; // +1 for newline
                  }

                  // For the current paragraph, serialize children up to cursor position
                  const currentParagraph = editor.children[nodePath[0]];
                  if (Element.isElement(currentParagraph) && 'children' in currentParagraph) {
                    const paragraphChildren = currentParagraph.children;

                    // Validate child index is within bounds
                    if (nodePath[1] < paragraphChildren.length) {
                      // Serialize all children in the current paragraph up to and including cursor position
                      const textUpToCursor = serialize([{
                        type: 'paragraph',
                        children: paragraphChildren.slice(0, nodePath[1] + 1).map((child, idx) => {
                          // If this is the node containing the cursor, truncate its text
                          if (idx === nodePath[1] && 'text' in child) {
                            return { ...child, text: child.text.substring(0, selection.anchor.offset) };
                          }
                          return child;
                        })
                      }]);
                      cursorOffset += textUpToCursor.length;
                    } else {
                      // Child index out of bounds, serialize entire paragraph
                      cursorOffset += serialize([currentParagraph]).length;
                    }
                  }

                  slashPositionRef.current = cursorOffset;
                }
              } catch (error) {
                // Fallback on any error: use total length
                console.warn('Error calculating cursor position, using fallback:', error);
                slashPositionRef.current = serialize(editor.children).length;
              }
            }
          } catch (error) {
            console.error('Error positioning dropdown:', error);
          }
        }
        return;
      }

      if (event.key === 'Escape' && showDropdown) {
        event.preventDefault();
        setShowDropdown(false);
        slashPositionRef.current = -1;
        ReactEditor.focus(editor);
        return;
      }

      if (showDropdown && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
        event.preventDefault();
        const filteredColumns = columns.filter((col) => {
          if (col.id === '') return false;
          if (!searchQuery) return true;
          const columnName = (col.displayName || col.name || col.columnName || col.id).toLowerCase();
          return columnName.includes(searchQuery.toLowerCase());
        });

        if (event.key === 'ArrowDown') {
          setSelectedIndex((prev) => Math.min(prev + 1, filteredColumns.length - 1));
        } else {
          setSelectedIndex((prev) => Math.max(prev - 1, 0));
        }
        return;
      }

      if (showDropdown && event.key === 'Enter') {
        event.preventDefault();
        const filteredColumns = columns.filter((col) => {
          if (col.id === '') return false;
          if (!searchQuery) return true;
          const columnName = (col.displayName || col.name || col.columnName || col.id).toLowerCase();
          return columnName.includes(searchQuery.toLowerCase());
        });
        if (filteredColumns[selectedIndex]) {
          const dropdown = document.querySelector(`[data-index="${selectedIndex}"]`);
          if (dropdown) {
            (dropdown as HTMLElement).click();
          }
        }
        return;
      }
    },
    [editor, showDropdown, columns, selectedIndex, searchQuery]
  );

  // Check if editor is empty for placeholder
  const isEmpty = useMemo(() => {
    const editorValue = editor.children;
    if (editorValue.length === 0) return true;
    if (editorValue.length === 1) {
      const firstNode = editorValue[0];
      if (Element.isElement(firstNode) && firstNode.type === 'paragraph' && firstNode.children.length === 1) {
        const firstChild = firstNode.children[0];
        if ('text' in firstChild && firstChild.text === '') {
          return true;
        }
      }
    }
    return false;
  }, [editor.children]);

  return (
    <div ref={containerRef} className="relative">
      <Slate
        editor={editor}
        initialValue={initialValue}
        onChange={handleChange}
      >
        <Editable
          id={id}
          aria-label={ariaLabel}
          renderElement={renderElement}
          onKeyDown={handleKeyDown}
          className={cn(
            'min-h-[150px] w-full overflow-y-auto overflow-x-hidden rounded-md border border-input bg-background px-3 py-2 text-sm focus-visible:outline-none',
            'relative z-10',
            className
          )}
          style={{
            whiteSpace: 'pre-wrap',
            wordWrap: 'break-word',
            maxWidth: '100%',
          }}
        />
        {isEmpty && (
          <div className='pointer-events-none absolute top-2 left-3 text-muted-foreground text-sm z-0'>
            {placeholder}
          </div>
        )}
      </Slate>
      {showDropdown && (
        <ColumnDropdown
          editor={editor}
          columns={columns}
          selectedIndex={selectedIndex}
          onSelectIndex={setSelectedIndex}
          onClose={() => {
            setShowDropdown(false);
            slashPositionRef.current = -1;
          }}
          position={dropdownPosition}
          searchQuery={searchQuery}
        />
      )}
    </div>
  );
};
